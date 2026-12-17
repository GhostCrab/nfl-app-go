package mcpserver_test

import (
	"context"
	"testing"

	"nfl-app-go/models"
)

// Seam 3 tests for the write path: set_pick and remove_pick over the real
// adapter, the real PickService and a throwaway database.

// storedWeek reads a member's stored week back through the adapter, keyed by
// game and pick type.
func (m mongoClub) storedWeek(t *testing.T, member, week int) map[string]models.Pick {
	t.Helper()
	picks, err := m.club.MemberPicks(context.Background(), member, season, week)
	if err != nil {
		t.Fatalf("MemberPicks: %v", err)
	}
	out := map[string]models.Pick{}
	for _, p := range picks {
		key := pickKey(p.GameID, models.DeterminePickTypeFromLegacyTeamID(p.TeamID))
		if _, dup := out[key]; dup {
			t.Fatalf("member %d has two picks of one type on game %d: %+v", member, p.GameID, picks)
		}
		out[key] = p
	}
	return out
}

// thursdayFinal is week 16 with Thursday's LAR @ SEA final, so picks on it are locked.
func thursdayFinal() []models.Game {
	games := week16Games()
	games[0].State, games[0].AwayScore, games[0].HomeScore = models.GameStateCompleted, 27, 20
	return games
}

func TestSetPickPersistsAnAgentPickAndLegacyPicksReadAsWeb(t *testing.T) {
	m := newMongoClub(t)
	m.seedGames(t, week16Games())
	// Stored before sources existed: no source field at all.
	m.seedPicks(t, memberID, 16, pick(satBUFatNE, team("NE"), models.PickResultPending))

	var out pickWriteOut
	callTool(t, connect(t, m.club, pt(17, 9, 0)), "set_pick",
		map[string]any{"game_id": satDETatGB, "pick_type": "spread", "side": "DET"}, &out)

	if out.Action != "created" {
		t.Fatalf("set_pick action %q; want created", out.Action)
	}
	stored := m.storedWeek(t, memberID, 16)
	if p := stored[pickKey(satDETatGB, models.PickTypeSpread)]; p.TeamID != team("DET") || p.Source != models.PickSourceAgent {
		t.Errorf("stored DET pick = %+v; want source agent persisted", p)
	}
	if p := stored[pickKey(satBUFatNE, models.PickTypeSpread)]; p.TeamID != team("NE") || p.Source != "" || p.MadeBy() != models.PickSourceWeb {
		t.Errorf("legacy NE pick = %+v (made by %q); want it stored without a source and read as web", p, p.MadeBy())
	}
}

func TestSetAndRemovePickLeaveTheRestOfTheWeekIntact(t *testing.T) {
	m := newMongoClub(t)
	m.seedGames(t, thursdayFinal())
	m.seedPicks(t, memberID, 16,
		pick(thuLARatSEA, team("LAR"), models.PickResultWin),
		pick(thuLARatSEA, overID, models.PickResultLoss),
		pick(satDETatGB, team("GB"), models.PickResultPending),
		pick(satBUFatNE, underID, models.PickResultPending))
	m.seedPicks(t, 0, 16, pick(satDETatGB, team("DET"), models.PickResultPending))
	session := connect(t, m.club, pt(18, 9, 0))

	var set, removed pickWriteOut
	callTool(t, session, "set_pick", map[string]any{"game_id": satDETatGB, "pick_type": "spread", "side": "DET"}, &set)
	callTool(t, session, "remove_pick", map[string]any{"game_id": satBUFatNE, "pick_type": "over_under"}, &removed)

	if set.Action != "changed" || removed.Action != "removed" {
		t.Fatalf("set_pick %q, remove_pick %q; want changed and removed", set.Action, removed.Action)
	}
	mine := m.storedWeek(t, memberID, 16)
	want := map[string]struct {
		teamID int
		result models.PickResult
	}{
		pickKey(thuLARatSEA, models.PickTypeSpread):    {team("LAR"), models.PickResultWin},
		pickKey(thuLARatSEA, models.PickTypeOverUnder): {overID, models.PickResultLoss},
		pickKey(satDETatGB, models.PickTypeSpread):     {team("DET"), models.PickResultPending},
	}
	if len(mine) != len(want) {
		t.Fatalf("member's week 16 picks = %+v; want Thursday's two locked picks and DET", mine)
	}
	for key, w := range want {
		if p, ok := mine[key]; !ok || p.TeamID != w.teamID || p.Result != w.result {
			t.Errorf("pick %s = %+v; want team %d, %s", key, p, w.teamID, w.result)
		}
	}
	if theirs := m.storedWeek(t, 0, 16); len(theirs) != 1 || theirs[pickKey(satDETatGB, models.PickTypeSpread)].TeamID != team("DET") {
		t.Errorf("member 0's picks = %+v; want their DET pick untouched", theirs)
	}
}

