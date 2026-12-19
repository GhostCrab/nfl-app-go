package analytics

import (
	"strconv"
	"strings"
	"testing"

	"nfl-app-go/models"
)

// trendNamed finds a shown trend by label and sub-label.
func trendNamed(sec TrendsSection, label, sub string) (Trend, bool) {
	for _, tr := range sec.Trends {
		if tr.Label == label && tr.Sub == sub {
			return tr, true
		}
	}
	return Trend{}, false
}

// weeklyGames builds n completed NYJ at MIA games, one a week on Sundays
// from week 1, with MIA favored by 3 and the total at 60 (every game goes
// under). MIA covers (wins by 10) when cover(i) is true, else wins by 1.
func weeklyGames(t *testing.T, firstID, season, n int, cover func(i int) bool) []models.Game {
	t.Helper()
	first := pacific(t, strconv.Itoa(season)+"-09-13 10:00")
	var out []models.Game
	for i := 0; i < n; i++ {
		home := 21
		if cover(i) {
			home = 30
		}
		kick := first.AddDate(0, 0, 7*i).Format("2006-01-02 15:04")
		out = append(out, final(t, firstID+i, season, i+1, kick, "NYJ", 20, "MIA", home, -3, 60))
	}
	return out
}

// A trend shows its % and record and how far it sits from even.
func TestTrendShowsPctRecordAndDistanceFromEven(t *testing.T) {
	// 7 of 10 home favorites cover.
	games := weeklyGames(t, 1, 2026, 10, func(i int) bool { return i < 7 })
	sec := BuildTrends(scopeAt(t, Moment{Season: 2026, Final: true}, "2027-02-01 12:00", games...))
	tr, ok := trendNamed(sec, "Favorites cover", "all games")
	if !ok {
		t.Fatalf("no favorites trend in %+v", sec.Trends)
	}
	if tr.Pct != "70%" || tr.Record != "7-3" || tr.FromEven != "+20 from even" {
		t.Errorf("favorites trend %+v; want 70%%, 7-3, +20 from even", tr)
	}
	under, _ := trendNamed(sec, "Overs hit", "all games")
	if under.Pct != "0%" || under.Record != "0-10" || under.FromEven != "−50 from even" {
		t.Errorf("overs trend %+v; want 0%%, 0-10, −50 from even", under)
	}
}

// A trend shows only with 8 or more decided games: pushes don't count toward
// the 8.
func TestTrendNeedsEightDecidedGames(t *testing.T) {
	games := weeklyGames(t, 1, 2026, 7, func(i int) bool { return true })
	// A push: MIA wins by exactly 3.
	games = append(games, final(t, 50, 2026, 8, "2026-11-01 10:00", "NYJ", 20, "MIA", 23, -3, 60))
	sec := BuildTrends(scopeAt(t, Moment{Season: 2026, Final: true}, "2027-02-01 12:00", games...))
	if _, ok := trendNamed(sec, "Favorites cover", "all games"); ok {
		t.Errorf("favorites shown at 7-0-1; want hidden until 8 decided")
	}
	games = append(games, final(t, 51, 2026, 9, "2026-11-08 10:00", "NYJ", 20, "MIA", 21, -3, 60))
	sec = BuildTrends(scopeAt(t, Moment{Season: 2026, Final: true}, "2027-02-01 12:00", games...))
	if tr, ok := trendNamed(sec, "Favorites cover", "all games"); !ok || tr.Record != "7-1-1" {
		t.Errorf("favorites at 7-1-1: %+v shown=%v; want shown", tr, ok)
	}
}

