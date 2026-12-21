package analytics

import (
	"strings"
	"testing"

	"nfl-app-go/models"
)

func onlyGame(t *testing.T, sec GamesSection) GameRow {
	t.Helper()
	if len(sec.Days) != 1 || len(sec.Days[0].Games) != 1 {
		t.Fatalf("days %+v; want one day with one game", sec.Days)
	}
	return sec.Days[0].Games[0]
}

func compareRow(t *testing.T, g GameRow, label string) CompareRow {
	t.Helper()
	for _, r := range g.Rows {
		if r.Label == label {
			return r
		}
	}
	t.Fatalf("no %q row in %+v", label, g.Rows)
	return CompareRow{}
}

func scopeAt(t *testing.T, m Moment, now string, games ...models.Game) Scope {
	t.Helper()
	bySeason := map[int][]models.Game{}
	for _, g := range games {
		bySeason[g.Season] = append(bySeason[g.Season], g)
	}
	return NewScope(Inputs{Moment: m, Games: bySeason, Now: pacific(t, now)})
}

// Games group by Pacific Game Day: a 5:20 PM PT Sunday game is Monday in UTC
// but belongs to Sunday.
func TestGamesGroupByPacificGameDay(t *testing.T) {
	s := scopeAt(t, Moment{Season: 2026, Week: 1}, "2026-09-01 12:00",
		scheduled(t, 1, 2026, 1, "2026-09-10 17:20", "DAL", "PHI", -3, 47),
		scheduled(t, 2, 2026, 1, "2026-09-13 10:00", "BUF", "KC", -2.5, 48),
		scheduled(t, 3, 2026, 1, "2026-09-13 17:20", "SF", "SEA", 1, 44),
		scheduled(t, 4, 2026, 1, "2026-09-14 17:15", "NYJ", "NE", -1, 41),
	)
	sec := BuildGames(s)
	var got []string
	for _, d := range sec.Days {
		got = append(got, d.Label+":"+strings.Repeat("g", len(d.Games)))
	}
	want := "Thursday 9/10:g Sunday 9/13:gg Monday 9/14:g"
	if strings.Join(got, " ") != want {
		t.Errorf("days %v; want %s", got, want)
	}
	sun := sec.Days[1].Games[1]
	if sun.Kickoff != "5:20 PM" || sun.Away.Team != "SF" || sun.Away.Line != "-1" || sun.Home.Line != "+1" || sun.Total != "44" {
		t.Errorf("Sunday night row %+v; want 5:20 PM, SF -1 at SEA +1, total 44", sun)
	}
	if sun.Away.Logo == "" || sun.Home.Logo == "" {
		t.Errorf("row has no logos: %+v", sun)
	}
}

// A game with no line says "No line yet" before the week's Locked Line and
// "Off the board" after it; "Lines lock" shows only until the line locks.
func TestGameWithNoLine(t *testing.T) {
	noLine := scheduled(t, 1, 2026, 3, "2026-09-27 10:00", "DET", "MIN", 0, 0)
	noLine.Odds = nil
	tests := []struct {
		now, want, locks string
	}{
		{"2026-09-22 12:00", "No line yet", "Lines lock Wed 9/23 10:00 PM PT"},
		{"2026-09-24 12:00", "Off the board", ""},
	}
	for _, tt := range tests {
		sec := BuildGames(scopeAt(t, Moment{Season: 2026, Week: 3}, tt.now, noLine))
		g := onlyGame(t, sec)
		if g.NoLine != tt.want || g.Away.Line != "" || g.Total != "" {
			t.Errorf("at %s: no-line text %q, lines %q/%q; want %q and no lines", tt.now, g.NoLine, g.Away.Line, g.Total, tt.want)
		}
		if sec.LinesLock != tt.locks {
			t.Errorf("at %s: lines lock %q; want %q", tt.now, sec.LinesLock, tt.locks)
		}
	}
}

