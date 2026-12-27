package services

import (
	"context"
	"fmt"
	"sort"
	"time"

	"nfl-app-go/database"
	"nfl-app-go/logging"
	"nfl-app-go/models"
)

// ClubPicks answers which picks a viewer may see. Every page, live update and
// tool that shows other members' picks reads them here, already filtered by
// Reveal Time. If picks can't be judged it returns an error and no picks.
// NewPickServices builds it.
//
// A member's own picks are a different question: PickService.GetUserPicksForWeek
// answers it for the pick form and reminders. ParlayService, for scoring, and /mcp,
// for the agent's own member, read them from the repository.
type ClubPicks struct {
	weeklyPicks *database.MongoWeeklyPicksRepository
	games       *database.MongoGameRepository
	members     *database.MongoUserRepository
	scorer      *MemoryParlayScorer
	now         func() time.Time
}

// ClubWeek is one week of the club's picks as one viewer may see them.
type ClubWeek struct {
	Season int
	Week   int
	// Games are the week's games, by posted start, as the picks were judged by.
	Games []models.Game
	// Members has an entry for every club member, by name, those with no picks
	// included. An entry holds the picks the viewer may see, in game order and
	// ready to display, their Game Day groups, the counts of hidden picks by
	// day (models.HiddenPickDays; nil when none are hidden) and the member's
	// Club Score points.
	Members []*models.UserPicks
}

// Week returns a week's picks as viewer may see them now.
func (c *ClubPicks) Week(ctx context.Context, viewer Viewer, season, week int) (*ClubWeek, error) {
	now := c.now()
	members, err := c.members.GetAllUsers()
	if err != nil {
		return nil, fmt.Errorf("club picks: read members: %w", err)
	}
	stored, err := c.weeklyPicks.FindAllByWeek(ctx, season, week)
	if err != nil {
		return nil, fmt.Errorf("club picks: read picks: %w", err)
	}
	gamePtrs, err := c.games.FindByWeek(ctx, season, week)
	if err != nil {
		return nil, fmt.Errorf("club picks: read games: %w", err)
	}
	games, gameByID := indexGames(gamePtrs)

	picksOf := make(map[int][]models.Pick, len(stored))
	for _, weekly := range stored {
		picksOf[weekly.UserID] = weekly.ToIndividualPicks()
	}

	out := &ClubWeek{Season: season, Week: week, Games: games, Members: make([]*models.UserPicks, 0, len(members))}
	for _, m := range members {
		visible, hidden := judge(viewer, picksOf[m.ID], gameByID, now)
		entry := &models.UserPicks{UserID: m.ID, UserName: m.Name, Picks: visible, HiddenPickCounts: countHidden(hidden)}
		groupForDisplay(entry, games, gameByID, season, week)

		entry.Record.ParlayPoints = c.scorer.GetUserSeasonTotal(season, week, m.ID)
		if score, ok := c.scorer.GetUserScore(season, week, m.ID); ok {
			entry.Record.WeeklyPoints = score.TotalPoints
		}
		out.Members = append(out.Members, entry)
	}
	sort.SliceStable(out.Members, func(i, j int) bool { return out.Members[i].UserName < out.Members[j].UserName })
	return out, nil
}

// Season returns every pick of a season that viewer may see now, any result, as
// stored: without the display fields a week's picks have.
func (c *ClubPicks) Season(ctx context.Context, viewer Viewer, season int) ([]models.Pick, error) {
	now := c.now()
	stored, err := c.weeklyPicks.FindBySeason(ctx, season)
	if err != nil {
		return nil, fmt.Errorf("club picks: read season's picks: %w", err)
	}
	gamePtrs, err := c.games.GetGamesBySeason(season)
	if err != nil {
		return nil, fmt.Errorf("club picks: read season's games: %w", err)
	}
	_, gameByID := indexGames(gamePtrs)

	var picks []models.Pick
	for _, weekly := range stored {
		visible, _ := judge(viewer, weekly.ToIndividualPicks(), gameByID, now)
		picks = append(picks, visible...)
	}
	return picks, nil
}

// RevealedBetween returns the weeks of a season, in order, with a game whose
// Reveal Time falls after from and no later than to. Checks that each start
// where the last one ended miss nothing and repeat nothing.
func (c *ClubPicks) RevealedBetween(season int, from, to time.Time) ([]int, error) {
	games, err := c.games.GetGamesBySeason(season)
	if err != nil {
		return nil, fmt.Errorf("club picks: read season's games: %w", err)
	}
	seen := make(map[int]bool)
	var weeks []int
	for _, game := range games {
		if !seen[game.Week] && revealsBetween(*game, from, to) {
			seen[game.Week] = true
			weeks = append(weeks, game.Week)
		}
	}
	sort.Ints(weeks)
	return weeks, nil
}

// judge splits one member's picks into those viewer may see at now and the
// games of those hidden from them. This is the only place a pick is let
// through. A pick whose game is unknown can't be judged or displayed, so nobody
// gets it.
func judge(viewer Viewer, picks []models.Pick, gameByID map[int]models.Game, now time.Time) (visible []models.Pick, hidden []models.Game) {
	for _, pick := range picks {
		game, known := gameByID[pick.GameID]
		switch {
		case !known:
			logging.WithPrefix("ClubPicks").Warnf("Withholding member %d's pick on unknown game %d", pick.UserID, pick.GameID)
		case viewer.InAdminMode() || viewer.Is(pick.UserID) || isRevealed(game, now):
			visible = append(visible, pick)
		default:
			hidden = append(hidden, game)
		}
	}
	return visible, hidden
}

// countHidden counts hidden picks by day, given the game of each. It is nil when
// none are hidden.
func countHidden(games []models.Game) map[string]int {
	if len(games) == 0 {
		return nil
	}
	counts := make(map[string]int)
	for _, game := range games {
		counts[models.HiddenPickDay(game)]++
	}
	return counts
}

// groupForDisplay describes an entry's picks, puts them in game order, and
// groups them the way the season's pages show them: by Game Day, or by the
// bonus days of the seasons before 2025.
func groupForDisplay(entry *models.UserPicks, games []models.Game, gameByID map[int]models.Game, season, week int) {
	sortPicksByGameTime(entry.Picks, gameByID)
	for i := range entry.Picks {
		game := gameByID[entry.Picks[i].GameID]
		describePick(&entry.Picks[i], &game)
		switch models.CategorizeGameByDate(game.Date, season, week) {
		case models.ParlayBonusThursday:
			entry.BonusThursdayPicks = append(entry.BonusThursdayPicks, entry.Picks[i])
		case models.ParlayBonusFriday:
			entry.BonusFridayPicks = append(entry.BonusFridayPicks, entry.Picks[i])
		}
	}
	entry.PopulateDailyPickGroups(games, season)
}

func indexGames(ptrs []*models.Game) ([]models.Game, map[int]models.Game) {
	games := make([]models.Game, len(ptrs))
	byID := make(map[int]models.Game, len(ptrs))
	for i, game := range ptrs {
		games[i] = *game
		byID[game.ID] = *game
	}
	return games, byID
}
