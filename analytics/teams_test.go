package analytics

import (
	"strings"
	"testing"

	"nfl-app-go/models"
)

// KC over four weeks of 2026, plus one 2025 game:
//
//	wk1 DEN 20 @ KC 27, KC -3, total 44: home favorite, division, covers by 4, over by 3
//	wk2 KC 17 @ BUF 24, KC +2.5, total 48: road underdog, misses by 4.5, under by 7
//	wk3 LV 10 @ KC 30, KC -9.5, total 45: favored by 7+, division, after a loss, covers by 10.5, under by 5
//	wk4 KC 21 @ NYJ 24, KC +3, total 45: road underdog, pushes both
func kcSeason(t *testing.T) []models.Game {
	return []models.Game{
		final(t, 90, 2025, 18, "2026-01-04 10:00", "KC", 10, "LAC", 20, -3, 41),
		final(t, 1, 2026, 1, "2026-09-13 10:00", "DEN", 20, "KC", 27, -3, 44),
		final(t, 2, 2026, 2, "2026-09-20 10:00", "KC", 17, "BUF", 24, -2.5, 48),
		final(t, 3, 2026, 3, "2026-09-27 13:25", "LV", 10, "KC", 30, -9.5, 45),
		final(t, 4, 2026, 4, "2026-10-04 10:00", "KC", 21, "NYJ", 24, -3, 45),
	}
}

func teamRow(t *testing.T, sec TeamsSection, team string) TeamRow {
	t.Helper()
	for _, r := range sec.Rows {
		if r.Team == team {
			return r
		}
	}
	t.Fatalf("no %s row", team)
	return TeamRow{}
}

func splitText(r TeamRow) string {
	var parts []string
	for _, s := range r.Splits {
		parts = append(parts, s.Label+" "+s.Value+" "+s.Record)
	}
	return strings.Join(parts, " | ")
}

// Going into week 4 the row counts weeks 1-3 only.
func TestTeamRowCountsWeeksBeforeTheMoment(t *testing.T) {
	sec := BuildTeams(scopeAt(t, Moment{Season: 2026, Week: 4}, "2026-09-29 12:00", kcSeason(t)...))
	kc := teamRow(t, sec, "KC")
	checks := []struct{ name, got, want string }{
		{"W-L", kc.WonLost, "2-1"},
		{"cover %", kc.Cover.Value, "67%"},
		{"cover record", kc.Cover.Record, "2-1"},
		{"avg cover", kc.AvgCover.Value, "+3.3"},
		{"over %", kc.Over.Value, "33%"},
		{"over record", kc.Over.Record, "1-2"},
		{"avg vs total", kc.AvgTotal.Value, "-3.0"},
		{"schedule", kc.SOS, "33%"},
		{"last 3", kc.Last3, "+6.7"},
		{"last 5", strings.Join(kc.Last5, ""), "WLW"},
		{"division", kc.Division, "AFC West"},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("KC %s = %q; want %q", c.name, c.got, c.want)
		}
	}
	if kc.Logo == "" {
		t.Error("KC row has no logo")
	}
}

// Season Final counts every week; last 5 shows a push.
func TestTeamRowAtSeasonFinal(t *testing.T) {
	kc := teamRow(t, BuildTeams(scopeAt(t, Moment{Season: 2026, Final: true}, "2027-01-20 12:00", kcSeason(t)...)), "KC")
	if kc.Cover.Record != "2-1-1" || kc.Over.Record != "1-2-1" || strings.Join(kc.Last5, "") != "WLWP" {
		t.Errorf("KC final cover %s, over %s, last 5 %v; want 2-1-1, 1-2-1, WLWP", kc.Cover.Record, kc.Over.Record, kc.Last5)
	}
}

// Going into week 1 the table shows last season's final records.
func TestTeamsGoingIntoWeek1UseLastSeason(t *testing.T) {
	kc := teamRow(t, BuildTeams(scopeAt(t, Moment{Season: 2026, Week: 1}, "2026-09-01 12:00", kcSeason(t)...)), "KC")
	if kc.WonLost != "0-1" || kc.Cover.Record != "0-1" {
		t.Errorf("KC going into week 1: W-L %s, cover %s; want last season's 0-1, 0-1", kc.WonLost, kc.Cover.Record)
	}
}

