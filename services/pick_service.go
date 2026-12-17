package services

import (
	"context"
	"fmt"
	"runtime"
	"sort"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"nfl-app-go/database"
	"nfl-app-go/logging"
	"nfl-app-go/models"
)

// PickService handles business logic for picks
// SSEBroadcaster interface for sending SSE updates
type SSEBroadcaster interface {
	BroadcastToAllClients(eventType, data string)
}

type PickService struct {
	weeklyPicksRepo *database.MongoWeeklyPicksRepository
	gameRepo        *database.MongoGameRepository
	userRepo        *database.MongoUserRepository
	broadcaster     SSEBroadcaster

	// Specialized services for delegation
	parlayService     *ParlayService
	resultCalcService *ResultCalculationService
	analyticsService  *AnalyticsService
	memoryScorer      *MemoryParlayScorer

	now func() time.Time // the clock that judges whether a week's Locked Line has taken effect
}

// NewPickService creates a new pick service
func NewPickService(weeklyPicksRepo *database.MongoWeeklyPicksRepository, gameRepo *database.MongoGameRepository, userRepo *database.MongoUserRepository) *PickService {
	return &PickService{
		weeklyPicksRepo: weeklyPicksRepo,
		gameRepo:        gameRepo,
		userRepo:        userRepo,
		now:             time.Now,
	}
}

// SetClock replaces the clock the pick service judges the Locked Line by. Tests
// use it to fix "now".
func (s *PickService) SetClock(now func() time.Time) {
	s.now = now
}

// SetBroadcaster sets the SSE broadcaster for real-time updates
func (s *PickService) SetBroadcaster(broadcaster SSEBroadcaster) {
	s.broadcaster = broadcaster
}

// SetSpecializedServices sets the specialized services for delegation
func (s *PickService) SetSpecializedServices(parlayService *ParlayService, resultCalcService *ResultCalculationService, analyticsService *AnalyticsService) {
	s.parlayService = parlayService
	s.resultCalcService = resultCalcService
	s.analyticsService = analyticsService
}

// SetMemoryScorer sets the memory scorer for club score tracking
func (s *PickService) SetMemoryScorer(memoryScorer *MemoryParlayScorer) {
	s.memoryScorer = memoryScorer
}

// GetMemoryScorer returns the memory scorer instance
func (s *PickService) GetMemoryScorer() *MemoryParlayScorer {
	return s.memoryScorer
}

// GetUserPicksForWeek retrieves a user's picks for a specific week with organized structure
func (s *PickService) GetUserPicksForWeek(ctx context.Context, userID, season, week int) (*models.UserPicks, error) {
	logger := logging.WithPrefix("PickService")

	// Get weekly picks document
	weeklyPicks, err := s.weeklyPicksRepo.FindByUserAndWeek(ctx, userID, season, week)
	if err != nil {
		return nil, fmt.Errorf("failed to get weekly picks: %w", err)
	}

	// If no picks found, return empty UserPicks
	if weeklyPicks == nil {
		// Get user info for empty response
		user, err := s.userRepo.GetUserByID(userID)
		if err != nil {
			return nil, fmt.Errorf("failed to get user info: %w", err)
		}
		if user == nil {
			return nil, fmt.Errorf("user not found")
		}

		return &models.UserPicks{
			UserID:   userID,
			UserName: user.Name,
			Picks:    []models.Pick{},
			Record:   models.UserRecord{},
		}, nil
	}

	// Get user info
	user, err := s.userRepo.GetUserByID(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user info: %w", err)
	}
	if user == nil {
		return nil, fmt.Errorf("user not found")
	}

	// Convert WeeklyPicks to UserPicks
	userPicks := weeklyPicks.ToUserPicks()
	userPicks.UserName = user.Name

	// TODO: Calculate user record for the season (will need to aggregate across all weeks)
	// For now, return empty record
	userPicks.Record = models.UserRecord{}

	// Get game information for categorizing picks by day
	gameInfoMap, err := s.getGameInfoForWeek(ctx, season, week)
	if err != nil {
		logger.Warnf("Failed to get game info for pick categorization: %v", err)
		gameInfoMap = make(map[int]models.GameDayInfo) // Empty map as fallback
	}

	// Enrich picks with game data and categorize them
	for i := range userPicks.Picks {
		pick := &userPicks.Picks[i]

		// IMPORTANT: Enrich pick with game data to populate TeamName and other display fields
		// This fixes the issue where picks show help.svg on first load due to empty TeamName
		if err := s.EnrichPickWithGameData(pick); err != nil {
			logger.Warnf("Failed to enrich pick for game %d: %v", pick.GameID, err)
			// Continue with unenriched pick rather than failing completely
		}

		// Categorize by pick type
		switch pick.PickType {
		case models.PickTypeSpread:
			userPicks.SpreadPicks = append(userPicks.SpreadPicks, *pick)
		case models.PickTypeOverUnder:
			userPicks.OverUnderPicks = append(userPicks.OverUnderPicks, *pick)
		}

		// Categorize by game day for bonus weeks
		if gameInfo, exists := gameInfoMap[pick.GameID]; exists {
			switch gameInfo.Category {
			case models.ParlayBonusThursday:
				userPicks.BonusThursdayPicks = append(userPicks.BonusThursdayPicks, *pick)
			case models.ParlayBonusFriday:
				userPicks.BonusFridayPicks = append(userPicks.BonusFridayPicks, *pick)
			}
		}
	}

	logger.Debugf("Retrieved %d picks for user %d, season %d, week %d", len(userPicks.Picks), userID, season, week)

	// Get games for this week to support daily grouping and sorting
	games, err := s.gameRepo.GetGamesByWeekSeason(week, season)
	if err != nil {
		logger.Warnf("Failed to get games for sorting: %v", err)
	} else {
		// Convert to slice and create game lookup map for sorting
		gameSlice := make([]models.Game, len(games))
		gameMap := make(map[int]models.Game)
		for i, game := range games {
			gameSlice[i] = *game
			gameMap[game.ID] = *game
		}

		// Sort all picks by game start time
		s.sortPicksByGameTime(userPicks.Picks, gameMap)
		s.sortPicksByGameTime(userPicks.SpreadPicks, gameMap)
		s.sortPicksByGameTime(userPicks.OverUnderPicks, gameMap)
		s.sortPicksByGameTime(userPicks.BonusThursdayPicks, gameMap)
		s.sortPicksByGameTime(userPicks.BonusFridayPicks, gameMap)

		// MODERN: Populate daily pick groups for 2025+ seasons
		if models.IsModernSeason(season) {
			userPicks.PopulateDailyPickGroups(gameSlice, season)

			// Sort picks within each daily group by game start time
			for date, dayPicks := range userPicks.DailyPickGroups {
				s.sortPicksByGameTime(dayPicks, gameMap)
				userPicks.DailyPickGroups[date] = dayPicks
			}
		}
	}

	return userPicks, nil
}

