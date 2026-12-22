package mcpserver_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"nfl-app-go/mcpserver"
	"nfl-app-go/models"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// These tests sit at Seam 1: an in-memory MCP client calls tools exactly as an
// agent would, against a fake club data port with a fixed "now" in Pacific time.

const (
	season   = 2026
	memberID = 7
)

var pacific = mustLoad("America/Los_Angeles")

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// pt builds a Pacific wall-clock time in December 2026.
func pt(day, hour, minute int) time.Time {
	return time.Date(2026, time.December, day, hour, minute, 0, 0, pacific)
}

// Week 16 of the 2026 fixture schedule. Thursday Dec 17 has one late kickoff
// (01:15 UTC on Dec 18), Friday Dec 18 has none, Saturday Dec 19 has two.
// Week 17's Christmas game sits on Friday Dec 25.
const (
	thuLARatSEA = 501
	satDETatGB  = 502
	satBUFatNE  = 503
	friDALatPHI = 601
)

func week16Games() []models.Game {
	return []models.Game{
		{ID: thuLARatSEA, Season: season, Week: 16, Away: "LAR", Home: "SEA", Date: pt(17, 17, 15), State: models.GameStateScheduled, Odds: &models.Odds{Spread: -3.5, OU: 44.5}},
		{ID: satDETatGB, Season: season, Week: 16, Away: "DET", Home: "GB", Date: pt(19, 13, 30), State: models.GameStateScheduled, Odds: &models.Odds{Spread: 2.5, OU: 48}},
		{ID: satBUFatNE, Season: season, Week: 16, Away: "BUF", Home: "NE", Date: pt(19, 17, 15), State: models.GameStateScheduled, Odds: &models.Odds{Spread: 6, OU: 41.5}},
		{ID: friDALatPHI, Season: season, Week: 17, Away: "DAL", Home: "PHI", Date: pt(25, 13, 30), State: models.GameStateScheduled},
	}
}

// team names a team's ESPN team ID, the ID a stored Spread Pick carries.
func team(abbr string) int {
	id, ok := models.ESPNTeamID(abbr)
	if !ok {
		panic("unknown team " + abbr)
	}
	return id
}

// The stored team IDs of an Over/Under Pick.
var (
	overID  = overUnderID("over")
	underID = overUnderID("under")
)

func overUnderID(side string) int {
	id, ok := models.OverUnderLegacyTeamID(side)
	if !ok {
		panic("unknown over/under side " + side)
	}
	return id
}

// pick builds a stored pick as both seams seed it: its type decoded from the
// team ID as the app does, and no source, like a pick stored before sources
// were recorded.
func pick(gameID, teamID int, result models.PickResult) models.Pick {
	return models.Pick{GameID: gameID, TeamID: teamID, PickType: models.DeterminePickTypeFromLegacyTeamID(teamID), Result: result}
}

// fakeClub is the club data port, seeded in memory.
type fakeClub struct {
	games  []models.Game
	picks  map[[2]int][]models.Pick // (memberID, week) -> picks
	names  map[int]string           // memberID -> name
	hidden map[int]bool             // games whose picks are hidden from other members
	scores map[int]map[int]int      // memberID -> week -> points in the parlay scorer

	kickOffOnWrite int // a game that kicks off just before the next write lands; 0 for none
}

func newFakeClub(games []models.Game) *fakeClub {
	return &fakeClub{
		games:  games,
		picks:  map[[2]int][]models.Pick{},
		names:  map[int]string{},
		hidden: map[int]bool{},
		scores: map[int]map[int]int{},
	}
}

// addMember names a club member.
func (f *fakeClub) addMember(member int, name string) { f.names[member] = name }

// hide keeps members' picks on a game from everyone else, as before its Reveal Time.
func (f *fakeClub) hide(gameID int) { f.hidden[gameID] = true }

// score records a member's points for a week in the fake parlay scorer.
func (f *fakeClub) score(member, week, points int) {
	if f.scores[member] == nil {
		f.scores[member] = map[int]int{}
	}
	f.scores[member][week] = points
}

