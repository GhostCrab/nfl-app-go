package analytics

import (
	"strconv"
	"strings"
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

// Logo is a team's logo URL.
func Logo(team string) string {
	if team == "" {
		return ""
	}
	return "https://a.espncdn.com/combiner/i?img=/i/teamlogos/nfl/500/scoreboard/" + strings.ToLower(team) + ".png"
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

// Pct formats a record's % ("62%"), or "–" with nothing decided.
func Pct(r Record) string {
	if !r.Has() {
		return "–"
	}
	return strconv.Itoa(r.PctInt()) + "%"
}