func TestFinishedGameShowsScoreAndResult(t *testing.T) {
	g := onlyGame(t, BuildGames(scopeAt(t, Moment{Season: 2026, Week: 1}, "2026-09-20 12:00",
		final(t, 1, 2026, 1, "2026-09-13 10:00", "GB", 20, "DET", 27, -3, 44))))
	if g.Final != "GB 20, DET 27 · DET covered · over" {
		t.Errorf("final %q", g.Final)
	}
	postponed := scheduled(t, 2, 2026, 1, "2026-09-13 10:00", "NYJ", "NE", -1, 41)
	postponed.State = models.GameStatePostponed
	g = onlyGame(t, BuildGames(scopeAt(t, Moment{Season: 2026, Week: 1}, "2026-09-20 12:00", postponed)))
	if g.Final != "Postponed or cancelled" {
		t.Errorf("postponed final %q", g.Final)
	}
}

func TestDivisionTag(t *testing.T) {
	sec := BuildGames(scopeAt(t, Moment{Season: 2026, Week: 2}, "2026-09-15 12:00",
		scheduled(t, 1, 2026, 2, "2026-09-20 10:00", "WAS", "DAL", -3, 44),
		scheduled(t, 2, 2026, 2, "2026-09-20 13:25", "BUF", "KC", -3, 44),
	))
	games := sec.Days[0].Games
	if !games[0].Division || games[1].Division {
		t.Errorf("division tags %v, %v; want WAS-DAL only", games[0].Division, games[1].Division)
	}
}

// Going into week 4: DET (away) covered weeks 1-3, GB (home) missed all three.
// Week 4's own finished result is not counted.
func comparisonGames(t *testing.T) []models.Game {
	return []models.Game{
		final(t, 11, 2026, 1, "2026-09-13 10:00", "CHI", 10, "DET", 30, -3, 44),
		final(t, 12, 2026, 1, "2026-09-13 13:25", "GB", 10, "MIN", 20, -3, 44),
		final(t, 21, 2026, 2, "2026-09-20 10:00", "DET", 28, "TB", 20, -1, 44),
		final(t, 22, 2026, 2, "2026-09-20 10:00", "GB", 3, "SEA", 20, -3, 44),
		final(t, 31, 2026, 3, "2026-09-24 17:15", "DET", 24, "ATL", 14, 1, 44),
		final(t, 32, 2026, 3, "2026-09-27 10:00", "NO", 30, "GB", 10, 2, 44),
		final(t, 41, 2026, 4, "2026-10-04 10:00", "DET", 0, "GB", 40, 3, 44),
	}
}

func TestComparisonCountsOnlyEarlierWeeksAndHighlightsTheHigherRecord(t *testing.T) {
	s := scopeAt(t, Moment{Season: 2026, Week: 4}, "2026-10-10 12:00", comparisonGames(t)...)
	var game GameRow
	for _, d := range BuildGames(s).Days {
		game = d.Games[0]
	}
	cover := compareRow(t, game, "Cover %")
	if cover.Away.Value != "100%" || cover.Away.Record != "3-0" || cover.Home.Value != "0%" || cover.Home.Record != "0-3" {
		t.Errorf("cover row %+v; want DET 100%% 3-0, GB 0%% 0-3 (week 4 left out)", cover)
	}
	if cover.Gold != "away" {
		t.Errorf("cover gold %q; want away", cover.Gold)
	}
	// DET is the favorite at -3 with two favorite games (both covers), too
	// few for a highlight against GB's 0-3 as an underdog.
	role := compareRow(t, game, "As favorite / underdog")
	if role.Away.Record != "2-0" || role.Home.Record != "0-3" || role.Gold != "" {
		t.Errorf("role row %+v; want 2-0 vs 0-3, no gold (under 3 decided)", role)
	}
}