// GetAllUserPicksForWeek retrieves all users' picks for a specific week
func (s *PickService) GetAllUserPicksForWeek(ctx context.Context, season, week int) ([]*models.UserPicks, error) {
	logger := logging.WithPrefix("PickService")

	// Check for invalid data and print stack trace
	if season == 0 || week == 0 {
		logger.Errorf("Invalid GetAllUserPicksForWeek params - Season=%d, Week=%d", season, week)

		// Print stack trace to identify caller
		buf := make([]byte, 4096)
		n := runtime.Stack(buf, false)
		logger.Errorf("GetAllUserPicksForWeek stack trace:\n%s", buf[:n])
	}

	// Get all weekly picks for the week using new repository
	allWeeklyPicks, err := s.weeklyPicksRepo.FindAllByWeek(ctx, season, week)
	if err != nil {
		return nil, fmt.Errorf("failed to get weekly picks: %w", err)
	}

	logger.Infof("Found %d users with picks for season %d, week %d", len(allWeeklyPicks), season, week)

	var userPicksList []*models.UserPicks
	for _, weeklyPicks := range allWeeklyPicks {
		// Get user info
		user, err := s.userRepo.GetUserByID(weeklyPicks.UserID)
		if err != nil {
			logger.Errorf("Failed to get user info for user %d: %v", weeklyPicks.UserID, err)
			continue
		}
		if user == nil {
			logger.Warnf("User %d not found, skipping", weeklyPicks.UserID)
			continue
		}

		// Convert to UserPicks
		userPicks := weeklyPicks.ToUserPicks()
		userPicks.UserName = user.Name

		// TODO: Calculate user record for the season (will need to aggregate across all weeks)
		userPicks.Record = models.UserRecord{}

		userPicksList = append(userPicksList, userPicks)
		logger.Debugf("User %s has %d picks", user.Name, len(userPicks.Picks))
	}

	// Get game information for categorizing picks by day
	gameInfoMap, err := s.getGameInfoForWeek(ctx, season, week)
	if err != nil {
		logger.Warnf("Failed to get game info for pick categorization: %v", err)
		gameInfoMap = make(map[int]models.GameDayInfo) // Empty map as fallback
	}

	// Categorize picks for each user
	for _, userPicksData := range userPicksList {
		// Get parlay points from MemoryParlayScorer
		if s.memoryScorer != nil {
			// Get season total up to current week for ParlayPoints
			seasonTotal := s.memoryScorer.GetUserSeasonTotal(season, week, userPicksData.UserID)
			userPicksData.Record.ParlayPoints = seasonTotal

			// Get current week's points for WeeklyPoints display
			if weekParlayScore, exists := s.memoryScorer.GetUserScore(season, week, userPicksData.UserID); exists {
				userPicksData.Record.WeeklyPoints = weekParlayScore.TotalPoints
			} else {
				userPicksData.Record.WeeklyPoints = 0
			}
		}

		// Enrich picks and categorize them by game day for bonus weeks
		for i := range userPicksData.Picks {
			pick := &userPicksData.Picks[i]

			// IMPORTANT: Enrich pick with game data to populate TeamName and other display fields
			// This fixes the issue where picks show help.svg on first load due to empty TeamName
			if err := s.EnrichPickWithGameData(pick); err != nil {
				logger.Warnf("Failed to enrich pick for game %d: %v", pick.GameID, err)
				// Continue with unenriched pick rather than failing completely
			}

			if gameInfo, exists := gameInfoMap[pick.GameID]; exists {
				switch gameInfo.Category {
				case models.ParlayBonusThursday:
					userPicksData.BonusThursdayPicks = append(userPicksData.BonusThursdayPicks, *pick)
				case models.ParlayBonusFriday:
					userPicksData.BonusFridayPicks = append(userPicksData.BonusFridayPicks, *pick)
				}
			}

			// Also categorize by pick type
			switch pick.PickType {
			case models.PickTypeSpread:
				userPicksData.SpreadPicks = append(userPicksData.SpreadPicks, *pick)
			case models.PickTypeOverUnder:
				userPicksData.OverUnderPicks = append(userPicksData.OverUnderPicks, *pick)
			}
		}
	}

	// Get games for this week to support daily grouping and sorting
	games, err := s.gameRepo.GetGamesByWeekSeason(week, season)
	if err != nil {
		logger.Warnf("Failed to get games for sorting: %v", err)
	} else {
		// Convert to slice and create game lookup map for sorting
		gameSlice := make([]models.Game, len(games))
		gameMap := make(map[int]models.Game)
		for i, game := range games {
			gameSlice[i] = *game
			gameMap[game.ID] = *game
		}

		// Sort all picks by game start time for each user
		for _, userPicks := range userPicksList {
			s.sortPicksByGameTime(userPicks.Picks, gameMap)
			s.sortPicksByGameTime(userPicks.SpreadPicks, gameMap)
			s.sortPicksByGameTime(userPicks.OverUnderPicks, gameMap)
		}

		// MODERN: Populate daily pick groups for 2025+ seasons
		if models.IsModernSeason(season) {
			// Populate daily groups for each user
			for _, userPicks := range userPicksList {
				logger.Debugf("BEFORE PopulateDailyPickGroups - User %s has %d picks, DailyPickGroups: %v", userPicks.UserName, len(userPicks.Picks), userPicks.DailyPickGroups != nil)
				userPicks.PopulateDailyPickGroups(gameSlice, season)
				logger.Debugf("AFTER PopulateDailyPickGroups - User %s DailyPickGroups has %d groups", userPicks.UserName, len(userPicks.DailyPickGroups))

				// Sort picks within each daily group by game start time
				for date, dayPicks := range userPicks.DailyPickGroups {
					s.sortPicksByGameTime(dayPicks, gameMap)
					userPicks.DailyPickGroups[date] = dayPicks
					logger.Debugf("User %s - Date %s has %d picks (sorted)", userPicks.UserName, date, len(dayPicks))

					// Log individual pick details for debugging
					for _, pick := range dayPicks {
						logger.Debugf("  Pick: Game %d, Type %s, Result: %s, Description: %s",
							pick.GameID, pick.PickType, pick.Result, pick.PickDescription)
					}
				}
			}
		}
	}

	// Sort by user name
	sort.Slice(userPicksList, func(i, j int) bool {
		return userPicksList[i].UserName < userPicksList[j].UserName
	})

	return userPicksList, nil
}

