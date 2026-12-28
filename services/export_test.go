package services

import (
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

// Hooks for the external tests in services_test, which can use the test
// harness (this package's own tests can't: mongotest imports config, which
// imports services).

// PointESPNAt sends the ESPN service's scoreboard requests to url.
func PointESPNAt(e *ESPNService, url string) { e.baseURL = url }

// RunScoreUpdate runs one scoreboard update cycle. It skips the cycle's odds
// fetch, which goes to a fixed ESPN address.
func RunScoreUpdate(bu *BackgroundUpdater) {
	bu.lastOddsUpdate = time.Now()
	bu.updateGames()
}

// RecordSeedPasswords keeps the passwords the seeder gives out from here on,
// which nothing else reveals.
func RecordSeedPasswords(s *UserSeeder) *[]string {
	var given []string
	next := s.newPassword
	s.newPassword = func() string {
		password := next()
		given = append(given, password)
		return password
	}
	return &given
}

// ChangeInfo is what the change stream watcher passes on about one change.
func ChangeInfo(change bson.M, collection, operation string) ChangeEvent {
	return (&ChangeStreamWatcher{}).extractChangeInfo(change, collection, operation)
}

// WatchedGameChanges is the filter the watcher puts on changes to games.
func WatchedGameChanges() mongo.Pipeline { return watchedGameChanges() }
