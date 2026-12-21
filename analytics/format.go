package analytics

import (
	"strconv"
	"time"

	"nfl-app-go/models"
)

// GameDayKey is a game's Game Day: its Pacific-time date, "2006-01-02".
func GameDayKey(g models.Game) string { return g.GetGameDateInPacific() }

// GameDayLabel names a game's Game Day, e.g. "Sunday 9/13".
func GameDayLabel(g models.Game) string {
	return g.Date.In(models.GetPacificTimeLocation()).Format("Monday 1/2")
}

// DaysBetween counts Pacific calendar days from a to b.
func DaysBetween(a, b time.Time) int {
	pt := models.GetPacificTimeLocation()
	day := func(t time.Time) time.Time {
		t = t.In(pt)
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	}
	return int(day(b).Sub(day(a)).Hours() / 24)
}

// Line formats a team's line: "-3.5", "+3.5" or "PK".
func Line(v float64) string {
	if v == 0 {
		return "PK"
	}
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if v > 0 {
		s = "+" + s
	}
	return s
}

// Signed formats a number to one decimal with its sign: "+1.3", "-2.5", "0.0".
func Signed(v float64) string {
	s := strconv.FormatFloat(v, 'f', 1, 64)
	if s == "-0.0" || s == "0.0" {
		return "0.0"
	}
	if v > 0 {
		s = "+" + s
	}
	return s
}

// Pct formats a record's % ("62%"), or "–" with nothing decided.
func Pct(r Record) string {
	if !r.Has() {
		return "–"
	}
	return strconv.Itoa(r.PctInt()) + "%"
}