func (f *fakeClub) addPick(member, week, gameID, teamID int, result models.PickResult) {
	key := [2]int{member, week}
	f.picks[key] = append(f.picks[key], pick(gameID, teamID, result))
}

func (f *fakeClub) SeasonGames(_ context.Context, s int) ([]models.Game, error) {
	var out []models.Game
	for _, g := range f.games {
		if g.Season == s {
			out = append(out, g)
		}
	}
	return out, nil
}

func (f *fakeClub) MemberPicks(_ context.Context, member, s, week int) ([]models.Pick, error) {
	if s != season {
		return nil, nil
	}
	return f.picks[[2]int{member, week}], nil
}

// VisiblePicks withholds every member's picks on a hidden game, except the
// viewer's own, as on the site.
func (f *fakeClub) VisiblePicks(_ context.Context, s, week, viewerID int) ([]mcpserver.MemberPicks, error) {
	if s != season {
		return nil, nil
	}
	var out []mcpserver.MemberPicks
	for key, picks := range f.picks {
		member, pickWeek := key[0], key[1]
		if pickWeek != week {
			continue
		}
		entry := mcpserver.MemberPicks{MemberID: member, Name: f.names[member]}
		for _, p := range picks {
			if f.hidden[p.GameID] && member != viewerID {
				entry.Hidden++
				continue
			}
			entry.Picks = append(entry.Picks, p)
		}
		out = append(out, entry)
	}
	return out, nil
}

func (f *fakeClub) SeasonScores(_ context.Context, s int) ([]mcpserver.MemberScores, error) {
	if s != season {
		return nil, nil
	}
	var out []mcpserver.MemberScores
	for member, name := range f.names {
		out = append(out, mcpserver.MemberScores{MemberID: member, Name: name, WeekPoints: f.scores[member]})
	}
	return out, nil
}

// connect starts the MCP server for club member memberID and returns a connected client.
func connect(t *testing.T, club mcpserver.ClubData, now time.Time) *mcp.ClientSession {
	t.Helper()
	return connectAs(t, club, memberID, now)
}

// connectAs is connect for any club member.
func connectAs(t *testing.T, club mcpserver.ClubData, member int, now time.Time) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	if fake, ok := club.(*fakeClub); ok {
		// main indexes the season's schedule at boot; week defaults come from it.
		// The index is process-global, so tests in this package must not call t.Parallel.
		models.RegisterSchedule(season, fake.games)
	}
	server := mcpserver.NewServer(mcpserver.Options{
		Club:     club,
		Season:   season,
		MemberID: member,
		Now:      func() time.Time { return now },
	})
	serverT, clientT := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverT, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })

	client := mcp.NewClient(&mcp.Implementation{Name: "test-agent", Version: "v0"}, nil)
	session, err := client.Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// The wire contract of get_today, as an agent decodes it.
type todayOut struct {
	Today       string      `json:"today"`
	HasGames    bool        `json:"has_games"`
	GameDay     *gameDayOut `json:"game_day"`
	NextGameDay *gameDayOut `json:"next_game_day"`
}

type gameDayOut struct {
	Date           string    `json:"date"`
	Week           int       `json:"week"`
	FirstKickoff   string    `json:"first_kickoff"`
	LineLocked     bool      `json:"line_locked"`
	LineLocksAt    string    `json:"line_locks_at"`
	Games          []gameOut `json:"games"`
	MyPicks        []pickOut `json:"my_picks"`
	UnstartedGames int       `json:"unstarted_games"`
	DailyParlay    struct {
		Status string `json:"status"`
		Points int    `json:"points"`
	} `json:"daily_parlay"`
	PickAlert alertOut `json:"pick_alert"`
}

type gameOut struct {
	GameID     int      `json:"game_id"`
	Matchup    string   `json:"matchup"`
	Kickoff    string   `json:"kickoff"`
	HomeSpread *float64 `json:"home_spread"`
	Spread     string   `json:"spread"`
	Total      *float64 `json:"total"`
	State      string   `json:"state"`
	Score      *struct {
		Away int `json:"away"`
		Home int `json:"home"`
	} `json:"score"`
}

