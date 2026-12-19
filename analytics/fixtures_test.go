package analytics

import (
	"testing"
	"time"

	"nfl-app-go/models"
)

// pacific parses a Pacific wall-clock time such as "2026-09-13 10:00".
func pacific(t *testing.T, s string) time.Time {
	t.Helper()
	ts, err := time.ParseInLocation("2006-01-02 15:04", s, models.GetPacificTimeLocation())
	if err != nil {
		t.Fatalf("bad time %q: %v", s, err)
	}
	return ts
}

// final builds a completed game with a Locked Line. spread is the home
// team's line (negative = home favored).
func final(t *testing.T, id, season, week int, kickoff, away string, awayScore int, home string, homeScore int, spread, total float64) models.Game {
	t.Helper()
	return models.Game{
		ID: id, Season: season, Week: week, Date: pacific(t, kickoff),
		Away: away, Home: home, AwayScore: awayScore, HomeScore: homeScore,
		State: models.GameStateCompleted, Odds: &models.Odds{Spread: spread, OU: total},
	}
}

// scheduled builds a game not yet played, with a line.
func scheduled(t *testing.T, id, season, week int, kickoff, away, home string, spread, total float64) models.Game {
	t.Helper()
	return models.Game{
		ID: id, Season: season, Week: week, Date: pacific(t, kickoff),
		Away: away, Home: home, State: models.GameStateScheduled,
		Odds: &models.Odds{Spread: spread, OU: total},
	}
}