// Every team gets a row, with dashes where it has no games yet.
func TestTeamsListAll32(t *testing.T) {
	sec := BuildTeams(scopeAt(t, Moment{Season: 2026, Week: 4}, "2026-09-29 12:00", kcSeason(t)...))
	if len(sec.Rows) != 32 {
		t.Fatalf("%d rows; want 32", len(sec.Rows))
	}
	sea := teamRow(t, sec, "SEA")
	if sea.Cover.Value != "–" || sea.AvgCover.Value != "–" || sea.WonLost != "–" || sea.Club != "–" || sea.Cover.Heat != "" {
		t.Errorf("SEA with no games: %+v; want dashes and no colour", sea)
	}
}

// A team row's splits, all against the spread.
func TestTeamSplits(t *testing.T) {
	kc := teamRow(t, BuildTeams(scopeAt(t, Moment{Season: 2026, Final: true}, "2027-01-20 12:00", kcSeason(t)...)), "KC")
	want := "Home 100% 2-0 | Road 0% 0-1-1 | Favorite 100% 2-0 | Underdog 0% 0-1-1 | Favored by 7+ 100% 1-0 | Division 100% 2-0 | After a loss 100% 1-0 | Last season 0% 0-1"
	if got := splitText(kc); got != want {
		t.Errorf("KC splits\n got %s\nwant %s", got, want)
	}
}

// Week 1 of 2026, read going into week 2:
//
//	DEN 20 @ KC 27, KC -3, total 44: KC covers by 4, DEN misses by 4, over by 3
//	MIA 20 @ BUF 21, BUF -3, total 44: MIA covers by 2, BUF misses by 2, under by 3
func twoGames(t *testing.T) []models.Game {
	return []models.Game{
		final(t, 1, 2026, 1, "2026-09-13 10:00", "DEN", 20, "KC", 27, -3, 44),
		final(t, 2, 2026, 1, "2026-09-13 13:25", "MIA", 20, "BUF", 21, -3, 44),
	}
}

// Cover % and avg cover are coloured by rank on the green-to-red scale; over %
// and avg vs total on the neutral one. Ties share their average rank.
func TestTeamCellsColouredByRank(t *testing.T) {
	sec := BuildTeams(scopeAt(t, Moment{Season: 2026, Week: 2}, "2026-09-15 12:00", twoGames(t)...))
	got := map[string]string{}
	for _, team := range []string{"KC", "MIA", "BUF", "DEN", "SEA"} {
		r := teamRow(t, sec, team)
		got[team] = strings.Join([]string{r.Cover.Heat, r.AvgCover.Heat, r.Over.Heat, r.AvgTotal.Heat}, ",")
	}
	want := map[string]string{
		"KC":  "r3,r4,n3,n3",
		"MIA": "r3,r3,n1,n1",
		"BUF": "r1,r1,n1,n1",
		"DEN": "r1,r0,n3,n3",
		"SEA": ",,,",
	}
	for team, w := range want {
		if got[team] != w {
			t.Errorf("%s cover, avg cover, over, avg vs total = %s; want %s", team, got[team], w)
		}
	}
}

func pickOn(game, team int, result models.PickResult) models.Pick {
	return models.Pick{GameID: game, TeamID: team, Season: 2026, Week: 1, Result: result,
		PickType: models.DeterminePickTypeFromLegacyTeamID(team)}
}

func espn(t *testing.T, abbr string) int {
	t.Helper()
	id, ok := models.ESPNTeamID(abbr)
	if !ok {
		t.Fatalf("no ESPN id for %s", abbr)
	}
	return id
}

func clubScope(t *testing.T) Scope {
	return NewScope(Inputs{
		Moment: Moment{Season: 2026, Week: 2}, Now: pacific(t, "2026-09-15 12:00"),
		Games: map[int][]models.Game{2026: twoGames(t)},
		Picks: []models.Pick{
			pickOn(1, espn(t, "KC"), models.PickResultWin),
			pickOn(1, espn(t, "KC"), models.PickResultWin),
			pickOn(1, espn(t, "DEN"), models.PickResultLoss),
			pickOn(1, 99, models.PickResultWin), // an over: no team's record
			pickOn(2, espn(t, "BUF"), models.PickResultVoid),
			pickOn(2, espn(t, "MIA"), models.PickResultPush),
		},
	})
}

// The club column is the club's graded spread picks on the team. A pick on
// the opponent counts under the opponent; over/under picks and Void count
// under no team.
func TestTeamClubRecord(t *testing.T) {
	sec := BuildTeams(clubScope(t))
	for team, want := range map[string]string{"KC": "2-0", "DEN": "0-1", "MIA": "0-0-1", "BUF": "–"} {
		if got := teamRow(t, sec, team).Club; got != want {
			t.Errorf("%s club record = %s; want %s", team, got, want)
		}
	}
}

func firstTeams(sec TeamsSection, n int) string {
	var out []string
	for _, r := range sec.Rows[:n] {
		out = append(out, r.Team)
	}
	return strings.Join(out, " ")
}

