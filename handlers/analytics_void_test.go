package handlers

import (
	"testing"

	"nfl-app-go/models"
	"nfl-app-go/services"
)

// A unit test for the analytics page's per-member records: a void pick, on a
// game postponed or cancelled, is neither a win, a loss nor a push, and is
// left out of the member's record and its win percentage.
func TestMemberRecordsLeaveVoidPicksOut(t *testing.T) {
	users := []models.User{{ID: 1, Name: "Member One"}}
	games := []models.Game{
		{ID: 10, Away: "DET", Home: "GB", State: models.GameStateCompleted, AwayScore: 27, HomeScore: 20, Odds: &models.Odds{Spread: 0, OU: 44.5}},
		{ID: 11, Away: "NYJ", Home: "BUF", State: models.GameStateCancelled, Odds: &models.Odds{Spread: -3, OU: 44.5}},
	}
	det, _ := models.ESPNTeamID("DET")
	buf, _ := models.ESPNTeamID("BUF")
	picks := []models.Pick{
		{UserID: 1, GameID: 10, TeamID: det, PickType: models.PickTypeSpread, Result: models.PickResultWin},
		{UserID: 1, GameID: 11, TeamID: buf, PickType: models.PickTypeSpread, Result: models.PickResultVoid},
		{UserID: 1, GameID: 11, TeamID: 99, PickType: models.PickTypeOverUnder, Result: models.PickResultVoid},
	}

	handler := &AnalyticsHandler{pickService: services.NewPickService(nil, nil, nil)} // no scorer: club scores are not under test
	stats := handler.calculateUserStats(users, picks, games)

	if len(stats) != 1 {
		t.Fatalf("stats for %d members; want 1", len(stats))
	}
	ats, ou := stats[0].ATSRecord, stats[0].OURecord
	if ats.Wins != 1 || ats.Losses != 0 || ats.Pushes != 0 || ats.Total != 1 || ats.WinPct != 1 {
		t.Errorf("ATS record = %+v; want 1-0-0 of 1, 100%%: the void BUF pick left out", ats)
	}
	if ou.Total != 0 || ou.Wins+ou.Losses+ou.Pushes != 0 {
		t.Errorf("O/U record = %+v; want empty: the void Over left out", ou)
	}
}
