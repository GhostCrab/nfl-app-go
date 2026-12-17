package models

import (
	"testing"
	"time"
)

// Unit tests for scoring a set of picks. Both the modern Daily Parlay and the
// legacy category parlay take the same results, so a void pick, from a game
// postponed or cancelled, must score the same in each: like a push, it counts
// toward the two-pick minimum and earns no point.

func picksWith(results ...PickResult) []Pick {
	picks := make([]Pick, len(results))
	for i, r := range results {
		picks[i] = Pick{GameID: 900 + i, Result: r}
	}
	return picks
}

func TestParlayPointsScoreAVoidPickLikeAPush(t *testing.T) {
	cases := []struct {
		name    string
		results []PickResult
		want    int
	}{
		{"one void and one win score the win", []PickResult{PickResultVoid, PickResultWin}, 1},
		{"one push and one win score the win", []PickResult{PickResultPush, PickResultWin}, 1},
		{"a void counts toward the minimum, a lone win does not", []PickResult{PickResultWin}, 0},
		{"two voids score nothing", []PickResult{PickResultVoid, PickResultVoid}, 0},
		{"a void does not rescue a loss", []PickResult{PickResultVoid, PickResultWin, PickResultLoss}, 0},
		{"a void does not settle a pending pick", []PickResult{PickResultVoid, PickResultWin, PickResultPending}, 0},
		{"three wins and a void score three", []PickResult{PickResultWin, PickResultWin, PickResultVoid, PickResultWin}, 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			picks := picksWith(tc.results...)
			if got := CalculateDailyParlayPoints(picks); got != tc.want {
				t.Errorf("CalculateDailyParlayPoints(%v) = %d; want %d", tc.results, got, tc.want)
			}
			if got := CalculateParlayPoints(picks); got != tc.want {
				t.Errorf("CalculateParlayPoints(%v) = %d; want %d", tc.results, got, tc.want)
			}
		})
	}
}

// A game moved to a new start time takes its picks to the Game Day of that
// time: the 2020 PIT-BAL Thanksgiving game, played the next Wednesday.
func TestGroupPicksByDayFollowsAGameMovedToAnotherGameDay(t *testing.T) {
	pacific := GetPacificTimeLocation()
	thanksgiving := time.Date(2020, time.November, 26, 17, 20, 0, 0, pacific)
	wednesday := time.Date(2020, time.December, 2, 12, 40, 0, 0, pacific)
	sunday := time.Date(2020, time.November, 29, 10, 0, 0, 0, pacific)

	picks := []Pick{{GameID: 1, Result: PickResultPending}, {GameID: 2, Result: PickResultPending}}
	games := []Game{
		{ID: 1, Week: 12, Away: "BAL", Home: "PIT", Date: thanksgiving},
		{ID: 2, Week: 12, Away: "CLE", Home: "JAX", Date: sunday},
	}
	if days := GroupPicksByDay(picks, games); len(days["2020-11-26"]) != 1 {
		t.Fatalf("before the move, Thanksgiving holds %d picks; want the PIT-BAL pick (days: %v)", len(days["2020-11-26"]), days)
	}

	games[0].Date = wednesday
	days := GroupPicksByDay(picks, games)
	if len(days["2020-11-26"]) != 0 {
		t.Errorf("after the move, Thanksgiving still holds %v; want none", days["2020-11-26"])
	}
	if got := days["2020-12-02"]; len(got) != 1 || got[0].GameID != 1 {
		t.Errorf("after the move, Wednesday Dec 2 holds %v; want the PIT-BAL pick", got)
	}
}