type pickOut struct {
	GameID    int    `json:"game_id"`
	Matchup   string `json:"matchup"`
	PickType  string `json:"pick_type"`
	Side      string `json:"side"`
	Result    string `json:"result"`
	GameState string `json:"game_state"`
}

type alertOut struct {
	Active         bool `json:"active"`
	PicksMade      int  `json:"picks_made"`
	PicksNeeded    int  `json:"picks_needed"`
	UnstartedGames int  `json:"unstarted_games"`
}

// callToday calls get_today and returns the decoded structured content and the text summary.
func callToday(t *testing.T, session *mcp.ClientSession) (todayOut, string) {
	t.Helper()
	var out todayOut
	summary := callTool(t, session, "get_today", nil, &out)
	return out, summary
}

func textOf(res *mcp.CallToolResult) string {
	var parts []string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			parts = append(parts, tc.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func TestGetTodayRaisesPickAlertWhenMemberHasNoPicksAndGamesRemain(t *testing.T) {
	session := connect(t, newFakeClub(week16Games()), pt(17, 9, 0))

	out, summary := callToday(t, session)

	if out.Today != "2026-12-17" || !out.HasGames || out.GameDay == nil {
		t.Fatalf("want today 2026-12-17 with games, got %+v", out)
	}
	day := out.GameDay
	if len(day.Games) != 1 || day.Games[0].Matchup != "LAR @ SEA" {
		t.Fatalf("want only LAR @ SEA today, got %+v", day.Games)
	}
	want := alertOut{Active: true, PicksMade: 0, PicksNeeded: 2, UnstartedGames: 1}
	if day.PickAlert != want {
		t.Errorf("pick alert = %+v, want %+v", day.PickAlert, want)
	}
	if !strings.Contains(summary, "Pick Alert") {
		t.Errorf("summary should mention the Pick Alert, got %q", summary)
	}
}

func TestGetTodayTwoPicksOnOneGameSatisfyThePickAlert(t *testing.T) {
	club := newFakeClub(week16Games())
	club.addPick(memberID, 16, thuLARatSEA, overID, models.PickResultPending)      // over
	club.addPick(memberID, 16, thuLARatSEA, team("LAR"), models.PickResultPending) // LAR spread
	club.addPick(memberID+1, 16, thuLARatSEA, team("SEA"), models.PickResultPending)
	session := connect(t, club, pt(17, 9, 0))

	out, summary := callToday(t, session)

	day := out.GameDay
	want := alertOut{Active: false, PicksMade: 2, PicksNeeded: 0, UnstartedGames: 1}
	if day.PickAlert != want {
		t.Errorf("pick alert = %+v, want %+v", day.PickAlert, want)
	}
	wantPicks := []pickOut{
		{GameID: thuLARatSEA, Matchup: "LAR @ SEA", PickType: "spread", Side: "LAR", Result: "pending", GameState: "scheduled"},
		{GameID: thuLARatSEA, Matchup: "LAR @ SEA", PickType: "over_under", Side: "over", Result: "pending", GameState: "scheduled"},
	}
	if len(day.MyPicks) != len(wantPicks) {
		t.Fatalf("my picks = %+v, want %+v", day.MyPicks, wantPicks)
	}
	for i := range wantPicks {
		if day.MyPicks[i] != wantPicks[i] {
			t.Errorf("pick %d = %+v, want %+v", i, day.MyPicks[i], wantPicks[i])
		}
	}
	if strings.Contains(summary, "Pick Alert") {
		t.Errorf("summary should not raise a Pick Alert, got %q", summary)
	}
}

func TestGetTodayRaisesNoPickAlertOnceEveryGameHasKickedOff(t *testing.T) {
	games := week16Games()
	games[1].State, games[1].AwayScore, games[1].HomeScore = models.GameStateCompleted, 27, 20 // DET @ GB
	games[2].State, games[2].AwayScore, games[2].HomeScore = models.GameStateInPlay, 7, 3      // BUF @ NE
	club := newFakeClub(games)
	club.addPick(memberID, 16, satDETatGB, team("DET"), models.PickResultWin)
	session := connect(t, club, pt(19, 18, 0))

	out, summary := callToday(t, session)

	day := out.GameDay
	if day == nil || day.Date != "2026-12-19" {
		t.Fatalf("want Saturday's Game Day, got %+v", out)
	}
	want := alertOut{Active: false, PicksMade: 1, PicksNeeded: 1, UnstartedGames: 0}
	if day.PickAlert != want {
		t.Errorf("pick alert = %+v, want %+v", day.PickAlert, want)
	}
	if day.UnstartedGames != 0 {
		t.Errorf("unstarted games = %d, want 0", day.UnstartedGames)
	}
	if day.DailyParlay.Status != "not_eligible" || day.DailyParlay.Points != 0 {
		t.Errorf("daily parlay = %+v, want not_eligible with 0 points", day.DailyParlay)
	}
	final := day.Games[0]
	if final.Matchup != "DET @ GB" || final.State != "completed" || final.Score == nil || final.Score.Away != 27 || final.Score.Home != 20 {
		t.Errorf("want DET @ GB final 27-20, got %+v", final)
	}
	if strings.Contains(summary, "Pick Alert") {
		t.Errorf("summary should not raise a Pick Alert, got %q", summary)
	}
}

func TestGetTodayLeavesScoreOutBeforeKickoff(t *testing.T) {
	session := connect(t, newFakeClub(week16Games()), pt(17, 9, 0))

	out, _ := callToday(t, session)

	g := out.GameDay.Games[0]
	if g.Score != nil {
		t.Errorf("scheduled game should have no score, got %+v", g.Score)
	}
	if g.Kickoff != "2026-12-17T17:15:00-08:00" {
		t.Errorf("kickoff = %q, want the Pacific time 2026-12-17T17:15:00-08:00", g.Kickoff)
	}
	if g.HomeSpread == nil || *g.HomeSpread != -3.5 || g.Spread != "SEA -3.5" || g.Total == nil || *g.Total != 44.5 {
		t.Errorf("want SEA -3.5 with total 44.5, got spread %v %q total %v", g.HomeSpread, g.Spread, g.Total)
	}
}

func TestGetTodayReportsDailyParlayStatusAndPoints(t *testing.T) {
	const (
		win     = models.PickResultWin
		loss    = models.PickResultLoss
		push    = models.PickResultPush
		void    = models.PickResultVoid
		pending = models.PickResultPending
	)
	tests := []struct {
		name       string
		results    [3]models.PickResult // DET spread, BUF spread, BUF@NE over
		wantStatus string
		wantPoints int
	}{
		{"all three win", [3]models.PickResult{win, win, win}, "won", 3},
		{"a push neither scores nor fails", [3]models.PickResult{win, push, win}, "won", 2},
		{"any loss zeroes the day even with picks pending", [3]models.PickResult{loss, pending, pending}, "lost", 0},
		{"a pending pick holds the day", [3]models.PickResult{win, win, pending}, "pending", 0},
		{"every pick pushed", [3]models.PickResult{push, push, push}, "push", 0},
		{"a void pick scores like a push", [3]models.PickResult{win, void, void}, "won", 1},
		{"a void pick does not rescue a loss", [3]models.PickResult{void, void, loss}, "lost", 0},
		{"every pick pushed or void", [3]models.PickResult{push, void, void}, "push", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			club := newFakeClub(week16Games())
			club.addPick(memberID, 16, satDETatGB, team("DET"), tt.results[0])
			club.addPick(memberID, 16, satBUFatNE, team("BUF"), tt.results[1])
			club.addPick(memberID, 16, satBUFatNE, overID, tt.results[2])
			session := connect(t, club, pt(19, 22, 0))

			out, _ := callToday(t, session)

			got := out.GameDay.DailyParlay
			if got.Status != tt.wantStatus || got.Points != tt.wantPoints {
				t.Errorf("daily parlay = %+v, want %s with %d points", got, tt.wantStatus, tt.wantPoints)
			}
		})
	}
}

func TestGetTodayOnADayWithNoGamesDescribesTheNextGameDay(t *testing.T) {
	club := newFakeClub(week16Games())
	club.addPick(memberID, 16, satBUFatNE, team("NE"), models.PickResultPending) // NE spread
	session := connect(t, club, pt(18, 9, 0))                                    // Friday: no games

	out, summary := callToday(t, session)

	if out.Today != "2026-12-18" || out.HasGames || out.GameDay != nil {
		t.Fatalf("want Friday 2026-12-18 with no games, got %+v", out)
	}
	next := out.NextGameDay
	if next == nil {
		t.Fatalf("want a next_game_day block, got none")
	}
	if next.Date != "2026-12-19" || next.Week != 16 || next.FirstKickoff != "2026-12-19T13:30:00-08:00" {
		t.Errorf("next game day = %s week %d first kickoff %s, want 2026-12-19 week 16 at 13:30 PT", next.Date, next.Week, next.FirstKickoff)
	}
	if len(next.Games) != 2 || next.Games[0].Matchup != "DET @ GB" || next.Games[1].Matchup != "BUF @ NE" {
		t.Errorf("next game day games = %+v, want DET @ GB then BUF @ NE", next.Games)
	}
	if len(next.MyPicks) != 1 || next.MyPicks[0].Side != "NE" {
		t.Errorf("next game day picks = %+v, want the NE Spread Pick", next.MyPicks)
	}
	want := alertOut{Active: true, PicksMade: 1, PicksNeeded: 1, UnstartedGames: 2}
	if next.PickAlert != want {
		t.Errorf("would-be pick alert = %+v, want %+v", next.PickAlert, want)
	}
	for _, phrase := range []string{"No games today", "2026-12-19", "1:30 PM PT"} {
		if !strings.Contains(summary, phrase) {
			t.Errorf("summary %q should mention %q", summary, phrase)
		}
	}
}

func TestGetTodayAfterTheLastGameDayHasNoNextGameDay(t *testing.T) {
	session := connect(t, newFakeClub(week16Games()), pt(28, 9, 0))

	out, summary := callToday(t, session)

	if out.HasGames || out.GameDay != nil || out.NextGameDay != nil {
		t.Errorf("want no games and no next Game Day after the season, got %+v", out)
	}
	if !strings.Contains(summary, "No games today") {
		t.Errorf("summary %q should say there are no games today", summary)
	}
}

func TestGetTodayUsesThePacificDate(t *testing.T) {
	// LAR @ SEA kicks off Thursday 5:15 PM PT, which is already Friday in UTC.
	tests := []struct {
		name         string
		now          time.Time
		wantToday    string
		wantHasGames bool
	}{
		{"Thursday afternoon PT is already Friday UTC", time.Date(2026, time.December, 18, 0, 30, 0, 0, time.UTC), "2026-12-17", true},
		{"Thursday 11:59 PM PT still counts Thursday's game", pt(17, 23, 59), "2026-12-17", true},
		{"Friday PT does not inherit the late Thursday kickoff", pt(18, 0, 1), "2026-12-18", false},
		{"Friday morning UTC is still Thursday PT", time.Date(2026, time.December, 18, 7, 0, 0, 0, time.UTC), "2026-12-17", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			session := connect(t, newFakeClub(week16Games()), tt.now)

			out, _ := callToday(t, session)

			if out.Today != tt.wantToday || out.HasGames != tt.wantHasGames {
				t.Errorf("today = %s has_games = %t, want %s %t", out.Today, out.HasGames, tt.wantToday, tt.wantHasGames)
			}
			if tt.wantHasGames && (len(out.GameDay.Games) != 1 || out.GameDay.Games[0].GameID != thuLARatSEA) {
				t.Errorf("want only LAR @ SEA, got %+v", out.GameDay.Games)
			}
		})
	}
}

