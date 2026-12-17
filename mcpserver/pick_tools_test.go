package mcpserver_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"nfl-app-go/models"
)

// Seam 1 tests for the write tools, set_pick and remove_pick.

// ReplaceScheduledPicks stands in for the site's write path: the member's
// picks on the week's scheduled games become exactly picks, and picks on games
// that have kicked off stay as stored.
func (f *fakeClub) ReplaceScheduledPicks(_ context.Context, member, s, week int, picks []models.Pick) error {
	if s != season {
		return fmt.Errorf("fake club: no season %d", s)
	}
	for i := range f.games {
		if f.games[i].ID == f.kickOffOnWrite {
			f.games[i].State = models.GameStateInPlay
		}
	}
	scheduled := map[int]bool{}
	for _, g := range f.games {
		if g.Week == week && g.State == models.GameStateScheduled {
			scheduled[g.ID] = true
		}
	}
	key := [2]int{member, week}
	var kept []models.Pick
	for _, p := range f.picks[key] {
		if !scheduled[p.GameID] {
			kept = append(kept, p)
		}
	}
	for _, p := range picks {
		if scheduled[p.GameID] {
			kept = append(kept, p)
		}
	}
	f.picks[key] = kept
	return nil
}

// The wire contract of set_pick and remove_pick, as an agent decodes it.
type pickWriteOut struct {
	Action      string   `json:"action"`
	Reason      string   `json:"reason"`
	Previous    *pickOut `json:"previous"`
	Current     *pickOut `json:"current"`
	Removed     *pickOut `json:"removed"`
	Season      int      `json:"season"`
	Week        int      `json:"week"`
	LineLocked  bool     `json:"line_locked"`
	LineLocksAt string   `json:"line_locks_at"`
}

func callSetPick(t *testing.T, club *fakeClub, gameID int, pickType, side string) (pickWriteOut, string) {
	t.Helper()
	var out pickWriteOut
	summary := callTool(t, connect(t, club, pt(17, 9, 0)), "set_pick",
		map[string]any{"game_id": gameID, "pick_type": pickType, "side": side}, &out)
	return out, summary
}

// pickKey names a member's pick by game and pick type; a member holds at most one of each.
func pickKey(gameID int, pickType models.PickType) string {
	return fmt.Sprintf("%d/%s", gameID, pickType)
}

// storedPicks returns a member's stored picks for a week, keyed by game and pick type.
func storedPicks(club *fakeClub, member, week int) map[string]models.Pick {
	out := map[string]models.Pick{}
	for _, p := range club.picks[[2]int{member, week}] {
		out[pickKey(p.GameID, models.DeterminePickTypeFromLegacyTeamID(p.TeamID))] = p
	}
	return out
}

func TestSetPickCreatesASpreadPickMadeByTheAgent(t *testing.T) {
	club := newFakeClub(week16Games())

	out, summary := callSetPick(t, club, satDETatGB, "spread", "DET")

	if out.Action != "created" || out.Previous != nil {
		t.Fatalf("action %q previous %+v; want created with no previous pick", out.Action, out.Previous)
	}
	if c := out.Current; c == nil || c.GameID != satDETatGB || c.PickType != "spread" || c.Side != "DET" || c.Matchup != "DET @ GB" {
		t.Errorf("current = %+v; want the DET Spread Pick on DET @ GB", out.Current)
	}
	// Week 16 opens Thursday Dec 17, so its lines locked Wednesday Dec 16 at 10 PM PT.
	if out.Week != 16 || !out.LineLocked || out.LineLocksAt != "2026-12-16T22:00:00-08:00" {
		t.Errorf("week %d line_locked %t line_locks_at %q; want week 16, locked at 2026-12-16T22:00:00-08:00", out.Week, out.LineLocked, out.LineLocksAt)
	}
	for _, phrase := range []string{"DET @ GB Spread Pick", "DET", "Lines locked"} {
		if !strings.Contains(summary, phrase) {
			t.Errorf("summary %q should mention %q", summary, phrase)
		}
	}

	stored := storedPicks(club, memberID, 16)
	p, ok := stored[pickKey(satDETatGB, models.PickTypeSpread)]
	if len(stored) != 1 || !ok || p.TeamID != team("DET") || p.Result != models.PickResultPending {
		t.Fatalf("stored picks = %+v; want one pending DET Spread Pick", stored)
	}
	if p.MadeBy() != models.PickSourceAgent {
		t.Errorf("stored pick source = %q; want agent", p.MadeBy())
	}
}

