package analytics

import (
	"strings"
	"testing"

	"nfl-app-go/models"
)

// A 2026 schedule for the default-moment tests: a Wednesday opener in week 1,
// then weeks 2 and 18.
func season2026(t *testing.T) []models.Game {
	t.Helper()
	games := []models.Game{
		scheduled(t, 1, 2026, 1, "2026-09-09 17:20", "DAL", "PHI", -3, 47),
		scheduled(t, 2, 2026, 1, "2026-09-13 10:00", "BUF", "KC", -2.5, 48),
		scheduled(t, 3, 2026, 2, "2026-09-17 17:15", "NYJ", "NE", -1, 41),
		scheduled(t, 4, 2026, 18, "2027-01-10 13:25", "SF", "SEA", 1, 44),
	}
	models.RegisterSchedule(2026, games)
	return games
}

func TestDefaultMomentIsTheCurrentWeek(t *testing.T) {
	games := season2026(t)
	tests := []struct {
		name, now string
		want      Moment
	}{
		{"before the Wednesday opener: going into week 1", "2026-08-30 12:00", Moment{Season: 2026, Week: 1}},
		{"between week 1 and week 2", "2026-09-15 09:00", Moment{Season: 2026, Week: 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := DefaultMoment(2026, games, pacific(t, tt.now)); got != tt.want {
				t.Errorf("DefaultMoment = %+v; want %+v", got, tt.want)
			}
		})
	}
}

// Once every game of the season is settled, the page opens at Season Final.
func TestDefaultMomentIsSeasonFinalOnceTheSeasonIsSettled(t *testing.T) {
	games := season2026(t)
	for i := range games {
		games[i].State = models.GameStateCompleted
	}
	games[1].State = models.GameStatePostponed // never replayed: its picks are Void
	got := DefaultMoment(2026, games, pacific(t, "2027-02-01 12:00"))
	if want := (Moment{Season: 2026, Final: true}); got != want {
		t.Errorf("DefaultMoment = %+v; want %+v", got, want)
	}
}

// Season Final waits for a finished season even when the calendar fallback
// (no indexed schedule) runs past week 18: the page stays going into week 18.
func TestDefaultMomentWaitsForAFinishedSeason(t *testing.T) {
	games := []models.Game{scheduled(t, 1, 2031, 18, "2032-01-04 10:00", "SF", "SEA", 1, 44)} // never indexed
	got := DefaultMoment(2031, games, pacific(t, "2032-02-20 12:00"))
	if want := (Moment{Season: 2031, Week: LastWeek}); got != want {
		t.Errorf("DefaultMoment = %+v; want %+v", got, want)
	}
}

// Between seasons, once CURRENT_SEASON moves on but before the new schedule
// exists, the page opens at the finished season's Season Final.
func TestDefaultMomentFallsBackToLastSeasonFinalWithNoSchedule(t *testing.T) {
	got := DefaultMoment(2027, nil, pacific(t, "2027-05-01 12:00"))
	if want := (Moment{Season: 2026, Final: true}); got != want {
		t.Errorf("DefaultMoment = %+v; want %+v", got, want)
	}
}

// def is also the latest moment members may reach: a week past it, or Season
// Final of a season still being played, gives def.
func TestParseMoment(t *testing.T) {
	def := Moment{Season: 2026, Week: 5}
	tests := []struct {
		season, week string
		want         Moment
	}{
		{"", "", def},
		{"2026", "", def},
		{"2026", "3", Moment{Season: 2026, Week: 3}},
		{"2026", "5", def},
		{"2026", "9", def},
		{"2026", "final", def},
		{"2024", "", Moment{Season: 2024, Final: true}},
		{"2024", "1", Moment{Season: 2024, Week: 1}},
		{"2024", "19", Moment{Season: 2024, Final: true}},
		{"2024", "abc", Moment{Season: 2024, Final: true}},
		{"2026", "0", def},
		{"2031", "3", def},
		{"2019", "3", def},
	}
	for _, tt := range tests {
		if got := ParseMoment(tt.season, tt.week, 2026, def); got != tt.want {
			t.Errorf("ParseMoment(%q, %q) = %+v; want %+v", tt.season, tt.week, got, tt.want)
		}
	}
}

// With no schedule for the configured season, the latest moment is last
// season's Season Final, so no moment of the configured season is reachable.
func TestParseMomentWithNoScheduleStopsAtLastSeasonFinal(t *testing.T) {
	def := Moment{Season: 2026, Final: true}
	if got := ParseMoment("2027", "1", 2027, def); got != def {
		t.Errorf("ParseMoment(2027, 1) = %+v; want %+v", got, def)
	}
}

