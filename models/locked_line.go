package models

import "time"

// LockedLineTime returns when a week's Locked Line takes effect, derived from that
// week's scheduled games rather than an assumed season-start calendar.
//
// Normal weeks lock at Wednesday 10 PM Pacific: the Wednesday immediately before the
// week's first game. Weeks whose first game falls on a Wednesday lock at Tuesday
// 11:59:59 PM instead, because a Wednesday 10 PM lock would land after that game has
// kicked off. In 2026 that covers both the season opener and Thanksgiving Eve (week
// 12); keying off the schedule rather than a week number means future midweek games
// need no code change.
//
// games may span several weeks; only those in the given week count. Returns ok=false
// when the week has no games, in which case there is no line to lock.
func LockedLineTime(week int, games []Game) (time.Time, bool) {
	pacific := GetPacificTimeLocation()

	var firstKickoff time.Time
	found := false
	for _, game := range games {
		if game.Week != week {
			continue
		}
		kickoff := game.Date.In(pacific)
		if !found || kickoff.Before(firstKickoff) {
			firstKickoff = kickoff
			found = true
		}
	}
	if !found {
		return time.Time{}, false
	}

	if firstKickoff.Weekday() == time.Wednesday {
		tuesday := firstKickoff.AddDate(0, 0, -1)
		return time.Date(tuesday.Year(), tuesday.Month(), tuesday.Day(), 23, 59, 59, 0, pacific), true
	}

	daysBackToWednesday := int((firstKickoff.Weekday() - time.Wednesday + 7) % 7)
	wednesday := firstKickoff.AddDate(0, 0, -daysBackToWednesday)
	return time.Date(wednesday.Year(), wednesday.Month(), wednesday.Day(), 22, 0, 0, 0, pacific), true
}

// IsLineLocked reports whether a week's Locked Line has taken effect as of now.
// A week with no scheduled games is never locked.
func IsLineLocked(week int, games []Game, now time.Time) bool {
	lock, ok := LockedLineTime(week, games)
	return ok && now.After(lock)
}

// IsOffTheBoard reports whether a game cannot be picked because it has no line
// once its week's Locked Line has taken effect: a game ESPN added to the week
// after that, such as a replay of a postponed game, never gets one. Before the
// Locked Line, a game whose line isn't posted yet can still be picked.
// weekGames holds the games that set the week's Locked Line, the game itself
// included; games from other weeks are ignored.
func IsOffTheBoard(game Game, weekGames []Game, now time.Time) bool {
	return !game.HasOdds() && IsLineLocked(game.Week, weekGames, now)
}
