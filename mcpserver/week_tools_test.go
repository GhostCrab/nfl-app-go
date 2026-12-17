package mcpserver_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"nfl-app-go/models"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Seam 1 tests for the week-scoped tools, list_games and get_my_picks.

// The wire contract of list_games, as an agent decodes it.
type weekGamesOut struct {
	Season      int       `json:"season"`
	Week        int       `json:"week"`
	LineLocked  bool      `json:"line_locked"`
	LineLocksAt string    `json:"line_locks_at"`
	Games       []gameOut `json:"games"`
}

// callTool calls a tool with arguments and decodes its structured content into
// out, returning the text summary. It fails the test on a tool error.
func callTool(t *testing.T, session *mcp.ClientSession, name string, args map[string]any, out any) string {
	t.Helper()
	res := callToolRaw(t, session, name, args)
	if res.IsError {
		t.Fatalf("%s returned a tool error: %v", name, textOf(res))
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured content: %v", err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatalf("decode structured content %s: %v", raw, err)
	}
	return textOf(res)
}

func callToolRaw(t *testing.T, session *mcp.ClientSession, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	if args == nil {
		args = map[string]any{}
	}
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("call %s: %v", name, err)
	}
	return res
}

func TestListGamesDefaultsToTheCurrentWeek(t *testing.T) {
	session := connect(t, newFakeClub(week16Games()), pt(17, 9, 0))

	var out weekGamesOut
	callTool(t, session, "list_games", nil, &out)

	if out.Season != season || out.Week != 16 {
		t.Fatalf("want season %d week 16, got season %d week %d", season, out.Season, out.Week)
	}
	var matchups []string
	for _, g := range out.Games {
		matchups = append(matchups, g.Matchup)
	}
	want := []string{"LAR @ SEA", "DET @ GB", "BUF @ NE"}
	if len(matchups) != len(want) {
		t.Fatalf("games = %v, want %v in kickoff order", matchups, want)
	}
	for i := range want {
		if matchups[i] != want[i] {
			t.Errorf("games = %v, want %v in kickoff order", matchups, want)
			break
		}
	}
}

func TestListGamesTakesAnyWeekAndRollsTheDefaultForward(t *testing.T) {
	tests := []struct {
		name     string
		now      time.Time
		args     map[string]any
		wantWeek int
		wantIDs  []int
	}{
		{"an explicit later week", pt(17, 9, 0), map[string]any{"week": 17}, 17, []int{friDALatPHI}},
		{"an explicit week that is already over", pt(26, 9, 0), map[string]any{"week": 16}, 16, []int{thuLARatSEA, satDETatGB, satBUFatNE}},
		{"the default after week 16's last game ends", pt(19, 22, 0), nil, 17, []int{friDALatPHI}},
		{"the default during week 16's last game", pt(19, 18, 0), nil, 16, []int{thuLARatSEA, satDETatGB, satBUFatNE}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			session := connect(t, newFakeClub(week16Games()), tt.now)

			var out weekGamesOut
			callTool(t, session, "list_games", tt.args, &out)

			var ids []int
			for _, g := range out.Games {
				ids = append(ids, g.GameID)
			}
			if out.Week != tt.wantWeek || !slices.Equal(ids, tt.wantIDs) {
				t.Errorf("week %d games %v, want week %d games %v", out.Week, ids, tt.wantWeek, tt.wantIDs)
			}
		})
	}
}

func TestListGamesReportsTheWeeksLockedLine(t *testing.T) {
	// Week 16 opens Thursday Dec 17, so its lines lock Wednesday Dec 16 at 10 PM PT.
	// Week 17 opens Friday Dec 25, so its lines lock Wednesday Dec 23 at 10 PM PT.
	tests := []struct {
		name       string
		now        time.Time
		week       int
		wantLocked bool
		wantLockAt string
	}{
		{"a minute before the lock", pt(16, 21, 59), 16, false, "2026-12-16T22:00:00-08:00"},
		{"a minute after the lock", pt(16, 22, 1), 16, true, "2026-12-16T22:00:00-08:00"},
		{"a later week is still open while this one is locked", pt(17, 9, 0), 17, false, "2026-12-23T22:00:00-08:00"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			session := connect(t, newFakeClub(week16Games()), tt.now)

			var out weekGamesOut
			summary := callTool(t, session, "list_games", map[string]any{"week": tt.week}, &out)

			if out.LineLocked != tt.wantLocked || out.LineLocksAt != tt.wantLockAt {
				t.Errorf("line_locked %t line_locks_at %q, want %t %q", out.LineLocked, out.LineLocksAt, tt.wantLocked, tt.wantLockAt)
			}
			wantPhrase := "Lines lock"
			if tt.wantLocked {
				wantPhrase = fmt.Sprintf("Lines locked Wed Dec 16, 10:00 PM PT; every pick in week %d is graded against the Locked Line.", tt.week)
			}
			if !strings.Contains(summary, wantPhrase) {
				t.Errorf("summary %q should say %q", summary, wantPhrase)
			}
		})
	}
}