// UpdatePickResult updates the result of a pick (called when games are completed)
// NOTE: This method is legacy and may not work with new WeeklyPicks model
func (s *PickService) UpdatePickResult(ctx context.Context, pickID primitive.ObjectID, result models.PickResult) error {
	// TODO: Implement with WeeklyPicks repository
	return fmt.Errorf("UpdatePickResult not implemented with WeeklyPicks model - use UpdatePickResultsByGame instead")
}

// UpdatePickResultsByGame updates pick results for all users who have picks on a specific game
func (s *PickService) UpdatePickResultsByGame(ctx context.Context, season, week, gameID int, pickResults map[int]models.PickResult) error {
	logger := logging.WithPrefix("PickService")

	// Use the WeeklyPicksRepository's UpdatePickResults method
	if err := s.weeklyPicksRepo.UpdatePickResults(ctx, season, week, gameID, pickResults); err != nil {
		return fmt.Errorf("failed to update pick results for game %d: %w", gameID, err)
	}

	logger.Infof("Updated pick results for game %d: %d users affected", gameID, len(pickResults))
	return nil
}

// UpdateIndividualPickResults updates individual pick results for a game
func (s *PickService) UpdateIndividualPickResults(ctx context.Context, season, week, gameID int, pickUpdates []database.PickUpdate) error {
	logger := logging.WithPrefix("PickService")

	// Use the WeeklyPicksRepository's UpdateIndividualPickResults method
	if err := s.weeklyPicksRepo.UpdateIndividualPickResults(ctx, season, week, gameID, pickUpdates); err != nil {
		return fmt.Errorf("failed to update individual pick results for game %d: %w", gameID, err)
	}

	logger.Infof("Updated %d individual pick results for game %d", len(pickUpdates), gameID)
	return nil
}

// ProcessGameCompletion grades every pick on a settled game: graded on the
// result when the game is completed, void when it is postponed or cancelled.
func (s *PickService) ProcessGameCompletion(ctx context.Context, game *models.Game) error {
	logger := logging.WithPrefix("PickService")
	if !game.IsSettled() {
		return fmt.Errorf("game %d is not completed, postponed or cancelled", game.ID)
	}

	// Get all picks for this game using new method
	allPicks, err := s.GetAllPicksForWeek(ctx, game.Season, game.Week)
	if err != nil {
		return fmt.Errorf("failed to get picks for week %d: %w", game.Week, err)
	}

	// Filter picks for this specific game
	var picks []models.Pick
	for _, pick := range allPicks {
		if pick.GameID == game.ID {
			picks = append(picks, pick)
		}
	}

	logger.Infof("Processing %d picks for %s game %d", len(picks), game.State, game.ID)

	// Calculate results for each individual pick (ATS + O/U separately)
	var pickUpdates []database.PickUpdate
	for _, pick := range picks {
		// Calculate pick result using specialized service
		result := s.resultCalcService.CalculatePickResult(&pick, game)

		// Create individual pick update
		pickUpdate := database.PickUpdate{
			UserID:   pick.UserID,
			PickType: string(pick.PickType),
			Result:   result,
		}
		pickUpdates = append(pickUpdates, pickUpdate)

		logger.Infof("Calculated pick result for user %d, game %d, type %s: %s", pick.UserID, pick.GameID, pick.PickType, result)
	}

	// Update individual pick results (handles multiple picks per user per game correctly)
	if len(pickUpdates) > 0 {
		if err := s.weeklyPicksRepo.UpdateIndividualPickResults(ctx, game.Season, game.Week, game.ID, pickUpdates); err != nil {
			return fmt.Errorf("failed to update individual pick results: %w", err)
		}
	}

	return nil
}

