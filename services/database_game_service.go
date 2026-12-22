package services

import (
	"context"
	"fmt"
	"nfl-app-go/database"
	"nfl-app-go/models"
	"sort"
)

type DatabaseGameService struct {
	gameRepo      *database.MongoGameRepository
	currentSeason int
}

func NewDatabaseGameService(gameRepo *database.MongoGameRepository, currentSeason int) GameService {
	return &DatabaseGameService{
		gameRepo:      gameRepo,
		currentSeason: currentSeason,
	}
}

func (s *DatabaseGameService) GetGames() ([]models.Game, error) {
	return s.GetGamesBySeason(s.currentSeason)
}

func (s *DatabaseGameService) GetGamesBySeason(season int) ([]models.Game, error) {

	gamePointers, err := s.gameRepo.GetGamesBySeason(season)
	if err != nil {
		return nil, err
	}

	// Convert []*models.Game to []models.Game
	games := make([]models.Game, len(gamePointers))
	for i, gamePtr := range gamePointers {
		games[i] = *gamePtr
	}

	// Sort games: in-progress first, then upcoming, then completed, all by time
	sort.Slice(games, func(i, j int) bool {
		gameI, gameJ := games[i], games[j]

		// Priority order: in_play > scheduled > completed > postponed or cancelled
		statusOrder := map[models.GameState]int{
			models.GameStateInPlay:    1,
			models.GameStateScheduled: 2,
			models.GameStateCompleted: 3,
			models.GameStatePostponed: 4,
			models.GameStateCancelled: 4,
		}

		orderI, orderJ := statusOrder[gameI.State], statusOrder[gameJ.State]

		if orderI != orderJ {
			return orderI < orderJ
		}

		// Within same status, sort by date/time
		return gameI.Date.Before(gameJ.Date)
	})

	return games, nil
}

func (s *DatabaseGameService) GetGameByID(gameID int) (*models.Game, error) {
	ctx := context.Background()
	game, err := s.gameRepo.FindByESPNID(ctx, gameID)
	if err != nil {
		return nil, fmt.Errorf("failed to get game %d: %w", gameID, err)
	}
	if game == nil {
		return nil, fmt.Errorf("game with ID %d not found", gameID)
	}
	return game, nil
}

func (s *DatabaseGameService) HealthCheck() bool {
	// Test database connectivity
	_, err := s.gameRepo.GetAllGames()
	return err == nil
}
