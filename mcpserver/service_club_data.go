package mcpserver

import (
	"context"

	"nfl-app-go/database"
	"nfl-app-go/models"
	"nfl-app-go/services"
)

// ServiceClubData adapts the app's existing services and repositories to the
// ClubData port. Reads go straight to the repositories and the game service;
// other members' picks come from services.ClubPicks, as the site's do, and
// scores from the in-memory parlay scorer. Writes go through the pick service's
// UpdateUserPicksForScheduledGames, as the site's pick submission does, and so
// under its Kickoff lock.
type ServiceClubData struct {
	s ClubServices
}

// ClubServices are the app's services and repositories the adapter reads from.
// Pass main's own instances, so the MCP shares the website's Reveal Time clock
// and in-memory scores.
type ClubServices struct {
	Games       services.GameService
	WeeklyPicks *database.MongoWeeklyPicksRepository // read only for the agent's own member
	Members     *database.MongoUserRepository
	ClubPicks   *services.ClubPicks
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

// VisiblePicks returns every club member's picks for a week as viewerID's own
// dashboard shows them. An agent acts for a member, never in Admin Mode, so the
// admin's agent sees what any other member's does.
func (d *ServiceClubData) VisiblePicks(ctx context.Context, season, week, viewerID int) ([]MemberPicks, error) {
	clubWeek, err := d.s.ClubPicks.Week(ctx, services.MemberViewer(viewerID), season, week)
	if err != nil {
		return nil, err
	}
	out := make([]MemberPicks, 0, len(clubWeek.Members))
	for _, member := range clubWeek.Members {
		hidden := 0
		for _, n := range member.HiddenPickCounts {
			hidden += n
		}
		out = append(out, MemberPicks{MemberID: member.UserID, Name: member.UserName, Picks: member.Picks, Hidden: hidden})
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

// ReplaceScheduledPicks writes a club member's picks for one week through
// UpdateUserPicksForScheduledGames, the site's own write path, so the change
// reaches open dashboards through the change stream. That method holds the
// Kickoff lock: it reads game states fresh, so a pick on a game that has
// kicked off since the tool looked is ignored and the stored pick on that game
// stays as it was.
func (d *ServiceClubData) ReplaceScheduledPicks(ctx context.Context, memberID, season, week int, picks []models.Pick) error {
	writes := make([]*models.Pick, len(picks))
	for i := range picks {
		writes[i] = &picks[i]
	}
	_, err := d.s.Picks.UpdateUserPicksForScheduledGames(ctx, memberID, season, week, writes)
	return err
}