// EnrichPickWithGameData populates the display fields of a pick with game information
func (s *PickService) EnrichPickWithGameData(pick *models.Pick) error {
	// Get the game information
	game, err := s.gameRepo.FindByESPNID(context.Background(), pick.GameID)
	if err != nil {
		return fmt.Errorf("failed to find game %d: %w", pick.GameID, err)
	}

	if game == nil {
		return fmt.Errorf("game %d not found", pick.GameID)
	}

	// Set game description with status
	gameStatus := s.getGameStatusDescription(game)
	pick.GameDescription = fmt.Sprintf("%s @ %s (%s)", game.Away, game.Home, gameStatus)

	// Determine team name based on pick type and team ID

	switch pick.PickType {
	case models.PickTypeOverUnder:
		if pick.TeamID == 98 {
			pick.TeamName = "Under"
			if game.Odds != nil && game.Odds.OU > 0 {
				pick.TeamName = fmt.Sprintf("Under %.1f", game.Odds.OU)
			}
		} else if pick.TeamID == 99 {
			pick.TeamName = "Over"
			if game.Odds != nil && game.Odds.OU > 0 {
				pick.TeamName = fmt.Sprintf("Over %.1f", game.Odds.OU)
			}
		} else {
		}
	case models.PickTypeSpread:
		// Get team abbreviation from ID mapping
		teamAbbr := s.getTeamNameFromID(pick.TeamID, game)

		// Add spread information if available
		hasOdds := game.Odds != nil
		hasSpread := hasOdds && game.Odds.Spread != 0
		if hasOdds {
		}

		if hasSpread {
			// Determine if this team is home or away to show correct spread
			isHome := teamAbbr == game.Home

			if isHome {
				// Home team spread
				if game.Odds.Spread > 0 {
					pick.TeamName = fmt.Sprintf("%s +%.1f", teamAbbr, game.Odds.Spread)
				} else {
					pick.TeamName = fmt.Sprintf("%s %.1f", teamAbbr, game.Odds.Spread)
				}
			} else {
				// Away team spread (inverse of home spread)
				awaySpread := -game.Odds.Spread
				if awaySpread > 0 {
					pick.TeamName = fmt.Sprintf("%s +%.1f", teamAbbr, awaySpread)
				} else {
					pick.TeamName = fmt.Sprintf("%s %.1f", teamAbbr, awaySpread)
				}
			}
		} else {
			pick.TeamName = teamAbbr
		}
	default:
	}

	// Note: Pick results are calculated and saved via ProcessGameCompletion when games complete
	// This function only enriches display data, not pick results

	// Set complete pick description
	pick.PickDescription = fmt.Sprintf("%s - %s", pick.GameDescription, pick.TeamName)

	// Debug logging to track pick results
	logger := logging.WithPrefix("PickService")
	logger.Debugf("Pick enriched - Game %d, User %d, PickType %s, Result: %s, GameState: %s",
		pick.GameID, pick.UserID, pick.PickType, pick.Result, game.State)

	return nil
}

// getTeamNameFromID attempts to map team ID to team abbreviation
// This is a heuristic based on common ESPN team ID patterns
func (s *PickService) getTeamNameFromID(teamID int, game *models.Game) string {
	logger := logging.WithPrefix("PickService")
	// Team ID mappings from legacy system - the definitive mapping
	espnTeamMap := map[int]string{
		0: "PSH", 1: "ATL", 2: "BUF", 3: "CHI", 4: "CIN", 5: "CLE", 6: "DAL", 7: "DEN", 8: "DET",
		9: "GB", 10: "TEN", 11: "IND", 12: "KC", 13: "LV", 14: "LAR", 15: "MIA", 16: "MIN",
		17: "NE", 18: "NO", 19: "NYG", 20: "NYJ", 21: "PHI", 22: "ARI", 23: "PIT", 24: "LAC",
		25: "SF", 26: "SEA", 27: "TB", 28: "WSH", 29: "CAR", 30: "JAX", 33: "BAL", 34: "HOU",
		// Over/Under special cases
		98: "UND", 99: "OVR",
	}

	if abbr, exists := espnTeamMap[teamID]; exists {
		// Verify this team is actually in the game
		if abbr == game.Away || abbr == game.Home {
			return abbr
		}

		// Special case for Washington - handle both WAS and WSH
		if abbr == "WSH" && (game.Away == "WAS" || game.Home == "WAS") {
			return "WAS"
		}
		if abbr == "WAS" && (game.Away == "WSH" || game.Home == "WSH") {
			return "WSH"
		}
	} else {
	}

	// Debug logging for unmatched teams
	if teamID == 28 { // Washington
		logger.Warnf("Washington team ID 28 not matched - Game: %s @ %s, Expected: WSH", game.Away, game.Home)
	}

	// Fallback: return the team ID as string
	fallback := fmt.Sprintf("Team%d", teamID)
	return fallback
}

// getGameStatusDescription returns a human-readable game status
func (s *PickService) getGameStatusDescription(game *models.Game) string {
	switch game.State {
	case models.GameStateScheduled:
		return "Scheduled"
	case models.GameStateInPlay:
		if game.Quarter > 0 {
			return fmt.Sprintf("Q%d", game.Quarter)
		}
		return "Live"
	case models.GameStateCompleted:
		return "Final"
	case models.GameStatePostponed:
		return "Postponed"
	case models.GameStateCancelled:
		return "Cancelled"
	default:
		return "Unknown"
	}
}

// CalculatePickResult determines if a pick won, lost, or pushed based on game outcome
func (s *PickService) CalculatePickResult(pick *models.Pick, game *models.Game) models.PickResult {
	// Delegate to specialized ResultCalculationService
	return s.resultCalcService.CalculatePickResult(pick, game)
}

// CalculateUserParlayScore calculates parlay club points for a user in a specific week
// Handles bonus weeks separately from regular weekend picks
func (s *PickService) CalculateUserParlayScore(ctx context.Context, userID, season, week int) (map[models.ParlayCategory]int, error) {
	// Delegate to specialized ParlayService
	return s.parlayService.CalculateUserParlayScore(ctx, userID, season, week)
}