// Going into week 1 every comparison row already counts last season, so the
// "Last season" row is hidden; from week 2 it shows.
func TestComparisonHidesLastSeasonGoingIntoWeek1(t *testing.T) {
	games := []models.Game{
		final(t, 1, 2025, 3, "2025-09-21 10:00", "DET", 30, "GB", 10, -3, 44),
		final(t, 2, 2026, 1, "2026-09-13 10:00", "DET", 30, "GB", 10, -3, 44),
		scheduled(t, 3, 2026, 2, "2026-09-20 10:00", "DET", "GB", -3, 44),
	}
	has := func(g GameRow) bool {
		for _, r := range g.Rows {
			if r.Label == "Last season" {
				return true
			}
		}
		return false
	}
	if g := onlyGame(t, BuildGames(scopeAt(t, Moment{Season: 2026, Week: 1}, "2026-09-01 12:00", games...))); has(g) {
		t.Errorf("going into week 1 the comparison shows a Last season row: %+v", g.Rows)
	}
	if g := onlyGame(t, BuildGames(scopeAt(t, Moment{Season: 2026, Week: 2}, "2026-09-15 12:00", games...))); !has(g) {
		t.Errorf("going into week 2 the comparison lacks its Last season row: %+v", g.Rows)
	}
}

// Rest: DET played Thursday of week 3, so Sunday of week 4 is 10 days; GB's
// opener has no previous game, and a team that skipped a week is off a bye.
func TestRest(t *testing.T) {
	games := comparisonGames(t)
	games = append(games,
		final(t, 51, 2026, 5, "2026-10-09 17:15", "DET", 20, "CHI", 21, 1, 44), // Friday after Sunday: a short week
		scheduled(t, 61, 2026, 6, "2026-10-18 10:00", "TB", "MIN", -2, 44),     // MIN last played week 1
		scheduled(t, 81, 2026, 8, "2026-11-01 10:00", "DET", "MIN", -2, 44),    // MIN missed week 7 only
	)
	tests := []struct {
		week       int
		away, home string
	}{
		{1, "season opener", "season opener"},
		{4, "10 days", "7 days"},
		{5, "short week, 5 days", "off a bye"},
		{6, "off a bye", "off a bye"},
		{8, "off a bye", "off a bye"},
	}
	for _, tt := range tests {
		s := scopeAt(t, Moment{Season: 2026, Week: tt.week}, "2026-10-10 12:00", games...)
		row := compareRow(t, BuildGames(s).Days[0].Games[0], "Rest")
		if row.Away.Value != tt.away || row.Home.Value != tt.home {
			t.Errorf("week %d rest %q / %q; want %q / %q", tt.week, row.Away.Value, row.Home.Value, tt.away, tt.home)
		}
	}
}

// Past meetings come from the two seasons before and this season before the
// game, newest first.
func TestPastMeetings(t *testing.T) {
	games := []models.Game{
		final(t, 1, 2023, 5, "2023-10-08 10:00", "DET", 30, "GB", 10, 3, 44), // three seasons back: left out
		final(t, 2, 2024, 5, "2024-10-06 10:00", "DET", 24, "GB", 20, 3, 44),
		final(t, 3, 2025, 5, "2025-10-05 10:00", "GB", 21, "DET", 21, -3, 44),
		final(t, 5, 2026, 2, "2026-09-20 10:00", "GB", 17, "DET", 20, -2.5, 44),
		scheduled(t, 6, 2026, 9, "2026-11-08 10:00", "DET", "GB", -1, 44),
		final(t, 7, 2026, 15, "2026-12-13 10:00", "GB", 30, "DET", 3, -1, 44), // after the game: not a past meeting
	}
	s := scopeAt(t, Moment{Season: 2026, Week: 9}, "2026-11-01 12:00", games...)
	got := BuildGames(s).Days[0].Games[0].Meetings
	want := []string{
		"2026 wk 2: GB 17 @ DET 20, DET covered",
		"2025 wk 5: GB 21 @ DET 21, GB covered",
		"2024 wk 5: DET 24 @ GB 20, DET covered",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("meetings\n%v\nwant\n%v", got, want)
	}
}

