package services

import (
	"testing"
	"time"

	"nfl-app-go/models"
)

// Unit tests for the background updater's scoring triggers: a week or parlay
// category is ready to score once every game in it has settled. A postponed or
// cancelled game is settled, or its week would never score.
func TestScoringTriggersTreatCalledOffGamesAsSettled(t *testing.T) {
	pacific := models.GetPacificTimeLocation()
	sunday := time.Date(2026, time.September, 20, 10, 0, 0, 0, pacific)
	weekWith := func(last models.GameState) []models.Game {
		return []models.Game{
			{ID: 1, Week: 2, Date: sunday, State: models.GameStateCompleted},
			{ID: 2, Week: 2, Date: sunday.Add(3 * time.Hour), State: last},
		}
	}
	updater := &BackgroundUpdater{currentSeason: 2026}
	regular := WeekCategory{Week: 2, Category: models.ParlayRegular}

	cases := []struct {
		last  models.GameState
		ready bool
	}{
		{models.GameStateCompleted, true},
		{models.GameStatePostponed, true},
		{models.GameStateCancelled, true},
		{models.GameStateInPlay, false},
		{models.GameStateScheduled, false},
	}
	for _, tc := range cases {
		t.Run(string(tc.last), func(t *testing.T) {
			games := weekWith(tc.last)
			if got := updater.checkForCompletedParlayCategories(games)[regular]; got != tc.ready {
				t.Errorf("Sunday's category ready to score = %t; want %t", got, tc.ready)
			}
			weeks := updater.checkForCompletedWeeks(games)
			if got := len(weeks) == 1 && weeks[0] == 2; got != tc.ready {
				t.Errorf("week 2 ready to score = %t (weeks %v); want %t", got, weeks, tc.ready)
			}
		})
	}
}
