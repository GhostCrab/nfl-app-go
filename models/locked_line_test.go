package models

import (
	"testing"
	"time"
)

// lockedLineGames turns (week, RFC3339 kickoff) pairs into games.
func lockedLineGames(t *testing.T, entries map[int][]string) []Game {
	t.Helper()
	var games []Game
	id := 1
	for week, kickoffs := range entries {
		for _, k := range kickoffs {
			games = append(games, Game{ID: id, Week: week, Season: 2026, Date: mustTime(t, k)})
			id++
		}
	}
	return games
}

// Real 2026 kickoffs pulled from the games collection. Week 1 opens on a
// Wednesday; every other week opens Thursday.
func schedule2026(t *testing.T) []Game {
	t.Helper()
	return lockedLineGames(t, map[int][]string{
		1: {"2026-09-10T00:20:00Z", "2026-09-13T17:00:00Z", "2026-09-15T00:15:00Z"},
		2: {"2026-09-18T00:15:00Z", "2026-09-20T17:00:00Z", "2026-09-22T00:15:00Z"},
		3: {"2026-09-25T00:15:00Z", "2026-09-27T17:00:00Z", "2026-09-29T00:15:00Z"},
		4: {"2026-10-02T00:15:00Z", "2026-10-04T17:00:00Z", "2026-10-06T00:15:00Z"},
	})
}

func TestLockedLineTime(t *testing.T) {
	games := schedule2026(t)
	pacific := GetPacificTimeLocation()

	tests := []struct {
		week int
		want string // Pacific wall-clock
		why  string
	}{
		{1, "2026-09-08 23:59:59", "Wednesday opener locks Tuesday 11:59:59 PM"},
		{2, "2026-09-16 22:00:00", "Wednesday 10 PM before Thursday opener"},
		{3, "2026-09-23 22:00:00", "Wednesday 10 PM before Thursday opener"},
		{4, "2026-09-30 22:00:00", "Wednesday 10 PM before Thursday opener"},
	}

	for _, tc := range tests {
		got, ok := LockedLineTime(tc.week, games)
		if !ok {
			t.Errorf("week %d: expected a Locked Line time, got none", tc.week)
			continue
		}
		if g := got.In(pacific).Format("2006-01-02 15:04:05"); g != tc.want {
			t.Errorf("week %d: Locked Line time = %s, want %s (%s)", tc.week, g, tc.want, tc.why)
		}
	}
}

func TestLockedLineTimeWithNoGamesHasNoLock(t *testing.T) {
	if _, ok := LockedLineTime(17, schedule2026(t)); ok {
		t.Error("week with no games should have no Locked Line time")
	}
}

// The line must never lock after the week's first kickoff, or odds would stay
// editable into a live game. This is what the Wednesday special case protects.
func TestLockedLineAlwaysPrecedesFirstKickoff(t *testing.T) {
	games := schedule2026(t)

	for week := 1; week <= 4; week++ {
		lock, ok := LockedLineTime(week, games)
		if !ok {
			t.Fatalf("week %d: no Locked Line time", week)
		}

		var first time.Time
		for _, g := range games {
			if g.Week == week && (first.IsZero() || g.Date.Before(first)) {
				first = g.Date
			}
		}
		if !lock.Before(first) {
			t.Errorf("week %d: Locked Line time %s is not before first kickoff %s", week, lock, first)
		}
	}
}

// 2026 has a second Wednesday kickoff: Thanksgiving Eve in week 12. The lock is
// driven by the schedule, not a hardcoded week number, so it is handled the same
// way as the season opener without any extra special-casing.
func TestLockedLineTimeHandlesThanksgivingEveWednesday(t *testing.T) {
	games := lockedLineGames(t, map[int][]string{
		11: {"2026-11-20T01:15:00Z"},
		12: {"2026-11-26T01:00:00Z", "2026-11-26T18:00:00Z", "2026-11-27T20:00:00Z"},
		13: {"2026-12-04T01:15:00Z"},
	})

	got, ok := LockedLineTime(12, games)
	if !ok {
		t.Fatal("expected a Locked Line time for week 12")
	}
	const want = "2026-11-24 23:59:59"
	if g := got.In(GetPacificTimeLocation()).Format("2006-01-02 15:04:05"); g != want {
		t.Errorf("week 12 Locked Line time = %s, want %s (Tuesday before the Wednesday game)", g, want)
	}
}

func TestIsLineLocked(t *testing.T) {
	games := schedule2026(t)
	pacific := GetPacificTimeLocation()

	tests := []struct {
		week int
		now  time.Time
		want bool
		why  string
	}{
		{2, time.Date(2026, 9, 16, 21, 59, 0, 0, pacific), false, "a minute before Wednesday 10 PM"},
		{2, time.Date(2026, 9, 16, 22, 1, 0, 0, pacific), true, "a minute after Wednesday 10 PM"},
		{1, time.Date(2026, 9, 8, 23, 0, 0, 0, pacific), false, "Tuesday evening before a Wednesday opener"},
		{1, time.Date(2026, 9, 9, 8, 0, 0, 0, pacific), true, "Wednesday morning of a Wednesday opener"},
		{4, time.Date(2026, 9, 17, 12, 0, 0, 0, pacific), false, "two weeks out"},
		{17, time.Date(2027, 1, 1, 12, 0, 0, 0, pacific), false, "week with no games never locks"},
	}

	for _, tc := range tests {
		if got := IsLineLocked(tc.week, games, tc.now); got != tc.want {
			t.Errorf("week %d at %s: locked = %v, want %v (%s)", tc.week, tc.now, got, tc.want, tc.why)
		}
	}
}

// A game in a week whose Locked Line has taken effect, with no line posted, is
// off the board: it cannot be picked. Before the Locked Line, a game whose
// line isn't posted yet can still be picked.
func TestIsOffTheBoard(t *testing.T) {
	games := schedule2026(t)
	pacific := GetPacificTimeLocation()
	line := &Odds{Spread: -3, OU: 44.5}
	// A week-2 replay ESPN added late, and the Wednesday opener's late game.
	replay := Game{ID: 99, Week: 2, Season: 2026, Date: mustTime(t, "2026-09-22T00:15:00Z")}
	opener := Game{ID: 98, Week: 1, Season: 2026, Date: mustTime(t, "2026-09-15T00:15:00Z")}

	tests := []struct {
		game Game
		odds *Odds
		now  time.Time
		want bool
		why  string
	}{
		{replay, nil, time.Date(2026, 9, 16, 22, 1, 0, 0, pacific), true, "no line a minute after Wednesday 10 PM"},
		{replay, nil, time.Date(2026, 9, 16, 21, 59, 0, 0, pacific), false, "no line yet a minute before Wednesday 10 PM"},
		{replay, line, time.Date(2026, 9, 16, 22, 1, 0, 0, pacific), false, "a line, after the Locked Line"},
		{opener, nil, time.Date(2026, 9, 9, 8, 0, 0, 0, pacific), true, "no line on Wednesday of a Wednesday opener"},
		{opener, nil, time.Date(2026, 9, 8, 23, 0, 0, 0, pacific), false, "no line yet the Tuesday evening before a Wednesday opener"},
	}

	for _, tc := range tests {
		game := tc.game
		game.Odds = tc.odds
		if got := IsOffTheBoard(game, append(games, game), tc.now); got != tc.want {
			t.Errorf("week %d game at %s: off the board = %v, want %v (%s)", game.Week, tc.now, got, tc.want, tc.why)
		}
	}
}
