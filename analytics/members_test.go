package analytics

import (
	"strings"
	"testing"

	"nfl-app-go/models"
)

// spreadPick is a member's graded pick on a team (by abbreviation).
func spreadPick(t *testing.T, user, game int, team string, result models.PickResult) models.Pick {
	t.Helper()
	id, ok := models.ESPNTeamID(team)
	if !ok {
		t.Fatalf("unknown team %q", team)
	}
	return models.Pick{UserID: user, GameID: game, TeamID: id, PickType: models.PickTypeSpread, Result: result}
}

// totalPick is a member's graded over (true) or under (false) pick.
func totalPick(user, game int, over bool, result models.PickResult) models.Pick {
	id := 98
	if over {
		id = 99
	}
	return models.Pick{UserID: user, GameID: game, TeamID: id, PickType: models.PickTypeOverUnder, Result: result}
}

func membersAt(t *testing.T, m Moment, games []models.Game, users []models.User, picks ...models.Pick) MembersSection {
	t.Helper()
	bySeason := map[int][]models.Game{}
	for _, g := range games {
		bySeason[g.Season] = append(bySeason[g.Season], g)
	}
	return BuildMembers(NewScope(Inputs{Moment: m, Games: bySeason, Picks: picks, Members: users, Now: pacific(t, "2026-12-30 12:00")}))
}