// CalculateAllUsersParlayScores calculates parlay scores for all users in a week
func (s *PickService) CalculateAllUsersParlayScores(ctx context.Context, season, week int) (map[int]map[models.ParlayCategory]int, error) {
	logger := logging.WithPrefix("PickService")
	// Get all users
	users, err := s.userRepo.GetAllUsers()
	if err != nil {
		return nil, fmt.Errorf("failed to get users: %w", err)
	}

	result := make(map[int]map[models.ParlayCategory]int)

	for _, user := range users {
		scores, err := s.CalculateUserParlayScore(ctx, user.ID, season, week)
		if err != nil {
			logger.Warnf("Failed to calculate parlay score for user %d: %v", user.ID, err)
			continue
		}
		result[user.ID] = scores
	}

	return result, nil
}

// UpdateUserParlayRecord updates a user's parlay record with weekly points
func (s *PickService) UpdateUserParlayRecord(ctx context.Context, userID, season, week int, weeklyScores map[models.ParlayCategory]int) error {
	logger := logging.WithPrefix("PickService")
	// Create parlay score entry
	parlayScore := models.CreateParlayScore(userID, season, week, weeklyScores)

	// DEBUG: Log parlay score calculation
	logger.Debugf("UpdateUserParlayRecord calculated - UserID=%d, Season=%d, Week=%d",
		userID, season, week)

	// Note: Scores are now managed in-memory by MemoryParlayScorer
	// Database storage removed to prevent dual tracking

	logger.Infof("User %d earned %d parlay points in week %d (Regular: %d, Thu: %d, Fri: %d)",
		userID, parlayScore.TotalPoints, week,
		weeklyScores[models.ParlayRegular],
		weeklyScores[models.ParlayBonusThursday],
		weeklyScores[models.ParlayBonusFriday])

	return nil
}

// getGameInfoForWeek retrieves game date information for categorizing picks
func (s *PickService) getGameInfoForWeek(ctx context.Context, season, week int) (map[int]models.GameDayInfo, error) {
	// Get all games for the week
	games, err := s.gameRepo.FindByWeek(ctx, season, week)
	if err != nil {
		return nil, fmt.Errorf("failed to get games for week: %w", err)
	}

	gameInfoMap := make(map[int]models.GameDayInfo)
	for _, game := range games {
		category := models.CategorizeGameByDate(game.Date, season, week)
		gameInfoMap[game.ID] = models.GameDayInfo{
			GameID:   game.ID,
			GameDate: game.Date,
			Weekday:  game.Date.Weekday(),
			Category: category,
		}
	}

	return gameInfoMap, nil
}

// ProcessWeekParlayScoring calculates and saves parlay scores for all users when a week is complete
func (s *PickService) ProcessWeekParlayScoring(ctx context.Context, season, week int) error {
	// Delegate to specialized ParlayService
	return s.parlayService.ProcessWeekParlayScoring(ctx, season, week)
}

// ProcessParlayCategory calculates and saves parlay scores for a specific category when completed
func (s *PickService) ProcessParlayCategory(ctx context.Context, season, week int, category models.ParlayCategory) error {
	// Delegate to specialized ParlayService
	return s.parlayService.ProcessParlayCategory(ctx, season, week, category)
}

// CalculateUserParlayCategoryScore calculates points for a specific parlay category
func (s *PickService) CalculateUserParlayCategoryScore(ctx context.Context, userID, season, week int, category models.ParlayCategory) (int, error) {
	// Get all user's picks for the week
	userPicks, err := s.GetUserPicksForWeek(ctx, userID, season, week)
	if err != nil {
		return 0, fmt.Errorf("failed to get user picks: %w", err)
	}

	// Get game information for categorization
	gameInfoMap, err := s.getGameInfoForWeek(ctx, season, week)
	if err != nil {
		return 0, fmt.Errorf("failed to get game info: %w", err)
	}

	// Categorize picks by parlay type
	categories := models.CategorizePicksByGame(userPicks.Picks, gameInfoMap)

	// Get picks for the specific category
	categoryPicks, exists := categories[category]
	if !exists || len(categoryPicks) == 0 {
		return 0, nil // No picks in this category
	}

	// Calculate points for this category
	return models.CalculateParlayPoints(categoryPicks), nil
}

// UpdateUserParlayCategoryRecord updates a specific category score in the user's parlay record
func (s *PickService) UpdateUserParlayCategoryRecord(ctx context.Context, userID, season, week int, category models.ParlayCategory, points int) error {
	logger := logging.WithPrefix("PickService")

	// Use MemoryParlayScorer to recalculate and store scores
	if s.memoryScorer != nil {
		_, err := s.memoryScorer.RecalculateUserScore(ctx, season, week, userID)
		if err != nil {
			return fmt.Errorf("failed to update user parlay category record in memory: %w", err)
		}
	}

	// DEBUG: Log parlay score calculation in ProcessParlayCategory
	logger.Debugf("ProcessParlayCategory calculated - UserID=%d, Season=%d, Week=%d",
		userID, season, week)

	return nil
}

// UpdateUserPicksForScheduledGames writes a club member's picks for one week
// under the Kickoff lock, in one upsert, so the change stream fans it out once.
// The member's picks on the week's games still open to picks become newPicks:
// a game with no pick in newPicks loses its stored picks. A game is closed to
// picks once it is past Kickoff, or off the board (no line once the week's
// Locked Line has taken effect, models.IsOffTheBoard). Stored picks on closed
// games stay as they were. It ignores incoming picks on closed games and
// returns those games, ordered by posted start time, and ignores picks on games
// outside the week. Game states are read fresh here, so callers need not
// filter.
func (s *PickService) UpdateUserPicksForScheduledGames(ctx context.Context, userID, season, week int, newPicks []*models.Pick) ([]models.Game, error) {
	return s.writeWeekPicks(ctx, userID, season, week, newPicks, false)
}