func TestGetTodayIsReadOnlyWithAnOutputSchema(t *testing.T) {
	session := connect(t, newFakeClub(week16Games()), pt(17, 9, 0))

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	var tool *mcp.Tool
	for _, candidate := range tools.Tools {
		if candidate.Name == "get_today" {
			tool = candidate
		}
	}
	if tool == nil {
		t.Fatalf("get_today is not listed")
	}
	if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
		t.Errorf("get_today should be annotated read-only, got %+v", tool.Annotations)
	}
	schema, _ := tool.OutputSchema.(map[string]any)
	props, _ := schema["properties"].(map[string]any)
	for _, field := range []string{"today", "has_games", "game_day", "next_game_day"} {
		if _, ok := props[field]; !ok {
			t.Errorf("output schema should declare %q, got %v", field, tool.OutputSchema)
		}
	}
	for _, block := range []string{"game_day", "next_game_day"} {
		gameDay, _ := props[block].(map[string]any)
		dayProps, _ := gameDay["properties"].(map[string]any)
		for _, field := range []string{"line_locked", "line_locks_at"} {
			if _, ok := dayProps[field]; !ok {
				t.Errorf("output schema should declare %s.%s, got %v", block, field, gameDay)
			}
		}
	}
	for _, phrase := range []string{"line_locked", "line_locks_at", "Locked Line"} {
		if !strings.Contains(tool.Description, phrase) {
			t.Errorf("get_today's description should mention %q, got %q", phrase, tool.Description)
		}
	}
}

