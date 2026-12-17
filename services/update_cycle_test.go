package services_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"nfl-app-go/database"
	"nfl-app-go/database/mongotest"
	"nfl-app-go/models"
	"nfl-app-go/services"
)

// Seam 3: one update cycle with ESPN stood in by a local server and a
// throwaway database underneath. A post event ESPN has not marked completed,
// under a status name the app doesn't know, keeps the game's stored state.
func TestUpdateKeepsTheStoredStateForAnUnknownUnfinishedPostStatus(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "espn", "final_nyj_buf_2014_replay.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var resp services.ESPNResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	resp.Events[0].Status.Type.Name = "STATUS_SUSPENDED"
	resp.Events[0].Status.Type.Completed = false
	body, _ := json.Marshal(resp)
	espnStandIn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	}))
	defer espnStandIn.Close()

	games := database.NewMongoGameRepository(mongotest.New(t))
	event := resp.Events[0]
	id, _ := strconv.Atoi(event.ID)
	stored := &models.Game{ID: id, Season: event.Season.Year, Week: event.Week.Number, Away: "NYJ", Home: "BUF",
		Date: time.Date(2014, time.November, 24, 17, 0, 0, 0, time.UTC), State: models.GameStateInPlay, AwayScore: 3, HomeScore: 7,
		Odds: &models.Odds{Spread: -2.5, OU: 40.5}}
	if err := games.BulkUpsertGames([]*models.Game{stored}); err != nil {
		t.Fatalf("seed game: %v", err)
	}

	espn := services.NewESPNService()
	services.PointESPNAt(espn, espnStandIn.URL)
	services.RunScoreUpdate(services.NewBackgroundUpdater(espn, games, nil, nil, event.Season.Year))

	got, err := games.FindByESPNID(context.Background(), id)
	if err != nil {
		t.Fatalf("read game: %v", err)
	}
	if got.State != models.GameStateInPlay {
		t.Errorf("stored state after the update = %q; want in_play, as stored before", got.State)
	}
}