// ‹ and › step one week; Season Final follows week 18 and leads into the next
// season's week 1. › stops at the latest moment: the current week, or Season
// Final once the season is finished. The first season with data has no ‹.
func TestMomentSteps(t *testing.T) {
	current := Moment{Season: 2026, Week: 5}
	finished := Moment{Season: 2026, Final: true}
	tests := []struct {
		at, latest, prev, next Moment
		hasPrev                bool
		hasNext                bool
	}{
		{Moment{Season: 2025, Week: 5}, current, Moment{Season: 2025, Week: 4}, Moment{Season: 2025, Week: 6}, true, true},
		{Moment{Season: 2025, Week: 18}, current, Moment{Season: 2025, Week: 17}, Moment{Season: 2025, Final: true}, true, true},
		{Moment{Season: 2025, Final: true}, current, Moment{Season: 2025, Week: 18}, Moment{Season: 2026, Week: 1}, true, true},
		{Moment{Season: 2025, Week: 1}, current, Moment{Season: 2024, Final: true}, Moment{Season: 2025, Week: 2}, true, true},
		{Moment{Season: 2023, Week: 1}, current, Moment{}, Moment{Season: 2023, Week: 2}, false, true},
		{Moment{Season: 2026, Week: 4}, current, Moment{Season: 2026, Week: 3}, Moment{Season: 2026, Week: 5}, true, true},
		{Moment{Season: 2026, Week: 5}, current, Moment{Season: 2026, Week: 4}, Moment{}, true, false},
		{Moment{Season: 2026, Week: 18}, Moment{Season: 2026, Week: 18}, Moment{Season: 2026, Week: 17}, Moment{}, true, false},
		{Moment{Season: 2026, Week: 18}, finished, Moment{Season: 2026, Week: 17}, Moment{Season: 2026, Final: true}, true, true},
		{Moment{Season: 2026, Final: true}, finished, Moment{Season: 2026, Week: 18}, Moment{}, true, false},
		{Moment{Season: 2025, Final: true}, Moment{Season: 2025, Final: true}, Moment{Season: 2025, Week: 18}, Moment{}, true, false},
	}
	for _, tt := range tests {
		prev, okP := tt.at.Prev(2026)
		next, okN := tt.at.Next(tt.latest)
		if okP != tt.hasPrev || (okP && prev != tt.prev) {
			t.Errorf("%+v Prev = %+v, %v; want %+v, %v", tt.at, prev, okP, tt.prev, tt.hasPrev)
		}
		if okN != tt.hasNext || (okN && next != tt.next) {
			t.Errorf("%+v Next (latest %+v) = %+v, %v; want %+v, %v", tt.at, tt.latest, next, okN, tt.next, tt.hasNext)
		}
	}
}

// The week dropdown lists a season's moments up to the latest: every week and
// Season Final of a finished season, weeks 1 to the current week of the
// season being played, and nothing of a season past the latest.
func TestSeasonMomentsStopAtTheLatest(t *testing.T) {
	current := Moment{Season: 2026, Week: 5}
	tests := []struct {
		season int
		latest Moment
		want   []string
	}{
		{2025, current, append(weekLabels(18), "Season Final")},
		{2026, current, weekLabels(5)},
		{2026, Moment{Season: 2026, Week: 18}, weekLabels(18)},
		{2026, Moment{Season: 2026, Final: true}, append(weekLabels(18), "Season Final")},
		{2027, Moment{Season: 2026, Final: true}, nil},
	}
	for _, tt := range tests {
		var got []string
		for _, m := range SeasonMoments(tt.season, tt.latest) {
			if m.Season != tt.season {
				t.Errorf("SeasonMoments(%d) holds %+v", tt.season, m)
			}
			got = append(got, m.Label())
		}
		if strings.Join(got, ",") != strings.Join(tt.want, ",") {
			t.Errorf("SeasonMoments(%d, %+v) = %v; want %v", tt.season, tt.latest, got, tt.want)
		}
	}
}

func weekLabels(n int) []string {
	var out []string
	for w := 1; w <= n; w++ {
		out = append(out, Moment{Week: w}.Label())
	}
	return out
}

// Going into week 1, records are last season's final records; from week 2 the
// current season's earlier weeks; at Season Final every week of the season.
func TestRecordsCountOnlyWeeksBeforeTheMoment(t *testing.T) {
	tests := []struct {
		at         Moment
		season     int
		lastSeason bool
		counts     map[int]bool // week of the record season -> counted
	}{
		{Moment{Season: 2026, Week: 1}, 2025, true, map[int]bool{1: true, 18: true}},
		{Moment{Season: 2026, Week: 2}, 2026, false, map[int]bool{1: true, 2: false}},
		{Moment{Season: 2026, Week: 9}, 2026, false, map[int]bool{8: true, 9: false, 10: false}},
		{Moment{Season: 2026, Final: true}, 2026, false, map[int]bool{1: true, 18: true}},
	}
	for _, tt := range tests {
		if got := tt.at.RecordSeason(); got != tt.season {
			t.Errorf("%+v RecordSeason = %d; want %d", tt.at, got, tt.season)
		}
		if got := tt.at.LastSeasonRecords(); got != tt.lastSeason {
			t.Errorf("%+v LastSeasonRecords = %v; want %v", tt.at, got, tt.lastSeason)
		}
		for week, want := range tt.counts {
			if got := tt.at.CountsWeek(week); got != want {
				t.Errorf("%+v CountsWeek(%d) = %v; want %v", tt.at, week, got, want)
			}
		}
	}
}