// CorrectUserPicks makes an Admin Correction: the member's picks on every game
// of the week, started and completed ones included, become newPicks. Picks on
// games under way or final get their result at once, and a change touching a
// final game re-scores the member's week. Only the admin's pick submission
// calls it.
func (s *PickService) CorrectUserPicks(ctx context.Context, userID, season, week int, newPicks []*models.Pick) error {
	_, err := s.writeWeekPicks(ctx, userID, season, week, newPicks, true)
	return err
}

// writeWeekPicks is the shared write behind UpdateUserPicksForScheduledGames
// and CorrectUserPicks. A correction may replace picks on every game of the
// week; otherwise only games not yet past Kickoff, and not off the board, are
// replaceable.
func (s *PickService) writeWeekPicks(ctx context.Context, userID, season, week int, newPicks []*models.Pick, correction bool) ([]models.Game, error) {
	logger := logging.WithPrefix("PickService")

	weekGames, err := s.gameRepo.FindByWeek(ctx, season, week)
	if err != nil {
		return nil, fmt.Errorf("failed to read games for season %d week %d: %w", season, week, err)
	}
	gameMap := make(map[int]models.Game, len(weekGames))
	games := make([]models.Game, len(weekGames))
	for i, game := range weekGames {
		gameMap[game.ID] = *game
		games[i] = *game
	}
	now := s.now()
	replaceable := make(map[int]bool, len(weekGames))
	for _, game := range games {
		if correction || (!game.PastKickoff() && !models.IsOffTheBoard(game, games, now)) {
			replaceable[game.ID] = true
		}
	}

	weeklyPicks, err := s.weeklyPicksRepo.FindByUserAndWeek(ctx, userID, season, week)
	if err != nil {
		return nil, fmt.Errorf("failed to get existing weekly picks: %w", err)
	}
	if weeklyPicks == nil {
		weeklyPicks = models.NewWeeklyPicks(userID, season, week)
	}

	// A change touching a final game, by adding, changing or removing a pick
	// on it, re-scores the member's week.
	touchesFinalGame := false
	for _, pick := range weeklyPicks.Picks {
		if game, ok := gameMap[pick.GameID]; ok && replaceable[pick.GameID] && game.IsCompleted() {
			touchesFinalGame = true
		}
	}

	accepted := make([]models.Pick, 0, len(newPicks))
	var locked []models.Game
	for _, p := range newPicks {
		game, inWeek := gameMap[p.GameID]
		switch {
		case !inWeek:
			logger.Warnf("Ignoring pick for user %d on game %d: not a game of season %d week %d", userID, p.GameID, season, week)
		case !replaceable[p.GameID]:
			if !containsGame(locked, game.ID) {
				locked = append(locked, game)
			}
		default:
			pick := *p
			if s.resultCalcService != nil && game.PastKickoff() {
				// Only a correction reaches a started game: give its pick a
				// result now, inside the same upsert (void on a game
				// postponed or cancelled).
				pick.Result = s.CalculatePickResult(&pick, &game)
			}
			touchesFinalGame = touchesFinalGame || game.IsCompleted()
			accepted = append(accepted, pick)
		}
	}
	sort.SliceStable(locked, func(i, j int) bool { return locked[i].Date.Before(locked[j].Date) })

	weeklyPicks.ReplacePicksForScheduledGames(accepted, replaceable)

	// Single upsert operation - this will trigger only ONE change stream event!
	if err := s.weeklyPicksRepo.Upsert(ctx, weeklyPicks); err != nil {
		return nil, fmt.Errorf("failed to upsert weekly picks: %w", err)
	}

	logger.Infof("Updated picks for user %d, season %d, week %d: wrote %d picks, ignored picks on %d games past Kickoff or off the board (admin correction: %t)",
		userID, season, week, len(accepted), len(locked), correction)

	if touchesFinalGame {
		s.rescoreAfterFinalGameChange(ctx, userID, season, week)
	}

	// Also trigger scoring for any categories that might now be complete due to pick updates
	s.checkAndTriggerScoring(ctx, season, week, gameMap)

	return locked, nil
}

func containsGame(games []models.Game, id int) bool {
	for _, g := range games {
		if g.ID == id {
			return true
		}
	}
	return false
}

// rescoreAfterFinalGameChange re-scores the member's week in the memory scorer
// after a change to picks on a final game, and broadcasts club scores when the
// member's points moved.
func (s *PickService) rescoreAfterFinalGameChange(ctx context.Context, userID, season, week int) {
	if s.memoryScorer == nil {
		return
	}
	logger := logging.WithPrefix("PickService")
	logger.Infof("Recalculating MemoryParlayScorer for user %d due to completed game pick changes", userID)

	// Get the current score before recalculation to detect changes
	var beforeScore *models.ParlayScore
	if currentScore, exists := s.memoryScorer.GetUserScore(season, week, userID); exists {
		beforeScore = currentScore
	}

	if _, err := s.memoryScorer.RecalculateUserScore(ctx, season, week, userID); err != nil {
		logger.Warnf("Failed to recalculate memory parlay score for user %d: %v", userID, err)
		return
	}

	var afterScore *models.ParlayScore
	if newScore, exists := s.memoryScorer.GetUserScore(season, week, userID); exists {
		afterScore = newScore
	}

	// Compare scores to detect actual changes
	scoreChanged := false
	if beforeScore == nil && afterScore != nil {
		scoreChanged = true
	} else if beforeScore != nil && afterScore == nil {
		scoreChanged = true
	} else if beforeScore != nil && afterScore != nil {
		scoreChanged = beforeScore.TotalPoints != afterScore.TotalPoints
	}

	if scoreChanged {
		logger.Infof("Club score changed for user %d: %v → %v, broadcasting SSE update",
			userID, getScorePoints(beforeScore), getScorePoints(afterScore))
		if s.parlayService != nil {
			s.parlayService.TriggerScoreBroadcast(season, week)
		}
	} else {
		logger.Debugf("Club score unchanged for user %d (%v), skipping SSE broadcast",
			userID, getScorePoints(afterScore))
	}
}