func memberRow(t *testing.T, sec MembersSection, name string) MemberRow {
	t.Helper()
	for _, r := range sec.Rows {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("no row for %q in %+v", name, sec.Rows)
	return MemberRow{}
}

var (
	ann = models.User{ID: 1, Name: "Ann"}
	bob = models.User{ID: 2, Name: "Bob"}
)

// A spread pick counts as a favorite or underdog by the Locked Line, and as
// home or road by where the picked team played. A pick'em is neither
// favorite nor underdog. Void picks stay out of every record.
func TestMemberSpreadSplits(t *testing.T) {
	games := []models.Game{
		final(t, 1, 2026, 1, "2026-09-13 10:00", "BUF", 20, "KC", 24, -3, 48),  // KC favored
		final(t, 2, 2026, 1, "2026-09-13 13:00", "DAL", 30, "PHI", 10, -6, 44), // PHI favored
		final(t, 3, 2026, 1, "2026-09-14 17:15", "NYJ", 17, "NE", 17, 0, 40),   // pick'em
		final(t, 4, 2026, 2, "2026-09-20 10:00", "SF", 27, "SEA", 20, 2, 45),   // SF favored
	}
	sec := membersAt(t, Moment{Season: 2026, Final: true}, games, []models.User{ann},
		spreadPick(t, 1, 1, "KC", models.PickResultWin),   // home favorite, covers
		spreadPick(t, 1, 2, "DAL", models.PickResultWin),  // road underdog, covers
		spreadPick(t, 1, 3, "NE", models.PickResultPush),  // home pick'em, push
		spreadPick(t, 1, 4, "SEA", models.PickResultLoss), // home underdog, misses
		spreadPick(t, 1, 4, "SF", models.PickResultVoid),  // left out
	)
	r := memberRow(t, sec, "Ann")
	checks := []struct {
		name string
		got  Record
		want string
	}{
		{"spread", r.Spread, "2-1-1"},
		{"favorites", r.Favorite, "1-0"},
		{"underdogs", r.Underdog, "1-1"},
		{"home", r.Home, "1-1-1"},
		{"road", r.Road, "1-0"},
	}
	for _, c := range checks {
		if c.got.String() != c.want {
			t.Errorf("%s record %s; want %s", c.name, c.got, c.want)
		}
	}
}

// Over/under picks count in their own records, split into overs and unders,
// and never in the spread records.
func TestMemberOverUnderSplits(t *testing.T) {
	games := []models.Game{
		final(t, 1, 2026, 1, "2026-09-13 10:00", "BUF", 30, "KC", 24, -3, 48),  // 54: over
		final(t, 2, 2026, 1, "2026-09-13 13:00", "DAL", 20, "PHI", 24, -6, 44), // 44: push
		final(t, 3, 2026, 1, "2026-09-14 17:15", "NYJ", 10, "NE", 13, -1, 40),  // 23: under
	}
	sec := membersAt(t, Moment{Season: 2026, Final: true}, games, []models.User{ann},
		totalPick(1, 1, true, models.PickResultWin),
		totalPick(1, 2, false, models.PickResultPush),
		totalPick(1, 3, true, models.PickResultLoss),
	)
	r := memberRow(t, sec, "Ann")
	if r.OverUnder.String() != "1-1-1" || r.Over.String() != "1-1" || r.Under.String() != "0-0-1" {
		t.Errorf("over/under %s, overs %s, unders %s; want 1-1-1, 1-1, 0-0-1", r.OverUnder, r.Over, r.Under)
	}
	if r.Spread.String() != "0-0" || r.Home.String() != "0-0" || r.Road.String() != "0-0" {
		t.Errorf("over/under picks reached spread records: spread %s home %s road %s", r.Spread, r.Home, r.Road)
	}
}

func gridCell(t *testing.T, sec MembersSection, view, name, team string) GridCell {
	t.Helper()
	for _, g := range sec.Grids {
		if g.Key != view {
			continue
		}
		col := -1
		for i, tm := range sec.Teams {
			if tm == team {
				col = i
			}
		}
		if col < 0 {
			t.Fatalf("no %s column in %v", team, sec.Teams)
		}
		for _, r := range g.Rows {
			if r.Name == name {
				return r.Cells[col]
			}
		}
		t.Fatalf("no %s row in the %s grid", name, view)
	}
	t.Fatalf("no %q grid in %+v", view, sec.Grids)
	return GridCell{}
}

// The grid has the 32 teams across, alphabetically, and three breakdowns, All
// first. A spread pick counts under the picked team only; one over/under pick
// counts under both teams in its game; All counts both. Washington is one
// column whether a game says WAS or WSH.
func TestMemberGridBreakdowns(t *testing.T) {
	games := []models.Game{
		final(t, 1, 2026, 1, "2026-09-13 10:00", "WAS", 30, "KC", 24, -3, 48), // over
	}
	sec := membersAt(t, Moment{Season: 2026, Final: true}, games, []models.User{ann},
		spreadPick(t, 1, 1, "WAS", models.PickResultWin),
		totalPick(1, 1, false, models.PickResultLoss),
	)
	if len(sec.Teams) != 32 || sec.Teams[0] != "ARI" || sec.Teams[31] != "WSH" {
		t.Errorf("grid teams %v; want the 32 teams, ARI to WSH", sec.Teams)
	}
	var keys []string
	for _, g := range sec.Grids {
		keys = append(keys, g.Key+"="+g.Label)
	}
	if got := strings.Join(keys, " "); got != "all=All spread=Spread ou=Over/under against=Against" {
		t.Errorf("grid breakdowns %q; want All, Spread, Over/under, Against", got)
	}
	tests := []struct{ view, team, want string }{
		{"spread", "WSH", "1-0"},
		{"spread", "KC", ""},
		{"ou", "WSH", "0-1"},
		{"ou", "KC", "0-1"},
		{"all", "WSH", "1-1"},
		{"all", "KC", "0-1"},
	}
	for _, tt := range tests {
		c := gridCell(t, sec, tt.view, "Ann", tt.team)
		got := ""
		if c.Picked() {
			got = c.Rec.String()
		}
		if got != tt.want {
			t.Errorf("%s grid, %s: %q; want %q", tt.view, tt.team, got, tt.want)
		}
	}
}

// The Against grid counts a spread pick under the team the member picked
// against: the picked team's opponent, home or road. The record is the
// member's own: they cover when that team doesn't. Over/under picks
// and Void picks stay out, and Against never adds into All. Washington is one
// column whether a game says WAS or WSH.
func TestMemberGridAgainst(t *testing.T) {
	games := []models.Game{
		final(t, 1, 2026, 1, "2026-09-13 10:00", "LAC", 20, "KC", 24, -3, 48),
		final(t, 2, 2026, 2, "2026-09-20 10:00", "DEN", 20, "LAC", 17, -3, 48),
		final(t, 3, 2026, 3, "2026-09-27 10:00", "LAC", 20, "WAS", 20, -3, 48),
		final(t, 4, 2026, 4, "2026-10-04 10:00", "LAC", 20, "LV", 20, -3, 48),
	}
	W, L, P, V := models.PickResultWin, models.PickResultLoss, models.PickResultPush, models.PickResultVoid
	sec := membersAt(t, Moment{Season: 2026, Final: true}, games, []models.User{ann},
		spreadPick(t, 1, 1, "KC", W),  // against LAC on the road
		spreadPick(t, 1, 2, "DEN", W), // against LAC at home
		spreadPick(t, 1, 3, "LAC", L), // against WSH, listed as WAS
		spreadPick(t, 1, 3, "WAS", P), // against LAC
		totalPick(1, 2, true, L),      // over/under: no side
		spreadPick(t, 1, 4, "LV", V),  // Void: left out
	)
	tests := []struct{ team, want string }{
		{"LAC", "2-0-1"},
		{"WSH", "0-1"},
		{"KC", ""},
		{"DEN", ""},
		{"LV", ""},
	}
	for _, tt := range tests {
		c := gridCell(t, sec, "against", "Ann", tt.team)
		got := ""
		if c.Picked() {
			got = c.Rec.String()
		}
		if got != tt.want {
			t.Errorf("against grid, %s: %q; want %q", tt.team, got, tt.want)
		}
	}
	if c := gridCell(t, sec, "all", "Ann", "LAC"); c.Rec.String() != "0-2" {
		t.Errorf("all grid, LAC: %s; want 0-2 (the LAC pick and the over, nothing from Against)", c.Rec)
	}
}

// Most picked against is the team with the most graded spread picks on its
// opponent (ties go alphabetically), with the member's record on those picks.
func TestMemberMostPickedAgainst(t *testing.T) {
	var games []models.Game
	var picks []models.Pick
	add := func(user int, against, picked string, results ...models.PickResult) {
		for _, res := range results {
			id := len(games) + 1
			games = append(games, final(t, id, 2026, 1+id%17, "2026-09-13 10:00", against, 20, picked, 24, -3, 48))
			picks = append(picks, spreadPick(t, user, id, picked, res))
		}
	}
	W, L, P := models.PickResultWin, models.PickResultLoss, models.PickResultPush
	add(1, "LAC", "KC", W, W, L)
	add(1, "LAC", "DEN", W, P)
	add(1, "NYJ", "BUF", W, W, W, W)
	add(2, "NE", "MIA", W)
	add(2, "ARI", "SEA", L)
	cal := models.User{ID: 3, Name: "Cal"}
	sec := membersAt(t, Moment{Season: 2026, Final: true}, games, []models.User{ann, bob, cal}, picks...)

	if a := memberRow(t, sec, "Ann").MostAgainst; a.Team != "LAC" || a.Picks != 5 || a.Rec.String() != "3-1-1" {
		t.Errorf("Ann most picked against %+v; want LAC, 5 picks, 3-1-1", a)
	}
	if b := memberRow(t, sec, "Bob").MostAgainst; b.Team != "ARI" || b.Picks != 1 {
		t.Errorf("Bob most picked against %+v; want ARI (tied, first alphabetically)", b)
	}
	if c := memberRow(t, sec, "Cal").MostAgainst; c.Team != "" {
		t.Errorf("Cal most picked against %+v; want none", c)
	}
}

// A cell is green with more covers, red with more misses, grey when even, and
// bold at 4+ decided picks with 75% or better, or 25% or worse.
func TestMemberGridCellTone(t *testing.T) {
	var games []models.Game
	var picks []models.Pick
	add := func(team string, results ...models.PickResult) {
		for _, res := range results {
			id := len(games) + 1
			games = append(games, final(t, id, 2026, 1+id%17, "2026-09-13 10:00", "BUF", 20, team, 24, -3, 48))
			picks = append(picks, spreadPick(t, 1, id, team, res))
		}
	}
	W, L, P := models.PickResultWin, models.PickResultLoss, models.PickResultPush
	add("KC", W, W, W, L)     // 75%, 4 decided: bold green
	add("DAL", W, W, L)       // 67%, 3 decided: green
	add("PHI", W, L, L, L)    // 25%, 4 decided: bold red
	add("SF", W, L, L)        // red
	add("SEA", W, L, P)       // even
	add("NE", P)              // even, pushes only
	add("DET", W, W, W, L, L) // 60%: green
	add("MIN", W, W, W)       // 100%, only 3 decided: green
	sec := membersAt(t, Moment{Season: 2026, Final: true}, games, []models.User{ann}, picks...)
	tests := []struct{ team, tone string }{
		{"KC", "good bold"}, {"DAL", "good"}, {"PHI", "bad bold"}, {"SF", "bad"},
		{"SEA", "even"}, {"NE", "even"}, {"DET", "good"}, {"MIN", "good"}, {"MIA", ""},
	}
	for _, tt := range tests {
		if c := gridCell(t, sec, "spread", "Ann", tt.team); c.Tone() != tt.tone {
			t.Errorf("%s cell %s tone %q; want %q", tt.team, c.Rec, c.Tone(), tt.tone)
		}
	}
}

// Most picked is the team with the most graded spread picks (ties go
// alphabetically). Best and worst need 3+ decided picks on the team; worst is
// left empty when the only qualifying team is already best.
func TestMemberTeams(t *testing.T) {
	var games []models.Game
	var picks []models.Pick
	add := func(user int, team string, results ...models.PickResult) {
		for _, res := range results {
			id := len(games) + 1
			games = append(games, final(t, id, 2026, 1+id%17, "2026-09-13 10:00", "BUF", 20, team, 24, -3, 48))
			picks = append(picks, spreadPick(t, user, id, team, res))
		}
	}
	W, L, P := models.PickResultWin, models.PickResultLoss, models.PickResultPush
	add(1, "KC", W, W, L, P, P) // 5 picks, 67%
	add(1, "DAL", W, W, W)      // 100%
	add(1, "PHI", L, L, W)      // 33%
	add(1, "SF", L, L)          // 0%, only 2 decided
	add(2, "SEA", W, W, L)      // Bob's only qualifying team
	add(2, "ARI", W)
	add(3, "NE", W, L)
	add(3, "ATL", L, P)
	cal := models.User{ID: 3, Name: "Cal"}
	sec := membersAt(t, Moment{Season: 2026, Final: true}, games, []models.User{ann, bob, cal}, picks...)

	a := memberRow(t, sec, "Ann")
	if a.MostPicked.Team != "KC" || a.MostPicked.Picks != 5 || a.MostPicked.Rec.String() != "2-1-2" {
		t.Errorf("Ann most picked %+v; want KC, 5 picks, 2-1-2", a.MostPicked)
	}
	if a.Best == nil || a.Best.Team != "DAL" || a.Worst == nil || a.Worst.Team != "PHI" {
		t.Errorf("Ann best %+v worst %+v; want DAL and PHI", a.Best, a.Worst)
	}
	b := memberRow(t, sec, "Bob")
	if b.MostPicked.Team != "SEA" || b.Best == nil || b.Best.Team != "SEA" || b.Worst != nil {
		t.Errorf("Bob most picked %+v best %+v worst %+v; want SEA, SEA and none", b.MostPicked, b.Best, b.Worst)
	}
	if c := memberRow(t, sec, "Cal"); c.MostPicked.Team != "ATL" || c.Best != nil {
		t.Errorf("Cal most picked %+v best %+v; want ATL (tied on picks, first alphabetically) and no best", c.MostPicked, c.Best)
	}
}

// Game Days hit counts the member's Game Days (Pacific dates) that scored a
// Daily Parlay: 2+ picks, no loss. A Void pick counts like a push.
func TestMemberGameDaysHit(t *testing.T) {
	games := []models.Game{
		final(t, 1, 2026, 1, "2026-09-10 17:20", "DAL", 20, "PHI", 24, -3, 47),
		final(t, 2, 2026, 1, "2026-09-13 10:00", "BUF", 20, "KC", 24, -3, 48),
		final(t, 3, 2026, 1, "2026-09-13 17:20", "SF", 20, "SEA", 24, -3, 44), // Sunday in Pacific, Monday in UTC
		final(t, 4, 2026, 1, "2026-09-14 17:15", "NYJ", 20, "NE", 24, -3, 41),
		final(t, 5, 2026, 2, "2026-09-20 10:00", "MIA", 20, "NE", 24, -3, 41),
		final(t, 6, 2026, 2, "2026-09-20 13:00", "DET", 20, "GB", 24, -3, 41),
	}
	W, L, V := models.PickResultWin, models.PickResultLoss, models.PickResultVoid
	sec := membersAt(t, Moment{Season: 2026, Final: true}, games, []models.User{ann},
		spreadPick(t, 1, 1, "PHI", W), // Thursday: one pick, misses the minimum
		spreadPick(t, 1, 2, "KC", W),  // Sunday 9/13: two wins, hit
		totalPick(1, 3, true, W),      //
		spreadPick(t, 1, 4, "NE", W),  // Monday: win and a loss
		totalPick(1, 4, false, L),     //
		spreadPick(t, 1, 5, "NE", W),  // Sunday 9/20: win and a void, hit
		spreadPick(t, 1, 6, "GB", V),  //
	)
	r := memberRow(t, sec, "Ann")
	if r.DaysHit != 2 || r.DaysPlayed != 4 {
		t.Errorf("Game Days hit %d of %d; want 2 of 4", r.DaysHit, r.DaysPlayed)
	}
	if sec.DayWord != "Game Day" {
		t.Errorf("day word %q; want Game Day", sec.DayWord)
	}
}

// A Game Day (or parlay before 2025) holding a pick still ungraded after its
// game's posted start counts as neither played nor hit until it is graded. A
// pending pick on a game not yet started stays invisible, so its day reads
// from its graded picks alone. A pending pick enters no record.
func TestDayWithAnUngradedStartedPickWaits(t *testing.T) {
	noLine := final(t, 3, 2026, 1, "2026-09-13 13:25", "SF", 20, "SEA", 24, -3, 44)
	noLine.Odds = nil // completed without a line: its picks stay pending
	later := scheduled(t, 6, 2026, 2, "2026-09-20 17:20", "DET", "GB", -3, 41)
	monday := final(t, 7, 2026, 1, "2026-09-14 17:15", "CHI", 20, "MIN", 24, -3, 44)
	monday.Odds = nil
	games := []models.Game{
		final(t, 1, 2026, 1, "2026-09-13 10:00", "BUF", 20, "KC", 24, -3, 48),
		final(t, 2, 2026, 1, "2026-09-13 10:00", "MIA", 20, "NE", 24, -3, 41),
		noLine,
		final(t, 4, 2026, 2, "2026-09-20 10:00", "NYJ", 20, "PHI", 24, -3, 41),
		final(t, 5, 2026, 2, "2026-09-20 13:00", "DAL", 20, "NYG", 24, -3, 41),
		later,
		monday,
	}
	W, P := models.PickResultWin, models.PickResultPending
	picks := []models.Pick{
		spreadPick(t, 1, 1, "KC", W), // Sunday 9/13: two wins and a pending pick
		spreadPick(t, 1, 2, "NE", W), // on a started game: waits
		spreadPick(t, 1, 3, "SEA", P),
		spreadPick(t, 1, 4, "PHI", W), // Sunday 9/20: two wins, and a pending pick
		spreadPick(t, 1, 5, "NYG", W), // on a game not started at "now": hit
		spreadPick(t, 1, 6, "GB", P),
		spreadPick(t, 1, 7, "MIN", P), // Monday 9/14: only a pending pick: waits
	}
	bySeason := map[int][]models.Game{2026: games}
	sec := BuildMembers(NewScope(Inputs{Moment: Moment{Season: 2026, Final: true}, Games: bySeason, Picks: picks,
		Members: []models.User{ann}, Now: pacific(t, "2026-09-20 16:00")}))
	r := memberRow(t, sec, "Ann")
	if r.DaysHit != 1 || r.DaysPlayed != 1 {
		t.Errorf("Game Days hit %d of %d; want 1 of 1 (9/13 and 9/14 wait for grading, 9/20 reads its graded picks)", r.DaysHit, r.DaysPlayed)
	}
	if r.Spread.String() != "4-0" || r.MostPicked.Picks != 1 {
		t.Errorf("spread %s, most picked %+v; want 4-0 with no pending pick counted", r.Spread, r.MostPicked)
	}
}

// Before 2025 a parlay holding an ungraded started pick waits the same way.
func TestParlayWithAnUngradedStartedPickWaitsBefore2025(t *testing.T) {
	noLine := final(t, 3, 2024, 5, "2024-10-07 17:15", "NO", 20, "KC", 24, -5, 43)
	noLine.Odds = nil
	games := []models.Game{
		final(t, 1, 2024, 5, "2024-10-06 10:00", "BUF", 20, "HOU", 24, -1, 47),
		final(t, 2, 2024, 5, "2024-10-06 13:00", "CLE", 20, "PHI", 24, -9, 42),
		noLine,
		final(t, 4, 2024, 6, "2024-10-13 10:00", "BUF", 20, "HOU", 24, -1, 47),
		final(t, 5, 2024, 6, "2024-10-13 13:00", "CLE", 20, "PHI", 24, -9, 42),
	}
	W := models.PickResultWin
	sec := membersAt(t, Moment{Season: 2024, Final: true}, games, []models.User{ann},
		spreadPick(t, 1, 1, "HOU", W), spreadPick(t, 1, 2, "PHI", W), spreadPick(t, 1, 3, "KC", models.PickResultPending),
		spreadPick(t, 1, 4, "HOU", W), spreadPick(t, 1, 5, "PHI", W))
	r := memberRow(t, sec, "Ann")
	if r.DaysHit != 1 || r.DaysPlayed != 1 {
		t.Errorf("Parlays hit %d of %d; want 1 of 1 (week 5 waits for grading)", r.DaysHit, r.DaysPlayed)
	}
}

// Going into week N counts only picks on earlier weeks; going into week 1 it
// counts last season's. The member table has a row for every member; the grid
// leaves out members with nothing graded in scope.
func TestMembersFollowGoingIntoWeek(t *testing.T) {
	games := []models.Game{
		final(t, 1, 2025, 18, "2026-01-04 10:00", "BUF", 20, "KC", 24, -3, 48),
		final(t, 2, 2026, 1, "2026-09-13 10:00", "BUF", 20, "KC", 24, -3, 48),
		final(t, 3, 2026, 2, "2026-09-20 10:00", "BUF", 20, "KC", 24, -3, 48),
	}
	W := models.PickResultWin
	picks := []models.Pick{
		spreadPick(t, 1, 1, "KC", W),
		spreadPick(t, 1, 2, "KC", W),
		spreadPick(t, 2, 3, "KC", W),
		{UserID: 2, GameID: 2, TeamID: 12, Result: models.PickResultPending},
	}
	users := []models.User{ann, bob}
	tests := []struct {
		m          Moment
		want, grid string
	}{
		{Moment{Season: 2026, Week: 1}, "Ann 1-0 Bob 0-0", "Ann"},
		{Moment{Season: 2026, Week: 2}, "Ann 1-0 Bob 0-0", "Ann"},
		{Moment{Season: 2026, Week: 3}, "Ann 1-0 Bob 1-0", "Ann Bob"},
		{Moment{Season: 2026, Final: true}, "Ann 1-0 Bob 1-0", "Ann Bob"},
	}
	for _, tt := range tests {
		sec := membersAt(t, tt.m, games, users, picks...)
		var got []string
		for _, r := range sec.Rows {
			got = append(got, r.Name+" "+r.Spread.String())
		}
		if strings.Join(got, " ") != tt.want {
			t.Errorf("%s: rows %v; want %s", tt.m.Label(), got, tt.want)
		}
		for _, g := range sec.Grids {
			var names []string
			for _, r := range g.Rows {
				names = append(names, r.Name)
			}
			if strings.Join(names, " ") != tt.grid {
				t.Errorf("%s: %s grid rows %v; want %s", tt.m.Label(), g.Label, names, tt.grid)
			}
		}
	}
}

// A member with nothing in scope still has a row, with no records, no teams
// and no Game Days.
func TestMemberWithNothingInScopeHasAnEmptyRow(t *testing.T) {
	games := []models.Game{final(t, 1, 2026, 1, "2026-09-13 10:00", "BUF", 20, "KC", 24, -3, 48)}
	sec := membersAt(t, Moment{Season: 2026, Final: true}, games, []models.User{bob, ann},
		spreadPick(t, 1, 1, "KC", models.PickResultWin))
	if len(sec.Rows) != 2 || sec.Rows[0].Name != "Ann" || sec.Rows[1].Name != "Bob" {
		t.Fatalf("rows %+v; want Ann then Bob", sec.Rows)
	}
	b := sec.Rows[1]
	if b.Spread.Total() != 0 || b.OverUnder.Total() != 0 || b.MostPicked.Team != "" || b.Best != nil || b.DaysPlayed != 0 {
		t.Errorf("Bob's row %+v; want it empty", b)
	}
}

// Before 2025 each week scores as parlays by category, not by Game Day: an
// ordinary Thursday, Sunday and Monday all fall in the week's regular parlay.
func TestMemberParlaysHitBefore2025(t *testing.T) {
	games := []models.Game{
		final(t, 1, 2024, 5, "2024-10-03 17:15", "TB", 20, "ATL", 24, -3, 44),
		final(t, 2, 2024, 5, "2024-10-06 10:00", "BUF", 20, "HOU", 24, -1, 47),
		final(t, 3, 2024, 5, "2024-10-07 17:15", "NO", 20, "KC", 24, -5, 43),
		final(t, 4, 2024, 6, "2024-10-13 10:00", "CLE", 20, "PHI", 24, -9, 42),
	}
	W := models.PickResultWin
	sec := membersAt(t, Moment{Season: 2024, Final: true}, games, []models.User{ann},
		spreadPick(t, 1, 1, "ATL", W), spreadPick(t, 1, 2, "HOU", W), spreadPick(t, 1, 3, "KC", W),
		spreadPick(t, 1, 4, "PHI", W)) // week 6: one pick, misses the minimum
	r := memberRow(t, sec, "Ann")
	if sec.DayWord != "Parlay" || r.DaysHit != 1 || r.DaysPlayed != 2 {
		t.Errorf("%ss hit %d of %d; want Parlays, 1 of 2", sec.DayWord, r.DaysHit, r.DaysPlayed)
	}
}
