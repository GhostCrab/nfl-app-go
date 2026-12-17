package services

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"nfl-app-go/models"
)

// Unit tests for converting ESPN scoreboard events, decoding the real events
// in testdata/espn/.

func decodeESPNFixture(t *testing.T, name string) []ESPNEvent {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "espn", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	var resp ESPNResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("decode fixture %s: %v", name, err)
	}
	if len(resp.Events) != 1 {
		t.Fatalf("fixture %s holds %d events; want 1", name, len(resp.Events))
	}
	return resp.Events
}

func TestConvertStoresTheGameStateESPNReports(t *testing.T) {
	cases := []struct {
		fixture string
		want    models.GameState
	}{
		{"postponed_nyj_buf_2014.json", models.GameStatePostponed},
		{"cancelled_buf_cin_2022.json", models.GameStateCancelled},
		{"final_nyj_buf_2014_replay.json", models.GameStateCompleted},
		{"scheduled_2026.json", models.GameStateScheduled},
		{"scheduled_tbd_flex_2026.json", models.GameStateScheduled},
	}
	espn := NewESPNService()
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			games := espn.convertToGames(decodeESPNFixture(t, tc.fixture))
			if len(games) != 1 {
				t.Fatalf("converted %d games; want 1", len(games))
			}
			if games[0].State != tc.want {
				t.Errorf("state = %q; want %q", games[0].State, tc.want)
			}
		})
	}
}

// A post event ESPN has not marked completed, under a status name the app
// doesn't know, keeps the game's stored state rather than grading or voiding
// it. ESPN's record holds no such event, so this one is the real final with its
// status rewritten.
func TestConvertKeepsTheStoredStateForAnUnknownUnfinishedPostStatus(t *testing.T) {
	events := decodeESPNFixture(t, "final_nyj_buf_2014_replay.json")
	events[0].Status.Type.Name = "STATUS_SUSPENDED"
	events[0].Status.Type.Completed = false
	games := NewESPNService().convertToGames(events)
	id := games[0].ID

	cases := []struct {
		name   string
		stored map[int]models.Game
		want   models.GameState
	}{
		{"stored in play", map[int]models.Game{id: {ID: id, State: models.GameStateInPlay}}, models.GameStateInPlay},
		{"stored scheduled", map[int]models.Game{id: {ID: id, State: models.GameStateScheduled}}, models.GameStateScheduled},
		{"not stored yet", map[int]models.Game{}, models.GameStateScheduled},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := append([]models.Game(nil), games...)
			keepStoredStateWhereUnknown(got, tc.stored)
			if got[0].State != tc.want {
				t.Errorf("state = %q; want %q", got[0].State, tc.want)
			}
		})
	}
}

// A final ESPN marks completed is completed whatever its status name, so a
// final in overtime is graded like any other.
func TestConvertTreatsAnyCompletedPostEventAsCompleted(t *testing.T) {
	events := decodeESPNFixture(t, "final_nyj_buf_2014_replay.json")
	events[0].Status.Type.Name = "STATUS_FINAL_OVERTIME"
	games := NewESPNService().convertToGames(events)
	if games[0].State != models.GameStateCompleted {
		t.Errorf("state = %q; want completed", games[0].State)
	}
}