func TestWeekToolsRefuseAWeekOutsideTheCurrentSeason(t *testing.T) {
	for _, tool := range []string{"list_games", "get_my_picks", "get_club_picks"} {
		for _, week := range []int{15, 25, -1} {
			t.Run(fmt.Sprintf("%s week %d", tool, week), func(t *testing.T) {
				session := connect(t, newFakeClub(week16Games()), pt(17, 9, 0))

				res := callToolRaw(t, session, tool, map[string]any{"week": week})

				if !res.IsError {
					t.Fatalf("want a tool error for week %d, got %v", week, res.StructuredContent)
				}
				text := textOf(res)
				for _, phrase := range []string{fmt.Sprintf("week %d", week), "2026 season", "weeks 16-17"} {
					if !strings.Contains(text, phrase) {
						t.Errorf("error %q should mention %q", text, phrase)
					}
				}
			})
		}
	}
}

// The wire contract of get_my_picks, as an agent decodes it.
type myPicksOut struct {
	Season   int            `json:"season"`
	Week     int            `json:"week"`
	Points   int            `json:"points"`
	GameDays []myGameDayOut `json:"game_days"`
}

type myGameDayOut struct {
	Date         string    `json:"date"`
	FirstKickoff string    `json:"first_kickoff"`
	Picks        []pickOut `json:"picks"`
	DailyParlay  struct {
		Status string `json:"status"`
		Points int    `json:"points"`
	} `json:"daily_parlay"`
}

func TestGetMyPicksGroupsPicksByGameDayWithDailyParlays(t *testing.T) {
	games := week16Games()
	games[0].State, games[0].AwayScore, games[0].HomeScore = models.GameStateCompleted, 27, 20 // LAR @ SEA
	games[1].State, games[1].AwayScore, games[1].HomeScore = models.GameStateCompleted, 17, 24 // DET @ GB
	club := newFakeClub(games)
	club.addPick(memberID, 16, thuLARatSEA, overID, models.PickResultWin)         // over
	club.addPick(memberID, 16, thuLARatSEA, team("LAR"), models.PickResultWin)    // LAR spread
	club.addPick(memberID, 16, satBUFatNE, team("BUF"), models.PickResultPending) // BUF spread
	club.addPick(memberID, 16, satDETatGB, team("DET"), models.PickResultLoss)    // DET spread
	club.addPick(memberID+1, 16, satDETatGB, team("GB"), models.PickResultWin)    // someone else
	club.addPick(memberID, 17, friDALatPHI, team("PHI"), models.PickResultPending)
	session := connect(t, club, pt(19, 16, 0))

	var out myPicksOut
	summary := callTool(t, session, "get_my_picks", nil, &out)

	if out.Season != season || out.Week != 16 || out.Points != 2 {
		t.Fatalf("want season %d week 16 with 2 points, got season %d week %d points %d", season, out.Season, out.Week, out.Points)
	}
	if len(out.GameDays) != 2 {
		t.Fatalf("want Thursday and Saturday Game Days, got %+v", out.GameDays)
	}
	thu, sat := out.GameDays[0], out.GameDays[1]
	if thu.Date != "2026-12-17" || thu.FirstKickoff != "2026-12-17T17:15:00-08:00" {
		t.Errorf("first Game Day = %s at %s, want 2026-12-17 at 17:15 PT", thu.Date, thu.FirstKickoff)
	}
	wantThu := []pickOut{
		{GameID: thuLARatSEA, Matchup: "LAR @ SEA", PickType: "spread", Side: "LAR", Result: "win", GameState: "completed"},
		{GameID: thuLARatSEA, Matchup: "LAR @ SEA", PickType: "over_under", Side: "over", Result: "win", GameState: "completed"},
	}
	if !slices.Equal(thu.Picks, wantThu) {
		t.Errorf("Thursday picks = %+v, want %+v", thu.Picks, wantThu)
	}
	if thu.DailyParlay.Status != "won" || thu.DailyParlay.Points != 2 {
		t.Errorf("Thursday Daily Parlay = %+v, want won with 2 points", thu.DailyParlay)
	}
	if sat.Date != "2026-12-19" {
		t.Errorf("second Game Day = %s, want 2026-12-19", sat.Date)
	}
	wantSat := []pickOut{
		{GameID: satDETatGB, Matchup: "DET @ GB", PickType: "spread", Side: "DET", Result: "loss", GameState: "completed"},
		{GameID: satBUFatNE, Matchup: "BUF @ NE", PickType: "spread", Side: "BUF", Result: "pending", GameState: "scheduled"},
	}
	if !slices.Equal(sat.Picks, wantSat) {
		t.Errorf("Saturday picks = %+v, want %+v in kickoff order", sat.Picks, wantSat)
	}
	if sat.DailyParlay.Status != "lost" || sat.DailyParlay.Points != 0 {
		t.Errorf("Saturday Daily Parlay = %+v, want lost with 0 points", sat.DailyParlay)
	}
	for _, phrase := range []string{"Week 16", "4 picks", "2 points", "won", "lost"} {
		if !strings.Contains(summary, phrase) {
			t.Errorf("summary %q should mention %q", summary, phrase)
		}
	}
}