// Trends sort by distance from 50%, either side, furthest first.
func TestTrendsSortByDistanceFromEven(t *testing.T) {
	// Favorites 6-4 (+10), overs 0-10 (−50), home teams 6-4 too.
	games := weeklyGames(t, 1, 2026, 10, func(i int) bool { return i < 6 })
	sec := BuildTrends(scopeAt(t, Moment{Season: 2026, Final: true}, "2027-02-01 12:00", games...))
	if len(sec.Trends) < 2 || sec.Trends[0].Label != "Overs hit" {
		t.Fatalf("first trend %+v; want overs (−50) first", sec.Trends)
	}
	last := 100
	for _, tr := range sec.Trends {
		n, _ := strconv.Atoi(strings.TrimLeft(strings.TrimSuffix(tr.FromEven, " from even"), "+−"))
		if n > last {
			t.Errorf("trends out of order: %v", sec.Trends)
		}
		last = n
	}
}

// Trends count only weeks before the moment; going into week 1 they use last
// season's final records; at Season Final every week.
func TestTrendsFollowGoingIntoWeek(t *testing.T) {
	// 2025: 8 favorites, all cover. 2026: weeks 1-8 cover, weeks 9-10 don't.
	games := weeklyGames(t, 100, 2025, 8, func(i int) bool { return true })
	games = append(games, weeklyGames(t, 1, 2026, 10, func(i int) bool { return i < 8 })...)
	tests := []struct {
		m    Moment
		want string // favorites record, "" for hidden
	}{
		{Moment{Season: 2026, Week: 1}, "8-0"},
		{Moment{Season: 2026, Week: 8}, ""}, // 7 decided
		{Moment{Season: 2026, Week: 9}, "8-0"},
		{Moment{Season: 2026, Week: 10}, "8-1"},
		{Moment{Season: 2026, Final: true}, "8-2"},
	}
	for _, tt := range tests {
		sec := BuildTrends(scopeAt(t, tt.m, "2027-02-01 12:00", games...))
		tr, ok := trendNamed(sec, "Favorites cover", "all games")
		got := ""
		if ok {
			got = tr.Record
		}
		if got != tt.want {
			t.Errorf("%s: favorites %q; want %q", tt.m.Label(), got, tt.want)
		}
	}
}

// Every trend the spec lists counts the right side of the right games.
func TestTrendRecordsCountEachSituation(t *testing.T) {
	games := []models.Game{
		// Thu night: MIA, a 3-point home underdog, wins 24-20; division game; 44 over 41.5.
		final(t, 1, 2026, 1, "2026-09-10 17:20", "BUF", 20, "MIA", 24, 3, 41.5),
		// Sun day: KC -7.5 beats DEN 34-20 (covers, a 14-point win); division; 54 over 44.
		final(t, 2, 2026, 1, "2026-09-13 10:00", "DEN", 20, "KC", 34, -7.5, 44),
		// Fri night, 5 days later: KC -7 on the road wins 20-17 (no cover); division; 37 under 42.
		final(t, 3, 2026, 2, "2026-09-18 17:15", "KC", 20, "LV", 17, 7, 42),
		// DEN off a bye, after a loss: a 4-point home underdog losing 20-21 covers; 41 under 48.
		final(t, 4, 2026, 3, "2026-09-27 13:05", "SF", 21, "DEN", 20, 4, 48),
	}
	s := scopeAt(t, Moment{Season: 2026, Final: true}, "2027-02-01 12:00", games...)
	got := map[string]string{}
	for _, row := range trendRecords(s) {
		got[row.label+" / "+row.sub] = row.r.String()
	}
	want := map[string]string{
		"Favorites cover / all games":                           "1-3",
		"Home teams cover / all games":                          "4-0",
		"Favorites cover / spread 3 or less":                    "0-1",
		"Favorites cover / spread 3.5 to 6.5":                   "0-1",
		"Favorites cover / spread 7 or more":                    "1-1",
		"Favorites cover / night games, 5 PM PT or later":       "0-2",
		"Home underdogs cover / ":                               "3-0",
		"Road favorites cover / ":                               "0-3",
		"Road favorites of 7+ cover / ":                         "0-1",
		"Division underdogs cover / both teams in one division": "2-1",
		"Teams off a bye cover / ":                              "1-0",
		"Teams on a short week cover / 5 days rest or fewer":    "0-1",
		"Teams after a loss cover / ":                           "1-0",
		"Teams after a 14+ point win cover / ":                  "0-1",
		"Overs hit / all games":                                 "2-2",
		"Overs hit / total under 42":                            "1-0",
		"Overs hit / total 42 to 47.5":                          "1-1",
		"Overs hit / total 48 or more":                          "0-1",
		"Overs hit / night games, 5 PM PT or later":             "1-1",
		"Overs hit / day games":                                 "1-1",
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: %q; want %q", k, got[k], w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("trends %v; want exactly %d", got, len(want))
	}
}