func TestPickToolsLeavePicksOnStartedGamesAsStored(t *testing.T) {
	m := newMongoClub(t)
	m.seedGames(t, thursdayFinal())
	m.seedPicks(t, memberID, 16, pick(thuLARatSEA, team("LAR"), models.PickResultWin))
	session := connect(t, m.club, pt(18, 9, 0))

	var set, removed pickWriteOut
	callTool(t, session, "set_pick", map[string]any{"game_id": thuLARatSEA, "pick_type": "spread", "side": "SEA"}, &set)
	callTool(t, session, "remove_pick", map[string]any{"game_id": thuLARatSEA, "pick_type": "spread"}, &removed)

	if set.Action != "refused" || removed.Action != "refused" {
		t.Errorf("set_pick %q, remove_pick %q; want both refused", set.Action, removed.Action)
	}
	if mine := m.storedWeek(t, memberID, 16); len(mine) != 1 || mine[pickKey(thuLARatSEA, models.PickTypeSpread)].TeamID != team("LAR") {
		t.Errorf("member's picks = %+v; want the LAR pick on the final game untouched", mine)
	}
}

// A game can kick off between a tool reading it and writing. The adapter reads
// game states fresh, so a pick handed to it for a started game is not written.
func TestReplaceScheduledPicksNeverOverwritesAStartedGame(t *testing.T) {
	m := newMongoClub(t)
	m.seedGames(t, thursdayFinal())
	m.seedPicks(t, memberID, 16, pick(thuLARatSEA, team("LAR"), models.PickResultWin))

	err := m.club.ReplaceScheduledPicks(context.Background(), memberID, season, 16, []models.Pick{
		{GameID: thuLARatSEA, TeamID: team("SEA"), PickType: models.PickTypeSpread, Result: models.PickResultPending, Source: models.PickSourceAgent},
		{GameID: satDETatGB, TeamID: team("DET"), PickType: models.PickTypeSpread, Result: models.PickResultPending, Source: models.PickSourceAgent},
	})
	if err != nil {
		t.Fatalf("ReplaceScheduledPicks: %v", err)
	}

	mine := m.storedWeek(t, memberID, 16)
	if p := mine[pickKey(thuLARatSEA, models.PickTypeSpread)]; p.TeamID != team("LAR") || p.Result != models.PickResultWin {
		t.Errorf("pick on the final game = %+v; want the stored LAR win", p)
	}
	if p := mine[pickKey(satDETatGB, models.PickTypeSpread)]; p.TeamID != team("DET") {
		t.Errorf("pick on the scheduled game = %+v; want DET written", p)
	}
}

// The site re-submits every unstarted pick on each save, as web picks.
func TestSavingTheSiteFormKeepsAnAgentPicksSource(t *testing.T) {
	m := newMongoClub(t)
	games := week16Games()
	m.seedGames(t, games)
	var out pickWriteOut
	callTool(t, connect(t, m.club, pt(17, 9, 0)), "set_pick",
		map[string]any{"game_id": satDETatGB, "pick_type": "spread", "side": "DET"}, &out)

	gameMap := map[int]models.Game{}
	for _, g := range games {
		if g.Week == 16 {
			gameMap[g.ID] = g
		}
	}
	siteSave := []*models.Pick{
		{GameID: satDETatGB, TeamID: team("DET"), PickType: models.PickTypeSpread, Result: models.PickResultPending, Source: models.PickSourceWeb},
		{GameID: satBUFatNE, TeamID: team("BUF"), PickType: models.PickTypeSpread, Result: models.PickResultPending, Source: models.PickSourceWeb},
	}
	if err := m.picks.UpdateUserPicksForScheduledGames(context.Background(), memberID, season, 16, siteSave, gameMap); err != nil {
		t.Fatalf("site save: %v", err)
	}

	mine := m.storedWeek(t, memberID, 16)
	if p := mine[pickKey(satDETatGB, models.PickTypeSpread)]; p.MadeBy() != models.PickSourceAgent {
		t.Errorf("DET pick re-saved unchanged on the site reads as %q; want agent", p.MadeBy())
	}
	if p := mine[pickKey(satBUFatNE, models.PickTypeSpread)]; p.MadeBy() != models.PickSourceWeb {
		t.Errorf("BUF pick made on the site reads as %q; want web", p.MadeBy())
	}
}