func TestSetPickSwitchesTheExistingPickOfTheSameType(t *testing.T) {
	club := newFakeClub(week16Games())
	club.addPick(memberID, 16, satDETatGB, team("GB"), models.PickResultPending)
	club.addPick(memberID, 16, satDETatGB, overID, models.PickResultPending)

	out, summary := callSetPick(t, club, satDETatGB, "spread", "DET")

	if out.Action != "changed" || out.Previous == nil || out.Previous.Side != "GB" || out.Current == nil || out.Current.Side != "DET" {
		t.Fatalf("action %q previous %+v current %+v; want changed from GB to DET", out.Action, out.Previous, out.Current)
	}
	if want := "Changed DET @ GB Spread Pick from GB to DET"; !strings.Contains(summary, want) {
		t.Errorf("summary %q should say %q", summary, want)
	}
	stored := storedPicks(club, memberID, 16)
	if len(club.picks[[2]int{memberID, 16}]) != 2 {
		t.Fatalf("stored picks = %+v; want one Spread Pick and one Over/Under Pick", club.picks[[2]int{memberID, 16}])
	}
	if p := stored[pickKey(satDETatGB, models.PickTypeSpread)]; p.TeamID != team("DET") || p.MadeBy() != models.PickSourceAgent {
		t.Errorf("stored Spread Pick = %+v; want DET, made by the agent", p)
	}
	if p := stored[pickKey(satDETatGB, models.PickTypeOverUnder)]; p.TeamID != overID || p.MadeBy() != models.PickSourceWeb {
		t.Errorf("stored Over/Under Pick = %+v; want the untouched over, made on the site", p)
	}
}

func TestSetPickRepeatedReportsUnchangedAndWritesNothing(t *testing.T) {
	club := newFakeClub(week16Games())
	club.addPick(memberID, 16, satDETatGB, team("DET"), models.PickResultPending) // made on the site

	out, summary := callSetPick(t, club, satDETatGB, "spread", "det")

	if out.Action != "unchanged" || out.Previous == nil || out.Current == nil || *out.Previous != *out.Current || out.Current.Side != "DET" {
		t.Fatalf("action %q previous %+v current %+v; want unchanged, DET before and after", out.Action, out.Previous, out.Current)
	}
	if !strings.Contains(summary, "nothing changed") {
		t.Errorf("summary %q should say nothing changed", summary)
	}
	// A rewrite would have stamped the pick as the agent's.
	if p := storedPicks(club, memberID, 16)[pickKey(satDETatGB, models.PickTypeSpread)]; p.MadeBy() != models.PickSourceWeb {
		t.Errorf("stored pick source = %q; the site's pick should be left alone", p.MadeBy())
	}
}

func TestSetPickAddsAnOverUnderPickBesideTheSpreadPick(t *testing.T) {
	club := newFakeClub(week16Games())
	club.addPick(memberID, 16, satDETatGB, team("DET"), models.PickResultPending)

	out, summary := callSetPick(t, club, satDETatGB, "over_under", "under")

	if out.Action != "created" || out.Current == nil || out.Current.PickType != "over_under" || out.Current.Side != "under" {
		t.Fatalf("action %q current %+v; want a created under", out.Action, out.Current)
	}
	if !strings.Contains(summary, "DET @ GB Over/Under Pick") {
		t.Errorf("summary %q should name the DET @ GB Over/Under Pick", summary)
	}
	stored := storedPicks(club, memberID, 16)
	if stored[pickKey(satDETatGB, models.PickTypeSpread)].TeamID != team("DET") || stored[pickKey(satDETatGB, models.PickTypeOverUnder)].TeamID != underID {
		t.Errorf("stored picks = %+v; want the DET Spread Pick and the under", stored)
	}
}

