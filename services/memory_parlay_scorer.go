package services

import (
	"context"
	"fmt"
	"nfl-app-go/logging"
	"nfl-app-go/models"
	"sync"
	"time"
)

// WeeklyUserScores represents all users' scores for a specific week
type WeeklyUserScores struct {
	Season     int
	Week       int
	UserScores map[int]*models.ParlayScore // userID -> score
	UpdatedAt  time.Time
}

// MemoryParlayScorer manages parlay scores in memory
type MemoryParlayScorer struct {
	mu            sync.RWMutex
	weeklyScores  map[string]*WeeklyUserScores // "season-week" -> scores
	parlayService *ParlayService
	pickService   *PickService
	logger        *logging.Logger
	now           func() time.Time // the clock that caps season totals at the current week
}

// NewMemoryParlayScorer creates a new in-memory parlay scorer
func NewMemoryParlayScorer(parlayService *ParlayService, pickService *PickService) *MemoryParlayScorer {
	return &MemoryParlayScorer{
		weeklyScores:  make(map[string]*WeeklyUserScores),
		parlayService: parlayService,
		pickService:   pickService,
		logger:        logging.WithPrefix("MemoryParlayScorer"),
		now:           time.Now,
	}
}

// GetUserScore gets a user's parlay score for a specific week
func (mps *MemoryParlayScorer) GetUserScore(season, week, userID int) (*models.ParlayScore, bool) {
	mps.mu.RLock()
	defer mps.mu.RUnlock()

	key := fmt.Sprintf("%d-%d", season, week)
	weekScores, exists := mps.weeklyScores[key]
	if !exists {
		return nil, false
	}

	userScore, exists := weekScores.UserScores[userID]
	if !exists {
		return nil, false
	}

	// Return a copy to prevent external modifications
	scoreCopy := *userScore
	return &scoreCopy, true
}

// GetWeekScores gets all users' scores for a specific week
func (mps *MemoryParlayScorer) GetWeekScores(season, week int) []*models.ParlayScore {
	mps.mu.RLock()
	defer mps.mu.RUnlock()

	key := fmt.Sprintf("%d-%d", season, week)
	weekScores, exists := mps.weeklyScores[key]
	if !exists {
		return []*models.ParlayScore{}
	}

	scores := make([]*models.ParlayScore, 0, len(weekScores.UserScores))
	for _, score := range weekScores.UserScores {
		scoreCopy := *score
		scores = append(scores, &scoreCopy)
	}

	return scores
}

// SeasonPoints returns every scored user's total points for each scored week
// of a season, as userID -> week -> points, in one consistent read.
func (mps *MemoryParlayScorer) SeasonPoints(season int) map[int]map[int]int {
	mps.mu.RLock()
	defer mps.mu.RUnlock()

	points := make(map[int]map[int]int)
	for _, weekScores := range mps.weeklyScores {
		if weekScores.Season != season {
			continue
		}
		for userID, score := range weekScores.UserScores {
			if points[userID] == nil {
				points[userID] = make(map[int]int)
			}
			points[userID][weekScores.Week] = score.TotalPoints
		}
	}
	return points
}

// CalculateAndStoreWeekScores calculates and stores scores for all users in a
// specific week. A user whose score can't be calculated keeps the one they had.
func (mps *MemoryParlayScorer) CalculateAndStoreWeekScores(ctx context.Context, season, week int) error {
	// Get all users who made picks for this week
	allUserScores, err := mps.pickService.CalculateAllUsersParlayScores(ctx, season, week)
	if err != nil {
		return fmt.Errorf("failed to calculate parlay scores: %w", err)
	}

	// Convert to ParlayScore models
	userScores := make(map[int]*models.ParlayScore)
	for userID, scores := range allUserScores {
		parlayScore := models.CreateParlayScore(userID, season, week, scores)
		userScores[userID] = parlayScore
	}

	// Store in memory
	mps.mu.Lock()
	defer mps.mu.Unlock()

	key := fmt.Sprintf("%d-%d", season, week)
	if before, exists := mps.weeklyScores[key]; exists {
		for userID, score := range before.UserScores {
			if _, calculated := userScores[userID]; !calculated {
				userScores[userID] = score
			}
		}
	}
	mps.weeklyScores[key] = &WeeklyUserScores{
		Season:     season,
		Week:       week,
		UserScores: userScores,
		UpdatedAt:  time.Now(),
	}

	return nil
}

// RecalculateUserScore recalculates and updates a specific user's score for a week
func (mps *MemoryParlayScorer) RecalculateUserScore(ctx context.Context, season, week, userID int) (*models.ParlayScore, error) {
	// Calculate fresh scores
	scores, err := mps.parlayService.CalculateUserParlayScore(ctx, userID, season, week)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate user parlay score: %w", err)
	}

	parlayScore := models.CreateParlayScore(userID, season, week, scores)

	// Update in memory
	mps.mu.Lock()
	defer mps.mu.Unlock()

	key := fmt.Sprintf("%d-%d", season, week)
	weekScores, exists := mps.weeklyScores[key]
	if !exists {
		// Initialize week if it doesn't exist
		weekScores = &WeeklyUserScores{
			Season:     season,
			Week:       week,
			UserScores: make(map[int]*models.ParlayScore),
			UpdatedAt:  time.Now(),
		}
		mps.weeklyScores[key] = weekScores
	}

	weekScores.UserScores[userID] = parlayScore
	weekScores.UpdatedAt = time.Now()

	mps.logger.Debugf("Updated score for user %d: %d points (season %d, week %d)",
		userID, parlayScore.TotalPoints, season, week)

	return parlayScore, nil
}

// InitializeClubScores calculates and loads all club scores into memory on startup
func (mps *MemoryParlayScorer) InitializeClubScores(ctx context.Context, currentSeason int) error {
	mps.logger.Info("Initializing club scores by calculating all parlay scores")

	if mps.parlayService == nil {
		mps.logger.Error("ParlayService is nil, cannot initialize scores")
		return fmt.Errorf("parlayService is nil")
	}

	if mps.pickService == nil {
		mps.logger.Error("PickService is nil, cannot initialize scores")
		return fmt.Errorf("pickService is nil")
	}

	for _, season := range models.SeasonsWithData(currentSeason) {
		mps.logger.Infof("Calculating scores for season %d", season)
		for week := 1; week <= 18; week++ {
			err := mps.CalculateAndStoreWeekScores(ctx, season, week)
			if err != nil {
				mps.logger.Warnf("Failed to calculate scores for season %d, week %d: %v",
					season, week, err)
				continue
			}
		}
	}

	mps.logger.Infof("Finished initializing parlay scores for all seasons")
	return nil
}

// GetUserSeasonTotal calculates the total season points for a user up to a specific week
// The throughWeek parameter is capped at the actual current week to prevent future weeks from counting
func (mps *MemoryParlayScorer) GetUserSeasonTotal(season, throughWeek, userID int) int {
	mps.mu.RLock()
	defer mps.mu.RUnlock()

	// Cap throughWeek at the current week to prevent future weeks from being included in cumulative totals
	actualCurrentWeek := models.GetNFLWeekForDate(mps.now(), season)
	if throughWeek > actualCurrentWeek {
		throughWeek = actualCurrentWeek
	}

	totalPoints := 0
	for week := 1; week <= throughWeek; week++ {
		key := fmt.Sprintf("%d-%d", season, week)
		if weekScores, exists := mps.weeklyScores[key]; exists {
			if userScore, exists := weekScores.UserScores[userID]; exists {
				totalPoints += userScore.TotalPoints
			}
		}
	}

	return totalPoints
}
