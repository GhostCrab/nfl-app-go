package analytics

import (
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

// Between seasons, once CURRENT_SEASON moves on but before the new schedule
// exists, the page opens at the finished season's Season Final.
func TestDefaultMomentFallsBackToLastSeasonFinalWithNoSchedule(t *testing.T) {
	got := DefaultMoment(2027, nil, pacific(t, "2027-05-01 12:00"))
	if want := (Moment{Season: 2026, Final: true}); got != want {
		t.Errorf("DefaultMoment = %+v; want %+v", got, want)
	}
}

func TestParseMoment(t *testing.T) {
	def := Moment{Season: 2026, Week: 5}
	tests := []struct {
		season, week string
		want         Moment
	}{
		{"", "", def},
		{"2026", "", def},
		{"2026", "9", Moment{Season: 2026, Week: 9}},
		{"2026", "final", Moment{Season: 2026, Final: true}},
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

// ‹ and › step one week; Season Final follows week 18 and leads into the next
// season's week 1. The ends of the seasons with data have no step.
func TestMomentSteps(t *testing.T) {
	tests := []struct {
		at, prev, next Moment
		hasPrev        bool
		hasNext        bool
	}{
		{Moment{Season: 2025, Week: 5}, Moment{Season: 2025, Week: 4}, Moment{Season: 2025, Week: 6}, true, true},
		{Moment{Season: 2025, Week: 18}, Moment{Season: 2025, Week: 17}, Moment{Season: 2025, Final: true}, true, true},
		{Moment{Season: 2025, Final: true}, Moment{Season: 2025, Week: 18}, Moment{Season: 2026, Week: 1}, true, true},
		{Moment{Season: 2025, Week: 1}, Moment{Season: 2024, Final: true}, Moment{Season: 2025, Week: 2}, true, true},
		{Moment{Season: 2023, Week: 1}, Moment{}, Moment{Season: 2023, Week: 2}, false, true},
		{Moment{Season: 2026, Final: true}, Moment{Season: 2026, Week: 18}, Moment{}, true, false},
	}
	for _, tt := range tests {
		prev, okP := tt.at.Prev(2026)
		next, okN := tt.at.Next(2026)
		if okP != tt.hasPrev || (okP && prev != tt.prev) {
			t.Errorf("%+v Prev = %+v, %v; want %+v, %v", tt.at, prev, okP, tt.prev, tt.hasPrev)
		}
		if okN != tt.hasNext || (okN && next != tt.next) {
			t.Errorf("%+v Next = %+v, %v; want %+v, %v", tt.at, next, okN, tt.next, tt.hasNext)
		}
	}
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
