package models

import "testing"

func TestESPNTeamIDMapsAbbreviationsBothWays(t *testing.T) {
	tests := []struct {
		abbr string
		id   int
	}{
		{"LAR", 14},
		{"SEA", 26},
		{"KC", 12},
		{"BAL", 33},
		{"HOU", 34},
		{"WSH", 28},
	}
	for _, tt := range tests {
		id, ok := ESPNTeamID(tt.abbr)
		if !ok || id != tt.id {
			t.Errorf("ESPNTeamID(%q) = %d, %v; want %d, true", tt.abbr, id, ok, tt.id)
		}
		abbr, ok := TeamAbbreviation(tt.id)
		if !ok || abbr != tt.abbr {
			t.Errorf("TeamAbbreviation(%d) = %q, %v; want %q, true", tt.id, abbr, ok, tt.abbr)
		}
	}
}

func TestESPNTeamIDAcceptsTheOlderWashingtonSpelling(t *testing.T) {
	if id, ok := ESPNTeamID("WAS"); !ok || id != 28 {
		t.Errorf("ESPNTeamID(\"WAS\") = %d, %v; want 28, true (Washington, spelled WSH by ESPN)", id, ok)
	}
}

func TestESPNTeamIDRefusesUnknownTeams(t *testing.T) {
	for _, abbr := range []string{"", "XYZ", "kc", "over"} {
		if id, ok := ESPNTeamID(abbr); ok {
			t.Errorf("ESPNTeamID(%q) = %d, true; want not found", abbr, id)
		}
	}
	// 98 and 99 are the stored IDs of under and over, never teams.
	for _, id := range []int{0, 31, 32, 98, 99} {
		if abbr, ok := TeamAbbreviation(id); ok {
			t.Errorf("TeamAbbreviation(%d) = %q, true; want not found", id, abbr)
		}
	}
}