// A team's previous game counts even when it had no line: only the trend's
// own game needs grading.
func TestTrendPreviousGameNeedsNoLine(t *testing.T) {
	noLine := final(t, 1, 2026, 1, "2026-09-13 10:00", "LV", 30, "DEN", 10, 0, 0)
	noLine.Odds = nil
	games := []models.Game{noLine, final(t, 2, 2026, 2, "2026-09-20 10:00", "DEN", 20, "SF", 21, -3, 44)}
	got := map[string]string{}
	for _, row := range trendRecords(scopeAt(t, Moment{Season: 2026, Final: true}, "2027-02-01 12:00", games...)) {
		got[row.label] = row.r.String()
	}
	if got["Teams after a loss cover"] != "1-0" || got["Teams after a 14+ point win cover"] != "0-0" {
		t.Errorf("after a loss %q, after a 14+ win %q; want 1-0 (DEN) and 0-0 (LV has no later game)", got["Teams after a loss cover"], got["Teams after a 14+ point win cover"])
	}
}

// Margins: how the scope's games finished, each as a % with its count.
func TestMarginsShowHowGamesFinished(t *testing.T) {
	games := []models.Game{
		final(t, 1, 2026, 1, "2026-09-13 10:00", "A1", 20, "H1", 23, -6, 44),  // by 3, one score, landed 3 off
		final(t, 2, 2026, 1, "2026-09-13 10:00", "A2", 27, "H2", 20, -1, 44),  // by 7, one score, 8 off
		final(t, 3, 2026, 1, "2026-09-13 10:00", "A3", 10, "H3", 27, -16, 44), // by 17, blowout, 1 off
		final(t, 4, 2026, 1, "2026-09-13 10:00", "A4", 21, "H4", 29, -8, 44),  // by 8, one score, push on the line
		final(t, 5, 2026, 2, "2026-09-20 10:00", "A5", 0, "H5", 17, -3, 44),   // by 17, blowout, after week 1
	}
	sec := BuildTrends(scopeAt(t, Moment{Season: 2026, Week: 2}, "2026-09-15 12:00", games...))
	got := map[string]string{}
	for _, m := range sec.Margins {
		got[m.Label] = m.Pct + " " + m.Count
	}
	want := map[string]string{
		"Decided by exactly 3":          "25% 1 of 4 games",
		"Decided by exactly 7":          "25% 1 of 4 games",
		"One-score games":               "75% 3 of 4 games",
		"Blowouts":                      "25% 1 of 4 games",
		"Landed within 3 of the spread": "75% 3 of 4 games",
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: %q; want %q", k, got[k], w)
		}
	}
	if len(sec.Margins) != len(want) {
		t.Errorf("margins %v; want %d", got, len(want))
	}
	if sec.Games != 4 {
		t.Errorf("games %d; want 4", sec.Games)
	}
	none := BuildTrends(scopeAt(t, Moment{Season: 2026, Week: 1}, "2026-09-01 12:00", games...))
	if len(none.Margins) != 0 {
		t.Errorf("going into week 1 with no 2025 games: margins %v; want none", none.Margins)
	}
}
