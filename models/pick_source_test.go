package models

import "testing"

func TestAPickWithoutASourceReadsAsWeb(t *testing.T) {
	tests := []struct {
		stored PickSource
		want   PickSource
	}{
		{"", PickSourceWeb},
		{PickSourceWeb, PickSourceWeb},
		{PickSourceAgent, PickSourceAgent},
	}
	for _, tt := range tests {
		p := Pick{GameID: 1, TeamID: 14, Source: tt.stored}
		if got := p.MadeBy(); got != tt.want {
			t.Errorf("pick stored with source %q reads as %q; want %q", tt.stored, got, tt.want)
		}
	}
}

// The site re-submits every pick on the week's unstarted games each time a
// club member saves. A pick an agent made, saved again unchanged, was still
// made by the agent.
func TestReplacingPicksKeepsTheSourceOfAPickSubmittedAgainUnchanged(t *testing.T) {
	wp := &WeeklyPicks{Picks: []Pick{
		{GameID: 1, TeamID: 14, PickType: PickTypeSpread, Source: PickSourceAgent},
		{GameID: 1, TeamID: 99, PickType: PickTypeOverUnder, Source: PickSourceAgent},
		{GameID: 2, TeamID: 8, PickType: PickTypeSpread}, // stored before sources existed
	}}

	wp.ReplacePicksForScheduledGames([]Pick{
		{GameID: 1, TeamID: 14, PickType: PickTypeSpread, Source: PickSourceWeb},    // unchanged
		{GameID: 1, TeamID: 98, PickType: PickTypeOverUnder, Source: PickSourceWeb}, // switched to under
		{GameID: 2, TeamID: 8, PickType: PickTypeSpread, Source: PickSourceWeb},     // unchanged
	}, map[int]bool{1: true, 2: true})

	want := map[[2]int]PickSource{
		{1, 14}: PickSourceAgent,
		{1, 98}: PickSourceWeb,
		{2, 8}:  PickSourceWeb,
	}
	if len(wp.Picks) != len(want) {
		t.Fatalf("picks after replace = %+v; want %d picks", wp.Picks, len(want))
	}
	for _, p := range wp.Picks {
		w, ok := want[[2]int{p.GameID, p.TeamID}]
		if !ok {
			t.Fatalf("unexpected pick after replace: %+v", p)
		}
		if p.MadeBy() != w {
			t.Errorf("pick on game %d, team %d has source %q; want %q", p.GameID, p.TeamID, p.MadeBy(), w)
		}
	}
}

func TestOverUnderSidesRoundTripThroughTheirLegacyTeamIDs(t *testing.T) {
	for _, side := range []string{"over", "under"} {
		id, ok := OverUnderLegacyTeamID(side)
		if !ok || DeterminePickTypeFromLegacyTeamID(id) != PickTypeOverUnder || OverUnderSideFromLegacyTeamID(id) != side {
			t.Errorf("OverUnderLegacyTeamID(%q) = %d, %v; it should decode back to an Over/Under Pick on %q", side, id, ok, side)
		}
	}
	for _, side := range []string{"", "Over", "DET", "push"} {
		if id, ok := OverUnderLegacyTeamID(side); ok {
			t.Errorf("OverUnderLegacyTeamID(%q) = %d, true; want not ok", side, id)
		}
	}
}
