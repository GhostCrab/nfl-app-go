package services

import (
	"time"

	"nfl-app-go/database"
)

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
	ClubPicks *ClubPicks
}

// NewPickServices builds the pick services over one set of repositories. It is
// the only place that wires them, so main and the test harnesses run the same
// services. They refer to each other in a circle, so the references back are
// filled in once every service exists.
//
// It starts nothing and reads nothing: the caller warms the scorer
// (InitializeClubScores) and sets the broadcasters.
//
// now is the one clock they judge Reveal Time, the Locked Line and the current
// week by: time.Now in main, a fixed moment in tests. It can't be changed later.
func NewPickServices(repos PickRepositories, now func() time.Time) PickServices {
	picks := NewPickService(repos.WeeklyPicks, repos.Games, repos.Members)
	parlays := NewParlayService(repos.WeeklyPicks, repos.Games)
	scorer := NewMemoryParlayScorer(parlays, picks)

	picks.parlayService = parlays
	picks.resultCalcService = NewResultCalculationService(repos.WeeklyPicks, repos.Games, picks)
	picks.memoryScorer = scorer
	picks.now = now
	scorer.now = now
	parlays.memoryScorer = scorer

	return PickServices{
		Picks:     picks,
		Parlays:   parlays,
		Analytics: NewAnalyticsService(repos.WeeklyPicks, repos.Games, repos.Members),
		Scorer:    scorer,
		ClubPicks: &ClubPicks{
			weeklyPicks: repos.WeeklyPicks,
			games:       repos.Games,
			members:     repos.Members,
			scorer:      scorer,
			now:         now,
		},
	}
}