func TestServerInstructionsExplainTheClubRules(t *testing.T) {
	session := connect(t, newFakeClub(week16Games()), pt(17, 9, 0))

	instructions := strings.ToLower(session.InitializeResult().Instructions)

	for _, rule := range []string{
		"daily parlay",
		"pacific",
		"at least two picks",
		"push",
		"spread pick and an over/under pick",
		"kickoff",
		"locked line",
		"making a pick does not lock",
		"wednesday 10 pm pt",
	} {
		if !strings.Contains(instructions, rule) {
			t.Errorf("server instructions should cover %q", rule)
		}
	}
}

func TestGetTodayDecodesPickTypeFromTheStoredTeamID(t *testing.T) {
	club := newFakeClub(week16Games())
	key := [2]int{memberID, 16}
	// The team ID is the storage format; pick_type is derived from it and could drift.
	club.picks[key] = append(club.picks[key],
		models.Pick{GameID: thuLARatSEA, TeamID: underID, Result: models.PickResultPending},
		models.Pick{GameID: thuLARatSEA, TeamID: team("SEA"), Result: models.PickResultPending},
	)
	session := connect(t, club, pt(17, 9, 0))

	out, _ := callToday(t, session)

	picks := out.GameDay.MyPicks
	if len(picks) != 2 ||
		picks[0].PickType != "spread" || picks[0].Side != "SEA" ||
		picks[1].PickType != "over_under" || picks[1].Side != "under" {
		t.Errorf("want the SEA Spread Pick then the under, got %+v", picks)
	}
}

