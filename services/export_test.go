package services

import "time"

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