// Washington reads WSH in past meetings and final scores, whether the game
// stored it as WAS or WSH.
func TestWashingtonReadsWSHInMeetingsAndFinals(t *testing.T) {
	games := []models.Game{
		final(t, 1, 2025, 5, "2025-10-05 10:00", "WAS", 27, "DAL", 20, -3, 44),
		final(t, 2, 2026, 2, "2026-09-20 10:00", "DAL", 17, "WAS", 24, -2.5, 44),
		scheduled(t, 3, 2026, 9, "2026-11-08 10:00", "WSH", "DAL", -1, 44),
	}
	got := BuildGames(scopeAt(t, Moment{Season: 2026, Week: 9}, "2026-11-01 12:00", games...)).Days[0].Games[0].Meetings
	want := []string{
		"2026 wk 2: DAL 17 @ WSH 24, WSH covered",
		"2025 wk 5: WSH 27 @ DAL 20, WSH covered",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("meetings\n%v\nwant\n%v", got, want)
	}
	g := onlyGame(t, BuildGames(scopeAt(t, Moment{Season: 2026, Week: 2}, "2026-09-25 12:00", games[1])))
	if g.Final != "DAL 17, WSH 24 · WSH covered · under" {
		t.Errorf("final %q", g.Final)
	}
}

// Season Final lists no games.
func TestSeasonFinalHasNoGames(t *testing.T) {
	sec := BuildGames(scopeAt(t, Moment{Season: 2026, Final: true}, "2027-02-01 12:00", comparisonGames(t)...))
	if len(sec.Days) != 0 {
		t.Errorf("days %+v; want none at Season Final", sec.Days)
	}
}

func TestPastMeetingsStopAtThree(t *testing.T) {
	var games []models.Game
	for i, week := range []int{2, 4, 6, 8} {
		games = append(games, final(t, i+1, 2026, week, "2026-09-13 10:00", "DET", 20, "GB", 10, 3, 44))
		games[i].Date = games[i].Date.AddDate(0, 0, 14*i)
	}
	games = append(games, scheduled(t, 9, 2026, 12, "2026-11-26 10:00", "GB", "DET", -1, 44))
	got := BuildGames(scopeAt(t, Moment{Season: 2026, Week: 12}, "2026-11-20 12:00", games...)).Days[0].Games[0].Meetings
	if len(got) != 3 || !strings.HasPrefix(got[0], "2026 wk 8") {
		t.Errorf("meetings %v; want the 3 newest, week 8 first", got)
	}
}

// The gold highlight needs 3+ decided results on both sides and a 15-point
// gap; a number needs a third of its bar's scale.
func TestGoldHighlightThresholds(t *testing.T) {
	recs := []struct {
		name string
		a, h Record
		want string
	}{
		{"15-point gap", Record{W: 13, L: 7}, Record{W: 10, L: 10}, "away"},
		{"14-point gap", Record{W: 16, L: 9}, Record{W: 10, L: 10}, ""},
		{"home higher", Record{W: 0, L: 3}, Record{W: 3, L: 0}, "home"},
		{"two decided", Record{W: 2, L: 0, P: 4}, Record{W: 0, L: 3}, ""},
	}
	for _, tt := range recs {
		if got := recordRow("x", tt.a, tt.h).Gold; got != tt.want {
			t.Errorf("%s: gold %q; want %q", tt.name, got, tt.want)
		}
	}
	nums := []struct {
		a, h float64
		want string
	}{{3.4, 0, "away"}, {3.2, 0, ""}, {-4, 0, "home"}}
	for _, tt := range nums {
		if got := numberRow("x", "", "", tt.a, tt.h, 10, true, true).Gold; got != tt.want {
			t.Errorf("numbers %v vs %v: gold %q; want %q", tt.a, tt.h, got, tt.want)
		}
	}
	if got := numberRow("x", "", "", 9, 0, 10, true, false).Gold; got != "" {
		t.Errorf("one side with no games: gold %q; want none", got)
	}
}