func TestGetTodayDoesNotCountAPostponedGameAsUnstarted(t *testing.T) {
	games := week16Games()
	games[1].State = models.GameStatePostponed                                            // DET @ GB
	games[2].State, games[2].AwayScore, games[2].HomeScore = models.GameStateInPlay, 0, 7 // BUF @ NE
	session := connect(t, newFakeClub(games), pt(19, 18, 0))

	out, _ := callToday(t, session)

	want := alertOut{Active: false, PicksMade: 0, PicksNeeded: 2, UnstartedGames: 0}
	if out.GameDay.PickAlert != want {
		t.Errorf("pick alert = %+v, want %+v", out.GameDay.PickAlert, want)
	}
}

// A cancelled game reads as cancelled, and the member's picks on it as void.
func TestGetTodayReportsACancelledGameAndItsVoidPicks(t *testing.T) {
	games := week16Games()
	games[2].State = models.GameStateCancelled // BUF @ NE
	club := newFakeClub(games)
	club.addPick(memberID, 16, satBUFatNE, team("BUF"), models.PickResultVoid)
	session := connect(t, club, pt(19, 22, 0))

	out, _ := callToday(t, session)

	for _, g := range out.GameDay.Games {
		if g.GameID == satBUFatNE && g.State != "cancelled" {
			t.Errorf("BUF @ NE state = %q, want cancelled", g.State)
		}
	}
	if len(out.GameDay.MyPicks) != 1 || out.GameDay.MyPicks[0].Result != "void" {
		t.Errorf("my picks = %+v, want the BUF pick with result void", out.GameDay.MyPicks)
	}
}