// GetAllPicksForWeek returns individual Pick objects for compatibility with existing code
// This method maintains backward compatibility while using WeeklyPicks storage internally
func (s *PickService) GetAllPicksForWeek(ctx context.Context, season, week int) ([]models.Pick, error) {
	// Get all weekly picks documents
	allWeeklyPicks, err := s.weeklyPicksRepo.FindAllByWeek(ctx, season, week)
	if err != nil {
		return nil, fmt.Errorf("failed to get weekly picks: %w", err)
	}

	// Convert to individual picks with UserID populated
	var allPicks []models.Pick
	for _, weeklyPicks := range allWeeklyPicks {
		individualPicks := weeklyPicks.ToIndividualPicks()
		allPicks = append(allPicks, individualPicks...)
	}

	return allPicks, nil
}

// GetPicksForAnalytics retrieves picks for analytics calculations with enriched team names
func (s *PickService) GetPicksForAnalytics(ctx context.Context, season int, week *int, allSeasons bool) ([]models.Pick, error) {
	var picks []*models.Pick

	if allSeasons {
		// Get all weekly picks for season and convert to individual picks
		allWeeklyPicks, err := s.weeklyPicksRepo.FindBySeason(ctx, season)
		if err != nil {
			return nil, err
		}
		// Convert to individual picks
		var pickPtrs []*models.Pick
		for _, weeklyPicks := range allWeeklyPicks {
			individualPicks := weeklyPicks.ToIndividualPicks()
			for i := range individualPicks {
				pickPtrs = append(pickPtrs, &individualPicks[i])
			}
		}
		picks = pickPtrs
	} else if week != nil {
		// Get weekly picks for specific week and convert to individual picks
		allWeeklyPicks, err := s.weeklyPicksRepo.FindAllByWeek(ctx, season, *week)
		if err != nil {
			return nil, err
		}
		// Convert to individual picks
		var pickPtrs []*models.Pick
		for _, weeklyPicks := range allWeeklyPicks {
			individualPicks := weeklyPicks.ToIndividualPicks()
			for i := range individualPicks {
				pickPtrs = append(pickPtrs, &individualPicks[i])
			}
		}
		picks = pickPtrs
	} else {
		// Get all weekly picks for entire season and convert to individual picks
		allWeeklyPicks, err := s.weeklyPicksRepo.FindBySeason(ctx, season)
		if err != nil {
			return nil, err
		}
		// Convert to individual picks
		var pickPtrs []*models.Pick
		for _, weeklyPicks := range allWeeklyPicks {
			individualPicks := weeklyPicks.ToIndividualPicks()
			for i := range individualPicks {
				pickPtrs = append(pickPtrs, &individualPicks[i])
			}
		}
		picks = pickPtrs
	}

	// Enrich picks with team names for analytics
	enrichedPicks := make([]models.Pick, len(picks))
	for i, pick := range picks {
		enrichedPick := *pick

		// Get game data to populate team names
		game, err := s.gameRepo.FindByESPNID(ctx, pick.GameID)
		if err == nil && game != nil {
			s.populateTeamName(&enrichedPick, game)
		}

		enrichedPicks[i] = enrichedPick
	}

	return enrichedPicks, nil
}

// populateTeamName populates the TeamName field based on TeamID and game data
func (s *PickService) populateTeamName(pick *models.Pick, game *models.Game) {
	switch pick.PickType {
	case models.PickTypeOverUnder:
		if pick.TeamID == 98 {
			pick.TeamName = "UND" // Use consistent abbreviation for analytics
		} else if pick.TeamID == 99 {
			pick.TeamName = "OVR" // Use consistent abbreviation for analytics
		}
	case models.PickTypeSpread:
		// Get team abbreviation from ID mapping
		teamAbbr := s.getTeamNameFromID(pick.TeamID, game)
		pick.TeamName = teamAbbr // Use clean abbreviation for analytics
	}
}

// checkAndTriggerScoring checks if any parlay categories are now complete and triggers scoring.
// It waits on legacy parlay categories even in modern seasons, not on Game
// Days: in most weeks Thursday through Monday is the one regular category.
// Only triggers scoring for categories whose games have all settled (completed,
// postponed or cancelled) - not for pending games
func (s *PickService) checkAndTriggerScoring(ctx context.Context, season, week int, gameMap map[int]models.Game) {
	logger := logging.WithPrefix("PickService")
	// Group games by category for this week
	weekCategoryGames := make(map[models.ParlayCategory][]models.Game)

	for _, game := range gameMap {
		if game.Week == week {
			category := models.CategorizeGameByDate(game.Date, season, game.Week)
			weekCategoryGames[category] = append(weekCategoryGames[category], game)
		}
	}

	// Check each category for completion
	for category, games := range weekCategoryGames {
		// Skip categories that have any unsettled games - no need to trigger scoring
		allSettled := true
		for _, game := range games {
			if !game.IsSettled() {
				allSettled = false
			}
		}

		// Only trigger scoring if ALL games in the category are settled (no
		// pending games) and there are games in the category
		if allSettled && len(games) > 0 {
			logger.Infof("Parlay category %s completed for Week %d, triggering scoring", category, week)
			if err := s.ProcessParlayCategory(ctx, season, week, category); err != nil {
				logger.Errorf("Failed to process parlay category %s for Week %d: %v", category, week, err)
			}
		}
	}
}

// ===== MODERN SCORING: 2025+ Daily Parlay System =====

// ProcessDailyParlayScoring calculates and saves daily parlay scores for modern seasons (2025+)
func (s *PickService) ProcessDailyParlayScoring(ctx context.Context, season, week int) error {
	// Delegate to specialized ParlayService
	return s.parlayService.ProcessDailyParlayScoring(ctx, season, week)
}