// The table sorts by cover % (the default), avg cover, over %, wins or club
// record, high to low, teams with nothing to sort by last, ties by name.
func TestTeamsSort(t *testing.T) {
	tests := []struct{ sort, want, key string }{
		{"", "KC MIA BUF DEN", "cover"},
		{"bogus", "KC MIA BUF DEN", "cover"},
		{"avgcover", "KC MIA BUF DEN", "avgcover"},
		{"over", "DEN KC BUF MIA", "over"},
		{"wins", "BUF KC DEN MIA", "wins"},
		{"club", "KC DEN ARI ATL", "club"},
	}
	for _, tt := range tests {
		s := clubScope(t)
		s.TeamSort = tt.sort
		sec := BuildTeams(s)
		if got := firstTeams(sec, 4); got != tt.want || sec.Sort != tt.key {
			t.Errorf("sort %q: %s (key %q); want %s (key %q)", tt.sort, got, sec.Sort, tt.want, tt.key)
		}
	}
}

// Sort links keep the Going into Week moment.
func TestTeamsSortLinksKeepTheMoment(t *testing.T) {
	sec := BuildTeams(scopeAt(t, Moment{Season: 2025, Final: true}, "2026-02-20 12:00"))
	if got, want := sec.Href("over"), "/analytics?season=2025&week=final&sort=over#an-teams"; got != want {
		t.Errorf("over link %s; want %s", got, want)
	}
	if !sec.On("cover") || sec.On("over") {
		t.Error("default sort should be cover only")
	}
}

// NE's 2026, six weeks, at Season Final:
//
//	wk1 NYJ 10 @ NE 20, NE -7: favored by exactly 7, covers
//	wk2 NE 20 @ MIA 20, NE +1: a tie, covers
//	wk3 BUF 20 @ NE 21, NE -2: after a tie (not a loss), misses
//	wk4 NE 10 @ NYJ 20, NE +3: misses
//	wk5 MIA 20 @ NE 27, NE -3: after a loss, covers
//	wk6 NE 17 @ BUF 20, NE +3: pushes
func TestTeamEdgeCases(t *testing.T) {
	ne := teamRow(t, BuildTeams(scopeAt(t, Moment{Season: 2026, Final: true}, "2027-01-20 12:00",
		final(t, 1, 2026, 1, "2026-09-13 10:00", "NYJ", 10, "NE", 20, -7, 40),
		final(t, 2, 2026, 2, "2026-09-20 10:00", "NE", 20, "MIA", 20, -1, 40),
		final(t, 3, 2026, 3, "2026-09-27 10:00", "BUF", 20, "NE", 21, -2, 40),
		final(t, 4, 2026, 4, "2026-10-04 10:00", "NE", 10, "NYJ", 20, -3, 40),
		final(t, 5, 2026, 5, "2026-10-11 10:00", "MIA", 20, "NE", 27, -3, 40),
		final(t, 6, 2026, 6, "2026-10-18 10:00", "NE", 17, "BUF", 20, -3, 40),
	)), "NE")
	if got := strings.Join(ne.Last5, ""); got != "WLLWP" {
		t.Errorf("NE last 5 = %s; want WLLWP (weeks 2-6)", got)
	}
	for _, sp := range ne.Splits {
		if sp.Label == "Favored by 7+" && sp.Record != "1-0" {
			t.Errorf("NE favored by 7+ = %q; want 1-0 (a 7-point favorite counts)", sp.Record)
		}
		if sp.Label == "After a loss" && sp.Record != "1-0" {
			t.Errorf("NE after a loss = %q; want 1-0 (a tie is not a loss)", sp.Record)
		}
	}
}

// Sorting by wins counts a tie as half a win: 0-0-1 sits with 1-1.
func TestTeamsSortByWinsCountsTiesHalf(t *testing.T) {
	s := scopeAt(t, Moment{Season: 2026, Final: true}, "2027-01-20 12:00",
		final(t, 1, 2026, 1, "2026-09-13 10:00", "ARI", 10, "ATL", 10, -3, 40),
		final(t, 2, 2026, 1, "2026-09-13 10:00", "CAR", 20, "CHI", 10, -3, 40),
		final(t, 3, 2026, 2, "2026-09-20 10:00", "CAR", 10, "CHI", 20, -3, 40),
	)
	s.TeamSort = "wins"
	if got := firstTeams(BuildTeams(s), 4); got != "ARI ATL CAR CHI" {
		t.Errorf("sorted by wins: %s; want ARI ATL CAR CHI (all at half)", got)
	}
}
