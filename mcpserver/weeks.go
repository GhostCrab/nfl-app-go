package mcpserver

import (
	"fmt"
	"sort"
	"time"

	"nfl-app-go/models"
)

// WeekInput selects a week of the current season; zero or omitted means the
// current week.
type WeekInput struct {
	Week int `json:"week,omitempty" jsonschema:"the NFL week of the current season; omit for the current week"`
}

// resolveWeek returns the requested week, or the current week from the
// schedule index when none is requested. Either way the week must have games
// in the current season, so every week-scoped answer has a schedule behind it.
func resolveWeek(opts Options, games []models.Game, requested int) (int, error) {
	week := requested
	if week == 0 {
		current, ok := models.CurrentWeek(opts.Season, opts.Now())
		if !ok {
			return 0, fmt.Errorf("the %d schedule is not loaded yet, so there is no current week", opts.Season)
		}
		week = current
	}

	first, last := 0, 0
	for _, g := range games {
		if g.Week == week {
			return week, nil
		}
		if first == 0 || g.Week < first {
			first = g.Week
		}
		if g.Week > last {
			last = g.Week
		}
	}
	if len(games) == 0 {
		return 0, fmt.Errorf("week %d is not in the %d season: its schedule has no games yet", week, opts.Season)
	}
	return 0, fmt.Errorf("week %d is not in the %d season, which has games in weeks %d-%d", week, opts.Season, first, last)
}

// gamesInWeek returns a week's games in kickoff order.
func gamesInWeek(games []models.Game, week int) []models.Game {
	var out []models.Game
	for _, g := range games {
		if g.Week == week {
			out = append(out, g)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date.Before(out[j].Date) })
	return out
}

// pacificRFC3339 formats an instant as RFC 3339 with the Pacific offset, the
// form every structured time takes.
func pacificRFC3339(t time.Time) string {
	return t.In(models.GetPacificTimeLocation()).Format(time.RFC3339)
}

// pacificDay formats an instant's Pacific date for people, for example "Thu Dec 17".
func pacificDay(t time.Time) string {
	return t.In(models.GetPacificTimeLocation()).Format("Mon Jan 2")
}

// pacificClock formats an instant's Pacific time for people, for example "5:15 PM PT".
func pacificClock(t time.Time) string {
	return t.In(models.GetPacificTimeLocation()).Format("3:04 PM") + " PT"
}
