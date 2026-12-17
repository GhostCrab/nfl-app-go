package mcpserver_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"nfl-app-go/models"
)

// Seam 1 tests for the club-wide tools, get_club_picks and get_standings.

// The wire contract of get_club_picks, as an agent decodes it.
type clubPicksOut struct {
	Season  int             `json:"season"`
	Week    int             `json:"week"`
	Members []clubMemberOut `json:"members"`
}

type clubMemberOut struct {
	Name        string           `json:"name"`
	HiddenPicks int              `json:"hidden_picks"`
	GameDays    []clubGameDayOut `json:"game_days"`
}

type clubGameDayOut struct {
	Date  string    `json:"date"`
	Picks []pickOut `json:"picks"`
}

func TestGetClubPicksReturnsOnlyWhatTheVisibilityFilterAllows(t *testing.T) {
	club := newFakeClub(week16Games())
	club.addMember(memberID, "Me")
	club.addMember(0, "Alice")
	club.addMember(3, "Bob")
	club.hide(satDETatGB) // Saturday's picks are not revealed yet
	club.hide(satBUFatNE)
	club.addPick(0, 16, thuLARatSEA, team("LAR"), models.PickResultWin)
	club.addPick(0, 16, satDETatGB, team("DET"), models.PickResultPending)
	club.addPick(0, 16, satBUFatNE, overID, models.PickResultPending)
	club.addPick(3, 16, satDETatGB, team("GB"), models.PickResultPending)
	club.addPick(memberID, 16, thuLARatSEA, overID, models.PickResultWin)
	club.addPick(memberID, 16, satDETatGB, team("DET"), models.PickResultPending)
	session := connect(t, club, pt(18, 9, 0))

	var out clubPicksOut
	summary := callTool(t, session, "get_club_picks", nil, &out)

	if out.Season != season || out.Week != 16 {
		t.Fatalf("want season %d week 16, got season %d week %d", season, out.Season, out.Week)
	}
	want := []clubMemberOut{
		{Name: "Alice", HiddenPicks: 2, GameDays: []clubGameDayOut{{Date: "2026-12-17", Picks: []pickOut{
			{GameID: thuLARatSEA, Matchup: "LAR @ SEA", PickType: "spread", Side: "LAR", Result: "win", GameState: "scheduled"},
		}}}},
		{Name: "Bob", HiddenPicks: 1, GameDays: []clubGameDayOut{}},
	}
	if len(out.Members) != len(want) {
		t.Fatalf("members = %+v, want Alice and Bob only (never the signed-in member)", out.Members)
	}
	for i, w := range want {
		got := out.Members[i]
		if got.Name != w.Name || got.HiddenPicks != w.HiddenPicks || len(got.GameDays) != len(w.GameDays) {
			t.Fatalf("member %d = %+v, want %+v", i, got, w)
		}
		for j := range w.GameDays {
			if got.GameDays[j].Date != w.GameDays[j].Date || !slices.Equal(got.GameDays[j].Picks, w.GameDays[j].Picks) {
				t.Errorf("%s's Game Day %d = %+v, want %+v", w.Name, j, got.GameDays[j], w.GameDays[j])
			}
		}
	}
	for _, m := range out.Members {
		for _, day := range m.GameDays {
			for _, p := range day.Picks {
				if p.GameID == satDETatGB || p.GameID == satBUFatNE {
					t.Errorf("%s's pick on hidden game %d leaked: %+v", m.Name, p.GameID, p)
				}
			}
		}
	}
	for _, phrase := range []string{"Week 16", "2 other club members", "1 visible", "3 hidden"} {
		if !strings.Contains(summary, phrase) {
			t.Errorf("summary %q should mention %q", summary, phrase)
		}
	}
}

func TestGetClubPicksForAnExplicitWeek(t *testing.T) {
	club := newFakeClub(week16Games())
	club.addMember(0, "Alice")
	club.addMember(3, "Bob")
	club.addPick(0, 16, satDETatGB, team("DET"), models.PickResultPending)
	club.addPick(0, 17, friDALatPHI, team("PHI"), models.PickResultPending)
	session := connect(t, club, pt(17, 9, 0))

	var out clubPicksOut
	callTool(t, session, "get_club_picks", map[string]any{"week": 17}, &out)

	if out.Week != 17 || len(out.Members) != 1 || out.Members[0].Name != "Alice" {
		t.Fatalf("want only Alice's week 17 picks (Bob made none), got %+v", out)
	}
	days := out.Members[0].GameDays
	if len(days) != 1 || days[0].Date != "2026-12-25" || len(days[0].Picks) != 1 || days[0].Picks[0].Side != "PHI" {
		t.Errorf("want Alice's PHI pick on the Christmas Game Day, got %+v", days)
	}
}

