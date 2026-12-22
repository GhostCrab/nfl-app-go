package services

import "nfl-app-go/database"

// PickRepositories are the stores the pick services read and write.
type PickRepositories struct {
	WeeklyPicks *database.MongoWeeklyPicksRepository
	Games       *database.MongoGameRepository
	Members     *database.MongoUserRepository
}

// PickServices are the services that keep, grade and score picks, wired to
// each other.
type PickServices struct {
	Picks     *PickService
	Parlays   *ParlayService
	Analytics *AnalyticsService
	Scorer    *MemoryParlayScorer
}

// NewPickServices builds the pick services over one set of repositories. It is
// the only place that wires them, so main and the test harnesses run the same
// services. They refer to each other in a circle, so the references back are
// filled in once every service exists.
//
// It starts nothing and reads nothing: the caller warms the scorer
// (InitializeClubScores) and sets the broadcasters.
func NewPickServices(repos PickRepositories) PickServices {
	picks := NewPickService(repos.WeeklyPicks, repos.Games, repos.Members)
	parlays := NewParlayService(repos.WeeklyPicks, repos.Games)
	scorer := NewMemoryParlayScorer(parlays, picks)

	picks.parlayService = parlays
	picks.resultCalcService = NewResultCalculationService(repos.WeeklyPicks, repos.Games, picks)
	picks.memoryScorer = scorer
	parlays.memoryScorer = scorer

	return PickServices{
		Picks:     picks,
		Parlays:   parlays,
		Analytics: NewAnalyticsService(repos.WeeklyPicks, repos.Games, repos.Members),
		Scorer:    scorer,
	}
}
