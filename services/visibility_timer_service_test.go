package services_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"nfl-app-go/models"
	"nfl-app-go/services"
)

// Seam 3 tests for the Reveal Time timer: which weeks its checks refresh, over
// the real club picks module and a clock the test moves.

// Each Reveal Time is refreshed once, by the first check to come after it. One
// that couldn't be refreshed, or whose games couldn't be read, is taken up again
// by the next check.
func TestTheTimerRefreshesEachRevealUntilItGoesOut(t *testing.T) {
	store := newClubStore(t)
	store.seedGames(t,
		game(970, 2, pacific(time.September, 19, 13, 0), models.GameStateScheduled),
		game(971, 2, pacific(time.September, 20, 17, 15), models.GameStateScheduled),
		game(972, 3, pacific(time.September, 23, 17, 15), models.GameStateScheduled))

	sunday, monday, thursday := pacific(time.September, 19, 10, 0), pacific(time.September, 20, 17, 15), pacific(time.September, 23, 17, 0)
	now := sunday.Add(-time.Minute)
	clock := func() time.Time { return now }
	var refreshed []string
	var fails error
	timer := services.NewVisibilityTimerService(store.newPickServices(clock).ClubPicks, newSeason, func(season, week int) error {
		refreshed = append(refreshed, fmt.Sprintf("%d week %d", season, week))
		return fails
	}, clock)

	for _, check := range []struct {
		name       string
		at         time.Time
		fails      error
		unreadable bool
		want       string
	}{
		{"before the Reveal Time", sunday.Add(-time.Second), nil, false, "[]"},
		{"at the Reveal Time", sunday, nil, false, "[2027 week 2]"},
		{"a minute later", sunday.Add(time.Minute), nil, false, "[]"},
		{"Monday's, which doesn't go out", monday.Add(time.Second), errors.New("no picks"), false, "[2027 week 2]"},
		{"Monday's again", monday.Add(time.Minute), nil, false, "[2027 week 2]"},
		{"after Monday's went out", monday.Add(2 * time.Minute), nil, false, "[]"},
		{"Thursday's, with games that can't be read", thursday.Add(time.Second), nil, true, "[]"},
		{"Thursday's again", thursday.Add(time.Minute), nil, false, "[2027 week 3]"},
	} {
		now, fails, refreshed = check.at, check.fails, nil
		if check.unreadable {
			store.breakGames(t, 5)
		}
		timer.Check(context.Background())
		if fmt.Sprint(refreshed) != check.want {
			t.Errorf("%s: refreshed %v; want %s", check.name, refreshed, check.want)
		}
		if check.unreadable {
			if _, err := store.db.GetCollection("games").DeleteOne(context.Background(), map[string]any{"id": 999}); err != nil {
				t.Fatal(err)
			}
		}
	}
}
