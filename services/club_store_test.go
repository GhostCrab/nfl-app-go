package services_test

import (
	"testing"
	"time"

	"nfl-app-go/database"
	"nfl-app-go/database/mongotest"
	"nfl-app-go/services"
)

// These tests sit at Seam 3: real services wired the way main wires them, over
// a throwaway database from the test harness, seeded with hand-built fixtures.

// newSeason is a newly configured CURRENT_SEASON, one past the season the app
// shipped with: the tests show it joins every list of seasons. member is the
// Club Member who holds the seeded picks; IDs start at 0.
const (
	newSeason = 2027
	member    = 0
)

// clubStore is a throwaway database with the repositories that seed it.
type clubStore struct {
	db          *database.MongoDB
	games       *database.MongoGameRepository
	weeklyPicks *database.MongoWeeklyPicksRepository
	members     *database.MongoUserRepository
}

func newClubStore(t *testing.T) clubStore {
	t.Helper()
	db := mongotest.New(t)
	return clubStore{
		db:          db,
		games:       database.NewMongoGameRepository(db),
		weeklyPicks: database.NewMongoWeeklyPicksRepository(db),
		members:     database.NewMongoUserRepository(db),
	}
}

// newScorer wires the parlay scorer the way main does, but starts
// nothing in the background.
func (c clubStore) newScorer() *services.MemoryParlayScorer {
	_, scorer := c.newPickService()
	return scorer
}

// newPickService wires the pick service and its parlay scorer the way main
// does, but starts nothing in the background.
func (c clubStore) newPickService() (*services.PickService, *services.MemoryParlayScorer) {
	wired := c.newPickServices(time.Now)
	return wired.Picks, wired.Scorer
}

// newPickServices wires the pick services the way main does, on the given clock.
func (c clubStore) newPickServices(now func() time.Time) services.PickServices {
	return services.NewPickServices(services.PickRepositories{WeeklyPicks: c.weeklyPicks, Games: c.games, Members: c.members}, now)
}