// CalculateUserDailyParlayScores calculates points for each day for a user in modern seasons
func (s *PickService) CalculateUserDailyParlayScores(ctx context.Context, userID, season, week int, games []models.Game) (map[string]int, error) {
	logger := logging.WithPrefix("PickService")
	// Get user's picks for the week
	userPicks, err := s.GetUserPicksForWeek(ctx, userID, season, week)
	if err != nil {
		return nil, fmt.Errorf("failed to get user picks: %w", err)
	}

	// Group picks by Pacific timezone date
	dailyPickGroups := models.GroupPicksByDay(userPicks.Picks, games)

	// Calculate points for each day
	dailyScores := make(map[string]int)
	for date, picks := range dailyPickGroups {
		points := models.CalculateDailyParlayPoints(picks)
		if points > 0 {
			dailyScores[date] = points
		}

		logger.Debugf("User %d, Date %s: %d picks → %d points", userID, date, len(picks), points)
	}

	return dailyScores, nil
}

// UpdateUserDailyParlayRecord updates a user's daily parlay record in the database
func (s *PickService) UpdateUserDailyParlayRecord(ctx context.Context, userID, season, week int, dailyScores map[string]int) error {
	logger := logging.WithPrefix("PickService")
	// Calculate total points for the week
	totalPoints := 0
	logger.Debugf("User %d daily scores before save: %+v", userID, dailyScores)
	for date, points := range dailyScores {
		logger.Debugf("User %d adding %d points from date %s", userID, points, date)
		totalPoints += points
	}
	logger.Debugf("User %d calculated total points: %d", userID, totalPoints)

	// Note: Scores are now managed in-memory by MemoryParlayScorer
	// Database storage removed to prevent dual tracking
	logger.Debugf("ProcessUserDailyParlayScoring completed - UserID=%d, Season=%d, Week=%d, TotalPoints=%d",
		userID, season, week, totalPoints)

	return nil
}

// CheckWeekHasParlayScores checks if parlay scores already exist for a given week
func (s *PickService) CheckWeekHasParlayScores(ctx context.Context, season, week int) (bool, error) {
	// Check MemoryParlayScorer for existing scores
	if s.memoryScorer != nil {
		scores := s.memoryScorer.GetWeekScores(season, week)
		return len(scores) > 0, nil
	}
	return false, nil
}

// getScorePoints helper function to extract points from ParlayScore for logging
func getScorePoints(score *models.ParlayScore) interface{} {
	if score == nil {
		return "nil"
	}
	return score.TotalPoints
}

// sortPicksByGameTime sorts picks by their corresponding game start times
// Uses the same sorting logic as sortGamesByKickoffTime for consistency
func (s *PickService) sortPicksByGameTime(picks []models.Pick, gameMap map[int]models.Game) {
	sort.Slice(picks, func(i, j int) bool {
		gameI, existsI := gameMap[picks[i].GameID]
		gameJ, existsJ := gameMap[picks[j].GameID]

		// If either game doesn't exist, maintain original order
		if !existsI || !existsJ {
			return i < j
		}

		// Primary sort: by game date/time
		if gameI.Date.Unix() != gameJ.Date.Unix() {
			return gameI.Date.Before(gameJ.Date)
		}

		// Secondary sort: alphabetically by home team name for same kickoff time
		return gameI.Home < gameJ.Home
	})
}

// ResetPickResultsForGame resets all pick results for a specific game back to pending
// Used when games transition from completed back to in_play or scheduled states
func (s *PickService) ResetPickResultsForGame(ctx context.Context, game *models.Game) error {
	logger := logging.WithPrefix("PickService")
	logger.Infof("Resetting pick results to pending for game %d", game.ID)

	// Get all picks for this week to find picks for this specific game
	allPicks, err := s.GetAllPicksForWeek(ctx, game.Season, game.Week)
	if err != nil {
		return fmt.Errorf("failed to get picks for week %d: %w", game.Week, err)
	}

	// Filter picks for this specific game and create individual pick updates
	var pickUpdates []database.PickUpdate
	for _, pick := range allPicks {
		if pick.GameID == game.ID && pick.Result != models.PickResultPending {
			// Only reset non-pending picks - create individual update for each pick type
			pickUpdate := database.PickUpdate{
				UserID:   pick.UserID,
				PickType: string(pick.PickType),
				Result:   models.PickResultPending,
			}
			pickUpdates = append(pickUpdates, pickUpdate)
		}
	}

	if len(pickUpdates) == 0 {
		logger.Debugf("All picks for game %d are already pending", game.ID)
		return nil
	}

	// Update individual pick results (handles multiple picks per user per game correctly)
	if err := s.weeklyPicksRepo.UpdateIndividualPickResults(ctx, game.Season, game.Week, game.ID, pickUpdates); err != nil {
		return fmt.Errorf("failed to reset individual pick results for game %d: %w", game.ID, err)
	}

	logger.Infof("Reset %d individual pick results to pending for game %d", len(pickUpdates), game.ID)
	return nil
}

// PopulateParlayScores populates parlay scores for all users in the provided list
// This is used by handlers to ensure all users have their cumulative scores populated
func (s *PickService) PopulateParlayScores(ctx context.Context, userPicksList []*models.UserPicks, season, week int) error {
	if s.memoryScorer == nil {
		return fmt.Errorf("memory scorer not available")
	}

	for _, userPicks := range userPicksList {
		// Get season total up to current week for ParlayPoints (cumulative)
		seasonTotal := s.memoryScorer.GetUserSeasonTotal(season, week, userPicks.UserID)
		userPicks.Record.ParlayPoints = seasonTotal

		// Get current week's points for WeeklyPoints display
		if weekParlayScore, exists := s.memoryScorer.GetUserScore(season, week, userPicks.UserID); exists {
			userPicks.Record.WeeklyPoints = weekParlayScore.TotalPoints
		} else {
			userPicks.Record.WeeklyPoints = 0
		}
	}

	return nil
}