func TestSetPickLeavesTheRestOfTheWeekAlone(t *testing.T) {
	games := week16Games()
	games[0].State = models.GameStateCompleted // LAR @ SEA, Thursday
	club := newFakeClub(games)
	club.addPick(memberID, 16, thuLARatSEA, team("LAR"), models.PickResultWin)
	club.addPick(memberID, 16, thuLARatSEA, overID, models.PickResultLoss)
	club.addPick(memberID, 16, satBUFatNE, team("NE"), models.PickResultPending)
	club.addPick(memberID+1, 16, satDETatGB, team("GB"), models.PickResultPending)

	callSetPick(t, club, satDETatGB, "spread", "DET")

	mine := storedPicks(club, memberID, 16)
	if len(mine) != 4 ||
		mine[pickKey(thuLARatSEA, models.PickTypeSpread)].Result != models.PickResultWin ||
		mine[pickKey(thuLARatSEA, models.PickTypeOverUnder)].Result != models.PickResultLoss ||
		mine[pickKey(satBUFatNE, models.PickTypeSpread)].TeamID != team("NE") ||
		mine[pickKey(satDETatGB, models.PickTypeSpread)].TeamID != team("DET") {
		t.Errorf("member's week 16 picks = %+v; want Thursday's locked picks and the NE pick kept, plus DET", mine)
	}
	if theirs := storedPicks(club, memberID+1, 16); len(theirs) != 1 || theirs[pickKey(satDETatGB, models.PickTypeSpread)].TeamID != team("GB") {
		t.Errorf("another member's picks = %+v; want their GB pick untouched", theirs)
	}
}

func TestSetPickOnALaterWeekReportsThatWeeksLockedLine(t *testing.T) {
	club := newFakeClub(week16Games())

	out, summary := callSetPick(t, club, friDALatPHI, "spread", "PHI")

	// Week 17 opens Friday Dec 25, so its lines lock Wednesday Dec 23 at 10 PM PT.
	if out.Action != "created" || out.Week != 17 || out.LineLocked || out.LineLocksAt != "2026-12-23T22:00:00-08:00" {
		t.Errorf("action %q week %d line_locked %t line_locks_at %q; want created in week 17, locking 2026-12-23T22:00:00-08:00",
			out.Action, out.Week, out.LineLocked, out.LineLocksAt)
	}
	if !strings.Contains(summary, "Lines lock ") {
		t.Errorf("summary %q should say when lines lock", summary)
	}
	if p := storedPicks(club, memberID, 17)[pickKey(friDALatPHI, models.PickTypeSpread)]; p.TeamID != team("PHI") {
		t.Errorf("week 17 picks = %+v; want the PHI pick stored in week 17", club.picks[[2]int{memberID, 17}])
	}
}

func TestSetPickMatchesWashingtonUnderEitherSpelling(t *testing.T) {
	games := week16Games()
	games[1].Home = "WAS" // older data spells Washington WAS
	club := newFakeClub(games)

	out, _ := callSetPick(t, club, satDETatGB, "spread", "WSH")

	if out.Current == nil || out.Current.Side != "WAS" {
		t.Fatalf("current = %+v; want the pick on Washington, named as the game names it", out.Current)
	}
	if p := storedPicks(club, memberID, 16)[pickKey(satDETatGB, models.PickTypeSpread)]; p.TeamID != team("WSH") {
		t.Errorf("stored team ID = %d; want Washington's", p.TeamID)
	}
}

func TestPickToolsRefuseGamesThatHaveKickedOff(t *testing.T) {
	calls := []struct {
		tool string
		args map[string]any
	}{
		{"set_pick", map[string]any{"game_id": satDETatGB, "pick_type": "spread", "side": "GB"}},
		{"set_pick", map[string]any{"game_id": satDETatGB, "pick_type": "over_under", "side": "over"}},
		{"remove_pick", map[string]any{"game_id": satDETatGB, "pick_type": "spread"}},
	}
	for _, state := range []models.GameState{models.GameStateInPlay, models.GameStateCompleted, models.GameStatePostponed} {
		for _, call := range calls {
			t.Run(fmt.Sprintf("%s %v on a %s game", call.tool, call.args["pick_type"], state), func(t *testing.T) {
				games := week16Games()
				games[1].State = state // DET @ GB
				club := newFakeClub(games)
				club.addPick(memberID, 16, satDETatGB, team("DET"), models.PickResultPending)

				var out pickWriteOut
				summary := callTool(t, connect(t, club, pt(19, 14, 0)), call.tool, call.args, &out)

				if out.Action != "refused" || !strings.Contains(out.Reason, "before kickoff") {
					t.Errorf("action %q reason %q; want refused because picks lock at kickoff", out.Action, out.Reason)
				}
				if !strings.Contains(summary, "before kickoff") || !strings.Contains(summary, "DET @ GB") {
					t.Errorf("summary %q should give the reason", summary)
				}
				stored := club.picks[[2]int{memberID, 16}]
				if len(stored) != 1 || stored[0].TeamID != team("DET") {
					t.Errorf("stored picks = %+v; want the DET pick untouched", stored)
				}
			})
		}
	}
}