func TestGetTodayReportsTheLockedLineOfTodaysWeek(t *testing.T) {
	// Week 16 opens Thursday Dec 17, so its lines locked Wednesday Dec 16 at 10 PM PT,
	// before any of its Game Days begin.
	session := connect(t, newFakeClub(week16Games()), pt(19, 9, 0))

	out, summary := callToday(t, session)

	day := out.GameDay
	if day == nil || day.Date != "2026-12-19" {
		t.Fatalf("want Saturday's Game Day, got %+v", out)
	}
	if !day.LineLocked || day.LineLocksAt != "2026-12-16T22:00:00-08:00" {
		t.Errorf("line_locked %t line_locks_at %q, want true 2026-12-16T22:00:00-08:00", day.LineLocked, day.LineLocksAt)
	}
	if want := "Lines locked Wed Dec 16, 10:00 PM PT; every pick in week 16 is graded against the Locked Line."; !strings.Contains(summary, want) {
		t.Errorf("summary %q should say %q", summary, want)
	}
}

func TestGetTodayReportsTheLockedLineOfTheNextGameDaysWeek(t *testing.T) {
	// Week 16 opens Thursday Dec 17 and locks Wednesday Dec 16 at 10 PM PT.
	// Week 17 opens Friday Dec 25 and locks Wednesday Dec 23 at 10 PM PT.
	const (
		openPhrase   = "Lines lock "
		lockedPhrase = "Lines locked "
	)
	tests := []struct {
		name       string
		now        time.Time
		wantDate   string
		wantLocked bool
		wantLockAt string
		wantText   string
	}{
		{"Wednesday evening before the lock", pt(16, 21, 59), "2026-12-17", false, "2026-12-16T22:00:00-08:00",
			"Lines lock Wed Dec 16, 10:00 PM PT; until then spreads and totals can still move."},
		{"Wednesday night after the lock", pt(16, 23, 17), "2026-12-17", true, "2026-12-16T22:00:00-08:00",
			"Lines locked Wed Dec 16, 10:00 PM PT; every pick in week 16 is graded against the Locked Line."},
		{"a Tuesday outlook into a week that has not locked, after the last one has", pt(22, 9, 0), "2026-12-25", false, "2026-12-23T22:00:00-08:00",
			"Lines lock Wed Dec 23, 10:00 PM PT; until then spreads and totals can still move."},
		{"the day before the next Game Day, its week locked", pt(24, 9, 0), "2026-12-25", true, "2026-12-23T22:00:00-08:00",
			"Lines locked Wed Dec 23, 10:00 PM PT; every pick in week 17 is graded against the Locked Line."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			session := connect(t, newFakeClub(week16Games()), tt.now)

			out, summary := callToday(t, session)

			next := out.NextGameDay
			if out.HasGames || next == nil || next.Date != tt.wantDate {
				t.Fatalf("want no games today and a next Game Day on %s, got %+v", tt.wantDate, out)
			}
			if next.LineLocked != tt.wantLocked || next.LineLocksAt != tt.wantLockAt {
				t.Errorf("line_locked %t line_locks_at %q, want %t %q", next.LineLocked, next.LineLocksAt, tt.wantLocked, tt.wantLockAt)
			}
			if !strings.Contains(summary, tt.wantText) {
				t.Errorf("summary %q should say %q", summary, tt.wantText)
			}
			wrong := lockedPhrase
			if tt.wantLocked {
				wrong = openPhrase
			}
			if strings.Contains(summary, wrong) {
				t.Errorf("summary %q should not say %q", summary, wrong)
			}
		})
	}
}