func TestGetClubPicksWithNoOtherPicksSaysSo(t *testing.T) {
	club := newFakeClub(week16Games())
	club.addMember(memberID, "Me")
	club.addPick(memberID, 16, satDETatGB, team("DET"), models.PickResultPending)
	session := connect(t, club, pt(17, 9, 0))

	var out clubPicksOut
	summary := callTool(t, session, "get_club_picks", nil, &out)

	if out.Members == nil || len(out.Members) != 0 {
		t.Fatalf("want an empty member list, got %#v", out.Members)
	}
	if !strings.Contains(summary, "0 picks") {
		t.Errorf("summary %q should say there are 0 picks", summary)
	}
}

// The wire contract of get_standings, as an agent decodes it.
type standingsOut struct {
	Season      int           `json:"season"`
	ThroughWeek int           `json:"through_week"`
	Members     []standingOut `json:"members"`
}

type standingOut struct {
	Rank       int    `json:"rank"`
	Name       string `json:"name"`
	You        bool   `json:"you"`
	Points     int    `json:"points"`
	WeekPoints int    `json:"week_points"`
	Weeks      []struct {
		Week   int `json:"week"`
		Points int `json:"points"`
	} `json:"weeks"`
}

func TestGetStandingsRanksTheClubThroughTheCurrentWeek(t *testing.T) {
	club := newFakeClub(week16Games())
	club.addMember(memberID, "Me")
	club.addMember(0, "Alice")
	club.addMember(3, "Bob")
	club.addMember(4, "Carol")
	club.score(memberID, 16, 2)
	club.score(0, 16, 4)
	club.score(0, 17, 3) // a week that hasn't been reached never counts
	club.score(3, 16, 2)
	session := connect(t, club, pt(19, 16, 0))

	var out standingsOut
	summary := callTool(t, session, "get_standings", nil, &out)

	if out.Season != season || out.ThroughWeek != 16 {
		t.Fatalf("want season %d through week 16, got season %d through week %d", season, out.Season, out.ThroughWeek)
	}
	type row struct {
		rank   int
		name   string
		you    bool
		points int
	}
	want := []row{{1, "Alice", false, 4}, {2, "Bob", false, 2}, {2, "Me", true, 2}, {4, "Carol", false, 0}}
	var got []row
	for _, m := range out.Members {
		got = append(got, row{m.Rank, m.Name, m.You, m.Points})
	}
	if !slices.Equal(got, want) {
		t.Fatalf("standings = %+v, want %+v", got, want)
	}
	alice := out.Members[0]
	if alice.WeekPoints != 4 {
		t.Errorf("Alice's week 16 points = %d, want 4", alice.WeekPoints)
	}
	if len(alice.Weeks) != 16 || alice.Weeks[15].Week != 16 || alice.Weeks[15].Points != 4 || alice.Weeks[0].Week != 1 || alice.Weeks[0].Points != 0 {
		t.Errorf("Alice's weeks = %+v, want weeks 1-16 with 4 points in week 16", alice.Weeks)
	}
	for _, phrase := range []string{"through week 16", "Alice leads with 4 points", "tied for 2nd of 4", "2 points"} {
		if !strings.Contains(summary, phrase) {
			t.Errorf("summary %q should mention %q", summary, phrase)
		}
	}
}

func TestGetStandingsIsReadOnlyWithAnOutputSchemaAndSummary(t *testing.T) {
	club := newFakeClub(week16Games())
	club.addMember(memberID, "Me")
	session := connect(t, club, pt(17, 9, 0))

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	var found bool
	for _, tool := range tools.Tools {
		if tool.Name != "get_standings" {
			continue
		}
		found = true
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("get_standings should be annotated read-only, got %+v", tool.Annotations)
		}
		props, _ := tool.OutputSchema.(map[string]any)["properties"].(map[string]any)
		for _, field := range []string{"season", "through_week", "members"} {
			if _, ok := props[field]; !ok {
				t.Errorf("get_standings output schema should declare %q, got %v", field, tool.OutputSchema)
			}
		}
	}
	if !found {
		t.Fatalf("get_standings is not listed")
	}

	res := callToolRaw(t, session, "get_standings", nil)
	if res.IsError || !strings.Contains(textOf(res), "You are 1st of 1 with 0 points") {
		t.Errorf("get_standings should always include a text summary, got %q", textOf(res))
	}
}