func TestPickToolsRejectUnknownGamesAndInvalidSides(t *testing.T) {
	tests := []struct {
		name   string
		tool   string
		args   map[string]any
		phrase string
	}{
		{"unknown game", "set_pick", map[string]any{"game_id": 999, "pick_type": "spread", "side": "DET"}, "game 999 is not a game in the 2026 season"},
		{"unknown game to remove", "remove_pick", map[string]any{"game_id": 999, "pick_type": "spread"}, "game 999 is not a game in the 2026 season"},
		{"team not in the game", "set_pick", map[string]any{"game_id": satDETatGB, "pick_type": "spread", "side": "KC"}, "DET or GB"},
		{"not a team", "set_pick", map[string]any{"game_id": satDETatGB, "pick_type": "spread", "side": "XYZ"}, "DET or GB"},
		{"over on a Spread Pick", "set_pick", map[string]any{"game_id": satDETatGB, "pick_type": "spread", "side": "over"}, "DET or GB"},
		{"team on an Over/Under Pick", "set_pick", map[string]any{"game_id": satDETatGB, "pick_type": "over_under", "side": "DET"}, "over or under"},
		{"unknown pick type", "set_pick", map[string]any{"game_id": satDETatGB, "pick_type": "moneyline", "side": "DET"}, "pick_type"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			club := newFakeClub(week16Games())
			club.addPick(memberID, 16, satDETatGB, team("GB"), models.PickResultPending)

			res := callToolRaw(t, connect(t, club, pt(17, 9, 0)), tt.tool, tt.args)

			if !res.IsError {
				t.Fatalf("want a tool error, got %v", res.StructuredContent)
			}
			if !strings.Contains(textOf(res), tt.phrase) {
				t.Errorf("error %q should mention %q", textOf(res), tt.phrase)
			}
			if stored := club.picks[[2]int{memberID, 16}]; len(stored) != 1 || stored[0].TeamID != team("GB") {
				t.Errorf("stored picks = %+v; want the GB pick untouched", stored)
			}
		})
	}
}

func callRemovePick(t *testing.T, club *fakeClub, gameID int, pickType string) (pickWriteOut, string) {
	t.Helper()
	var out pickWriteOut
	summary := callTool(t, connect(t, club, pt(17, 9, 0)), "remove_pick",
		map[string]any{"game_id": gameID, "pick_type": pickType}, &out)
	return out, summary
}

func TestRemovePickRemovesOnlyThatPick(t *testing.T) {
	games := week16Games()
	games[0].State = models.GameStateCompleted // LAR @ SEA, Thursday
	club := newFakeClub(games)
	club.addPick(memberID, 16, thuLARatSEA, team("LAR"), models.PickResultWin)
	club.addPick(memberID, 16, satDETatGB, team("DET"), models.PickResultPending)
	club.addPick(memberID, 16, satDETatGB, overID, models.PickResultPending)
	club.addPick(memberID, 16, satBUFatNE, team("BUF"), models.PickResultPending)

	out, summary := callRemovePick(t, club, satDETatGB, "spread")

	if out.Action != "removed" || out.Removed == nil || out.Removed.Side != "DET" || out.Removed.PickType != "spread" || out.Week != 16 {
		t.Fatalf("action %q removed %+v week %d; want the DET Spread Pick removed from week 16", out.Action, out.Removed, out.Week)
	}
	if !strings.Contains(summary, "Removed DET @ GB Spread Pick") {
		t.Errorf("summary %q should say what was removed", summary)
	}
	mine := storedPicks(club, memberID, 16)
	if _, still := mine[pickKey(satDETatGB, models.PickTypeSpread)]; still || len(mine) != 3 ||
		mine[pickKey(satDETatGB, models.PickTypeOverUnder)].TeamID != overID ||
		mine[pickKey(thuLARatSEA, models.PickTypeSpread)].Result != models.PickResultWin ||
		mine[pickKey(satBUFatNE, models.PickTypeSpread)].TeamID != team("BUF") {
		t.Errorf("member's week 16 picks = %+v; want only the DET Spread Pick gone", mine)
	}
}

func TestRemovePickWithoutSuchAPickReportsNotFound(t *testing.T) {
	club := newFakeClub(week16Games())
	club.addPick(memberID, 16, satDETatGB, team("DET"), models.PickResultPending)

	out, summary := callRemovePick(t, club, satDETatGB, "over_under")

	if out.Action != "not_found" || out.Removed != nil {
		t.Errorf("action %q removed %+v; want not_found", out.Action, out.Removed)
	}
	if !strings.Contains(summary, "no DET @ GB Over/Under Pick") {
		t.Errorf("summary %q should say there was no such pick", summary)
	}
	if stored := club.picks[[2]int{memberID, 16}]; len(stored) != 1 {
		t.Errorf("stored picks = %+v; want the DET pick untouched", stored)
	}
}