func TestGetTodayLocksAWednesdayOpenersLinesBeforeItsGameDayBegins(t *testing.T) {
	// Week 18 opens Wednesday Dec 30, so its lines lock Tuesday Dec 29 at 11:59 PM PT,
	// not Wednesday 10 PM, which would land after the game.
	const wedNYGatWAS = 801
	games := append(week16Games(), models.Game{
		ID: wedNYGatWAS, Season: season, Week: 18, Away: "NYG", Home: "WAS", Date: pt(30, 17, 15),
		State: models.GameStateScheduled, Odds: &models.Odds{Spread: -1.5, OU: 40.5},
	})
	const lockAt = "2026-12-29T23:59:59-08:00"

	t.Run("the night before, it has not locked", func(t *testing.T) {
		session := connect(t, newFakeClub(games), pt(29, 23, 59))

		out, summary := callToday(t, session)

		next := out.NextGameDay
		if next == nil || next.Week != 18 || next.LineLocked || next.LineLocksAt != lockAt {
			t.Fatalf("want week 18 next, open until %s, got %+v", lockAt, next)
		}
		if want := "Lines lock Tue Dec 29, 11:59 PM PT"; !strings.Contains(summary, want) {
			t.Errorf("summary %q should say %q", summary, want)
		}
	})
	t.Run("from the first minute of its Game Day, it has", func(t *testing.T) {
		session := connect(t, newFakeClub(games), pt(30, 0, 0))

		out, summary := callToday(t, session)

		day := out.GameDay
		if day == nil || day.Week != 18 || !day.LineLocked || day.LineLocksAt != lockAt {
			t.Fatalf("want today's week 18 Game Day locked at %s, got %+v", lockAt, day)
		}
		if want := "Lines locked Tue Dec 29, 11:59 PM PT"; !strings.Contains(summary, want) {
			t.Errorf("summary %q should say %q", summary, want)
		}
	})
}

func TestGetTodayTakesTheLockedLineFromTheWholeWeek(t *testing.T) {
	// Week 18 opens Wednesday Dec 30 and plays again Saturday Jan 2. Saturday's
	// Game Day shares the week's Tuesday lock, not the Wednesday 10 PM its own
	// games alone would give.
	games := append(week16Games(),
		models.Game{ID: 801, Season: season, Week: 18, Away: "NYG", Home: "WAS", Date: pt(30, 17, 15), State: models.GameStateScheduled},
		models.Game{ID: 802, Season: season, Week: 18, Away: "CHI", Home: "MIN", Date: time.Date(2027, time.January, 2, 13, 30, 0, 0, pacific), State: models.GameStateScheduled},
	)
	session := connect(t, newFakeClub(games), pt(31, 9, 0)) // Thursday: no games

	out, _ := callToday(t, session)

	next := out.NextGameDay
	if next == nil || next.Date != "2027-01-02" || next.LineLocksAt != "2026-12-29T23:59:59-08:00" || !next.LineLocked {
		t.Errorf("want Saturday Jan 2 locked since Tuesday Dec 29 11:59 PM PT, got %+v", next)
	}
}

func TestGetTodayKeepsAMovedGameInItsAlreadyLockedWeek(t *testing.T) {
	// A week 17 game moved to Wednesday Dec 30, after the rest of its week has
	// played, still belongs to week 17, whose lines locked Wednesday Dec 23. On
	// Tuesday Dec 29 the next Game Day is locked, though a Wednesday game alone
	// would lock at Tuesday 11:59 PM.
	games := append(week16Games(), models.Game{
		ID: 701, Season: season, Week: 17, Away: "NYJ", Home: "MIA", Date: pt(30, 17, 15), State: models.GameStateScheduled,
	})
	session := connect(t, newFakeClub(games), pt(29, 9, 0))

	out, summary := callToday(t, session)

	next := out.NextGameDay
	if next == nil || next.Date != "2026-12-30" || next.Week != 17 {
		t.Fatalf("want the moved week 17 game next, got %+v", next)
	}
	if !next.LineLocked || next.LineLocksAt != "2026-12-23T22:00:00-08:00" {
		t.Errorf("line_locked %t line_locks_at %q, want true 2026-12-23T22:00:00-08:00", next.LineLocked, next.LineLocksAt)
	}
	if want := "Lines locked Wed Dec 23, 10:00 PM PT"; !strings.Contains(summary, want) {
		t.Errorf("summary %q should say %q", summary, want)
	}
}
