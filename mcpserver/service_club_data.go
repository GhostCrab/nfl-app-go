package mcpserver

import (
	"context"

	"nfl-app-go/database"
	"nfl-app-go/models"
	"nfl-app-go/services"
)

// ServiceClubData adapts the app's existing game service and weekly picks
// repository to the ClubData port.
type ServiceClubData struct {
	games       services.GameService
	weeklyPicks *database.MongoWeeklyPicksRepository
}

// NewServiceClubData builds the ClubData adapter used on the normal startup path.
func NewServiceClubData(games services.GameService, weeklyPicks *database.MongoWeeklyPicksRepository) *ServiceClubData {
	return &ServiceClubData{games: games, weeklyPicks: weeklyPicks}
}

// SeasonGames returns every game in the season.
func (d *ServiceClubData) SeasonGames(_ context.Context, season int) ([]models.Game, error) {
	return d.games.GetGamesBySeason(season)
}

// MemberPicks returns a club member's stored picks for one week.
func (d *ServiceClubData) MemberPicks(ctx context.Context, memberID, season, week int) ([]models.Pick, error) {
	weekly, err := d.weeklyPicks.FindByUserAndWeek(ctx, memberID, season, week)
	if err != nil {
		return nil, err
	}
	if weekly == nil {
		return []models.Pick{}, nil
	}
	return weekly.Picks, nil
}