func TestPickToolsAreWriteToolsWithOutputSchemas(t *testing.T) {
	session := connect(t, newFakeClub(week16Games()), pt(17, 9, 0))
	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	listed := map[string]bool{}
	for _, tool := range tools.Tools {
		listed[tool.Name] = true
		var wantIdempotent bool
		var fields []string
		switch tool.Name {
		case "set_pick":
			wantIdempotent = true
			fields = []string{"action", "reason", "previous", "current", "week", "line_locked", "line_locks_at"}
		case "remove_pick":
			fields = []string{"action", "reason", "removed", "week"}
		default:
			continue
		}
		a := tool.Annotations
		if a == nil || a.ReadOnlyHint || a.IdempotentHint != wantIdempotent || a.DestructiveHint == nil || !*a.DestructiveHint {
			t.Errorf("%s annotations = %+v; want not read-only, destructive, idempotent %t", tool.Name, a, wantIdempotent)
		}
		props, _ := tool.OutputSchema.(map[string]any)["properties"].(map[string]any)
		for _, field := range fields {
			if _, ok := props[field]; !ok {
				t.Errorf("%s output schema should declare %q, got %v", tool.Name, field, tool.OutputSchema)
			}
		}
		input, _ := tool.InputSchema.(map[string]any)["properties"].(map[string]any)
		pickType, _ := input["pick_type"].(map[string]any)
		if enum, _ := pickType["enum"].([]any); len(enum) != 2 {
			t.Errorf("%s pick_type should list spread and over_under, got %v", tool.Name, pickType)
		}
	}
	if !listed["set_pick"] || !listed["remove_pick"] {
		t.Errorf("tools listed = %v; want set_pick and remove_pick", listed)
	}
}

func TestPickToolsRejectAGameFromAnotherSeason(t *testing.T) {
	lastSeason := models.Game{ID: 401, Season: season - 1, Week: 16, Away: "DET", Home: "GB", Date: pt(19, 13, 30).AddDate(-1, 0, 0), State: models.GameStateScheduled}
	club := newFakeClub(append(week16Games(), lastSeason))

	for _, call := range []struct {
		tool string
		args map[string]any
	}{
		{"set_pick", map[string]any{"game_id": 401, "pick_type": "spread", "side": "DET"}},
		{"remove_pick", map[string]any{"game_id": 401, "pick_type": "spread"}},
	} {
		res := callToolRaw(t, connect(t, club, pt(17, 9, 0)), call.tool, call.args)
		if !res.IsError || !strings.Contains(textOf(res), "game 401 is not a game in the 2026 season") {
			t.Errorf("%s on last season's game = %q (error %t); want the not-in-season error", call.tool, textOf(res), res.IsError)
		}
	}
	if len(club.picks) != 0 {
		t.Errorf("picks stored = %+v; want none", club.picks)
	}
}

// A game can kick off between a tool reading it and its write landing. The
// write path keeps the stored pick on a started game, and the tool must say
// so rather than report a change that didn't happen.
func TestPickToolsReportAKickoffThatBeatsTheWrite(t *testing.T) {
	calls := []struct {
		tool string
		args map[string]any
	}{
		{"set_pick", map[string]any{"game_id": satDETatGB, "pick_type": "spread", "side": "GB"}},
		{"remove_pick", map[string]any{"game_id": satDETatGB, "pick_type": "spread"}},
	}
	for _, call := range calls {
		t.Run(call.tool, func(t *testing.T) {
			club := newFakeClub(week16Games())
			club.addPick(memberID, 16, satDETatGB, team("DET"), models.PickResultPending)
			club.kickOffOnWrite = satDETatGB

			var out pickWriteOut
			summary := callTool(t, connect(t, club, pt(19, 13, 29)), call.tool, call.args, &out)

			if out.Action != "refused" || !strings.Contains(out.Reason, "kicked off") || !strings.Contains(summary, "kicked off") {
				t.Errorf("action %q reason %q summary %q; want refused because the game kicked off", out.Action, out.Reason, summary)
			}
			if out.Current != nil && out.Current.Side != "DET" {
				t.Errorf("current = %+v; want the stored DET pick, if any", out.Current)
			}
		})
	}
}
