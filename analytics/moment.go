package analytics

import (
	"strconv"
	"time"

	"nfl-app-go/models"
)

// LastWeek is the regular season's last week, the only weeks the app fetches.
const LastWeek = 18

// Moment is the Going into Week moment the whole page describes: going into a
// week of a season, or that season's Season Final.
type Moment struct {
	Season int
	Week   int  // 1..LastWeek; unused at Season Final
	Final  bool // Season Final: every week counts and no games are listed
}

// DefaultMoment is where the page opens: going into the current week, or the
// season's Season Final once every game is settled. With no schedule for the
// configured season yet, it opens at the season before's Season Final.
// games is the configured season's schedule.
func DefaultMoment(currentSeason int, games []models.Game, now time.Time) Moment {
	if len(games) == 0 {
		return Moment{Season: currentSeason - 1, Final: true}
	}
	settled := true
	for i := range games {
		if !games[i].IsSettled() {
			settled = false
			break
		}
	}
	if settled {
		return Moment{Season: currentSeason, Final: true}
	}
	week := models.CurrentWeekOrFallback(currentSeason, now)
	if week < 1 || week > LastWeek {
		return Moment{Season: currentSeason, Final: true}
	}
	return Moment{Season: currentSeason, Week: week}
}

// ParseMoment reads the season and week query values ("1".."18" or "final").
// A missing or unknown season gives def. A season with no week gives def when
// it is def's season, and that season's Season Final otherwise; so does a week
// that isn't one.
func ParseMoment(seasonParam, weekParam string, currentSeason int, def Moment) Moment {
	season, err := strconv.Atoi(seasonParam)
	if err != nil || !models.IsSeasonWithData(season, currentSeason) {
		return def
	}
	if weekParam == "final" {
		return Moment{Season: season, Final: true}
	}
	if week, err := strconv.Atoi(weekParam); err == nil && week >= 1 && week <= LastWeek {
		return Moment{Season: season, Week: week}
	}
	if season == def.Season {
		return def
	}
	return Moment{Season: season, Final: true}
}

// Prev is the moment before this one: the week before, week 18 before Season
// Final, and the season before's Season Final before week 1. ok is false at
// the first season with data.
func (m Moment) Prev(currentSeason int) (Moment, bool) {
	switch {
	case m.Final:
		return Moment{Season: m.Season, Week: LastWeek}, true
	case m.Week > 1:
		return Moment{Season: m.Season, Week: m.Week - 1}, true
	case models.IsSeasonWithData(m.Season-1, currentSeason):
		return Moment{Season: m.Season - 1, Final: true}, true
	}
	return Moment{}, false
}

// Next is the moment after this one, the reverse of Prev. ok is false at the
// configured season's Season Final.
func (m Moment) Next(currentSeason int) (Moment, bool) {
	switch {
	case !m.Final && m.Week < LastWeek:
		return Moment{Season: m.Season, Week: m.Week + 1}, true
	case !m.Final:
		return Moment{Season: m.Season, Final: true}, true
	case models.IsSeasonWithData(m.Season+1, currentSeason):
		return Moment{Season: m.Season + 1, Week: 1}, true
	}
	return Moment{}, false
}

// LastSeasonRecords reports whether records come from last season's final
// records: going into week 1, before the season has any.
func (m Moment) LastSeasonRecords() bool { return !m.Final && m.Week == 1 }

// RecordSeason is the season whose games and picks the records count.
func (m Moment) RecordSeason() int {
	if m.LastSeasonRecords() {
		return m.Season - 1
	}
	return m.Season
}

// CountsWeek reports whether records count a week of RecordSeason: every week
// at Season Final or from last season, otherwise only weeks before this one.
func (m Moment) CountsWeek(week int) bool {
	return m.Final || m.LastSeasonRecords() || week < m.Week
}

// WeekParam is the moment's week query value: "1".."18" or "final".
func (m Moment) WeekParam() string {
	if m.Final {
		return "final"
	}
	return strconv.Itoa(m.Week)
}

// Query is the moment's query string, e.g. "season=2026&week=5".
func (m Moment) Query() string {
	return "season=" + strconv.Itoa(m.Season) + "&week=" + m.WeekParam()
}

// Label reads "Going into Week 5" or "Season Final".
func (m Moment) Label() string {
	if m.Final {
		return "Season Final"
	}
	return "Going into Week " + strconv.Itoa(m.Week)
}
