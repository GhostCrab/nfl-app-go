package services

import (
	"time"

	"nfl-app-go/models"
)

// The Reveal Time rules (GLOSSARY.md), as functions of a game and a moment.

// revealTime is when a game's picks show to the rest of the club, by the
// Pacific-time day of its posted start. A game that reaches Kickoff earlier
// reveals its picks then: see isRevealed.
func revealTime(game models.Game) time.Time {
	start := game.Date.In(models.GetPacificTimeLocation())
	at := func(daysLater, hour int) time.Time {
		return time.Date(start.Year(), start.Month(), start.Day()+daysLater, hour, 0, 0, 0, start.Location())
	}
	switch start.Weekday() {
	case time.Thursday:
		if isThanksgiving(start) {
			return at(0, 10)
		}
		return at(0, 17)
	case time.Friday:
		return at(1, 10)
	case time.Saturday, time.Sunday:
		return at(0, 10)
	default: // Monday, Tuesday, Wednesday
		return start
	}
}

// isRevealed reports whether a game's picks show to the rest of the club at
// now: its Reveal Time has come, or it has reached Kickoff. A game postponed or
// cancelled keeps its Reveal Time, and one with no posted start waits for
// Kickoff.
func isRevealed(game models.Game, now time.Time) bool {
	if game.IsInProgress() || game.IsCompleted() {
		return true
	}
	return !game.Date.IsZero() && !now.Before(revealTime(game))
}

// revealsBetween reports whether a game's Reveal Time falls after from and no
// later than to.
func revealsBetween(game models.Game, from, to time.Time) bool {
	at := revealTime(game)
	return at.After(from) && !at.After(to)
}

func isThanksgiving(day time.Time) bool {
	holiday := models.GetThanksgivingDate(day.Year())
	return day.Month() == holiday.Month() && day.Day() == holiday.Day()
}
