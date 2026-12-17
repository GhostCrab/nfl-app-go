package mcpserver

import (
	"context"

	"nfl-app-go/database"
	"nfl-app-go/models"
	"nfl-app-go/services"
)

// ServiceClubData adapts the app's existing services and repositories to the
// ClubData port. Reads go straight to the repositories and the game service;
// other members' picks go through the site's visibility filter, and scores
// come from the in-memory parlay scorer. Writes go through the pick service's
// UpdateUserPicksForScheduledGames, as the site's pick submission does.
type ServiceClubData struct {
	s ClubServices
}

// ClubServices are the app's services and repositories the adapter reads from.
// Pass main's own instances, so the MCP shares the website's visibility clock
// and in-memory scores.
type ClubServices struct {
	Games       services.GameService
	WeeklyPicks *database.MongoWeeklyPicksRepository
	Members     *database.MongoUserRepository
	Visibility  *services.PickVisibilityService
	Scores      *services.MemoryParlayScorer
	Picks       *services.PickService
}

// NewServiceClubData builds the ClubData adapter used on the normal startup path.
func NewServiceClubData(s ClubServices) *ServiceClubData {
	return &ServiceClubData{s: s}
}

// SeasonGames returns every game in the season.
func (d *ServiceClubData) SeasonGames(_ context.Context, season int) ([]models.Game, error) {
	return d.s.Games.GetGamesBySeason(season)
}

// MemberPicks returns a club member's stored picks for one week.
func (d *ServiceClubData) MemberPicks(ctx context.Context, memberID, season, week int) ([]models.Pick, error) {
	weekly, err := d.s.WeeklyPicks.FindByUserAndWeek(ctx, memberID, season, week)
	if err != nil {
		return nil, err
	}
	if weekly == nil {
		return []models.Pick{}, nil
	}
	return weekly.Picks, nil
}

// VisiblePicks returns every club member's picks for a week after the site's
// own visibility filter, FilterVisibleUserPicks, has judged them for viewerID.
// Picks from a weekly document whose member no longer exists are skipped, as
// the website skips them.
func (d *ServiceClubData) VisiblePicks(ctx context.Context, season, week, viewerID int) ([]MemberPicks, error) {
	weeks, err := d.s.WeeklyPicks.FindAllByWeek(ctx, season, week)
	if err != nil {
		return nil, err
	}
	names, err := d.memberNames()
	if err != nil {
		return nil, err
	}
	all := make([]*models.UserPicks, 0, len(weeks))
	for _, weekly := range weeks {
		name, ok := names[weekly.UserID]
		if !ok {
			continue
		}
		userPicks := weekly.ToUserPicks()
		userPicks.UserName = name
		all = append(all, userPicks)
	}

	visible, err := d.s.Visibility.FilterVisibleUserPicks(ctx, all, season, week, viewerID)
	if err != nil {
		return nil, err
	}
	out := make([]MemberPicks, 0, len(visible))
	for _, v := range visible {
		hidden := 0
		for _, n := range v.HiddenPickCounts {
			hidden += n
		}
		out = append(out, MemberPicks{MemberID: v.UserID, Name: v.UserName, Picks: v.Picks, Hidden: hidden})
	}
	return out, nil
}

// memberNames maps every club member's ID to their name.
func (d *ServiceClubData) memberNames() (map[int]string, error) {
	members, err := d.s.Members.GetAllUsers()
	if err != nil {
		return nil, err
	}
	names := make(map[int]string, len(members))
	for _, m := range members {
		names[m.ID] = m.Name
	}
	return names, nil
}

// SeasonScores returns every club member's points per week of a season from
// the in-memory parlay scorer; only the member names come from the database.
// A member the scorer has no points for is listed with none.
func (d *ServiceClubData) SeasonScores(_ context.Context, season int) ([]MemberScores, error) {
	names, err := d.memberNames()
	if err != nil {
		return nil, err
	}
	points := d.s.Scores.SeasonPoints(season)
	out := make([]MemberScores, 0, len(names))
	for id, name := range names {
		out = append(out, MemberScores{MemberID: id, Name: name, WeekPoints: points[id]})
	}
	return out, nil
}

// ReplaceScheduledPicks writes a club member's picks on the week's scheduled
// games through UpdateUserPicksForScheduledGames, the site's own write path,
// so the change reaches open dashboards through the change stream. The game
// states are read fresh here: a pick on a game that has kicked off since the
// tool looked is dropped, so the stored pick on that game stays as it was.
func (d *ServiceClubData) ReplaceScheduledPicks(ctx context.Context, memberID, season, week int, picks []models.Pick) error {
	games, err := d.s.Games.GetGamesBySeason(season)
	if err != nil {
		return err
	}
	weekGames := make(map[int]models.Game)
	for _, g := range games {
		if g.Week == week {
			weekGames[g.ID] = g
		}
	}
	scheduled := make([]*models.Pick, 0, len(picks))
	for i := range picks {
		if g, ok := weekGames[picks[i].GameID]; ok && g.State == models.GameStateScheduled {
			p := picks[i]
			scheduled = append(scheduled, &p)
		}
	}
	return d.s.Picks.UpdateUserPicksForScheduledGames(ctx, memberID, season, week, scheduled, weekGames)
}