func TestGetMyPicksForAnExplicitWeek(t *testing.T) {
	club := newFakeClub(week16Games())
	club.addPick(memberID, 16, satDETatGB, team("DET"), models.PickResultPending)
	club.addPick(memberID, 17, friDALatPHI, team("PHI"), models.PickResultPending)
	session := connect(t, club, pt(17, 9, 0))

	var out myPicksOut
	callTool(t, session, "get_my_picks", map[string]any{"week": 17}, &out)

	if out.Week != 17 || len(out.GameDays) != 1 || out.GameDays[0].Date != "2026-12-25" {
		t.Fatalf("want week 17's Christmas Game Day, got %+v", out)
	}
	picks := out.GameDays[0].Picks
	if len(picks) != 1 || picks[0].Side != "PHI" || picks[0].PickType != "spread" {
		t.Errorf("want only the PHI Spread Pick, got %+v", picks)
	}
	if got := out.GameDays[0].DailyParlay.Status; got != "not_eligible" {
		t.Errorf("one pick should leave the Daily Parlay not_eligible, got %s", got)
	}
}

func TestGetMyPicksListsEveryGameDayEvenWithoutPicks(t *testing.T) {
	session := connect(t, newFakeClub(week16Games()), pt(17, 9, 0))

	var out myPicksOut
	summary := callTool(t, session, "get_my_picks", nil, &out)

	if out.Week != 16 || out.Points != 0 || len(out.GameDays) != 2 {
		t.Fatalf("want week 16's two Game Days and no points, got %+v", out)
	}
	for _, day := range out.GameDays {
		if day.Picks == nil || len(day.Picks) != 0 || day.DailyParlay.Status != "not_eligible" {
			t.Errorf("Game Day %s = %+v, want an empty pick list and not_eligible", day.Date, day)
		}
	}
	if !strings.Contains(summary, "0 picks") {
		t.Errorf("summary %q should say there are 0 picks", summary)
	}
}

func TestWeekToolsAreReadOnlyWithOutputSchemasAndSummaries(t *testing.T) {
	wantFields := map[string][]string{
		"list_games":     {"season", "week", "line_locked", "line_locks_at", "games"},
		"get_my_picks":   {"season", "week", "points", "game_days"},
		"get_club_picks": {"season", "week", "members"},
	}
	session := connect(t, newFakeClub(week16Games()), pt(17, 9, 0))

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	listed := map[string]*mcp.Tool{}
	for _, tool := range tools.Tools {
		listed[tool.Name] = tool
	}
	for name, fields := range wantFields {
		tool := listed[name]
		if tool == nil {
			t.Errorf("%s is not listed", name)
			continue
		}
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s should be annotated read-only, got %+v", name, tool.Annotations)
		}
		schema, _ := tool.OutputSchema.(map[string]any)
		props, _ := schema["properties"].(map[string]any)
		for _, field := range fields {
			if _, ok := props[field]; !ok {
				t.Errorf("%s output schema should declare %q, got %v", name, field, tool.OutputSchema)
			}
		}
		inputProps, _ := tool.InputSchema.(map[string]any)["properties"].(map[string]any)
		if _, ok := inputProps["week"]; !ok {
			t.Errorf("%s should take an optional week, got %v", name, tool.InputSchema)
		}
		if required, _ := tool.InputSchema.(map[string]any)["required"].([]any); len(required) != 0 {
			t.Errorf("%s week should be optional, got required %v", name, required)
		}

		res := callToolRaw(t, session, name, nil)
		if res.IsError || strings.TrimSpace(textOf(res)) == "" {
			t.Errorf("%s should always include a text summary, got %+v", name, res.Content)
		}
	}
}

func TestListGamesRefusesADefaultWeekWithNoGames(t *testing.T) {
	// The schedule index is built at boot; if the week it names has no games in
	// the club data now, the tools say so rather than answering with no lock time.
	club := newFakeClub(week16Games())
	session := connect(t, club, pt(17, 9, 0))
	club.games = club.games[3:] // only week 17 remains

	res := callToolRaw(t, session, "list_games", nil)

	if !res.IsError || !strings.Contains(textOf(res), "week 16") {
		t.Errorf("want a tool error naming week 16, got %v %v", res.StructuredContent, textOf(res))
	}
}
