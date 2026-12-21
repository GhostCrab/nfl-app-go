package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nfl-app-go/models"
)

// fakeMemberPicks serves one season's games and picks for two members.
type fakeMemberPicks struct {
	games []models.Game
	picks []models.Pick
}

func (f fakeMemberPicks) GetGamesBySeason(season int) ([]models.Game, error) {
	if season == 2026 {
		return f.games, nil
	}
	return nil, nil
}

func (f fakeMemberPicks) GetPicksForAnalytics(ctx context.Context, season int) ([]models.Pick, error) {
	if season == 2026 {
		return f.picks, nil
	}
	return nil, nil
}

func (f fakeMemberPicks) GetAllUsers() ([]models.User, error) {
	return []models.User{{ID: 1, Name: "Member One"}, {ID: 2, Name: "Member Two"}}, nil
}

// The club member table and the grid render with graded picks only, and the
// grid's All | Spread | Over/under buttons switch it without a request.
func TestAnalyticsClubMembersRender(t *testing.T) {
	game := func(id, week int, kickoff string, state models.GameState) models.Game {
		return models.Game{ID: id, Season: 2026, Week: week, Date: analyticsPacific(t, kickoff), Away: "GB", Home: "DET",
			State: state, AwayScore: 20, HomeScore: 30, Odds: &models.Odds{Spread: -3, OU: 44.5}}
	}
	det, _ := models.ESPNTeamID("DET")
	data := fakeMemberPicks{
		games: []models.Game{game(1, 1, "2026-09-13 10:00", models.GameStateCompleted), game(2, 2, "2026-09-20 10:00", models.GameStateScheduled)},
		picks: []models.Pick{
			{UserID: 1, GameID: 1, TeamID: det, PickType: models.PickTypeSpread, Result: models.PickResultWin},
			{UserID: 1, GameID: 1, TeamID: 99, PickType: models.PickTypeOverUnder, Result: models.PickResultWin},
			{UserID: 2, GameID: 2, TeamID: det, PickType: models.PickTypeSpread, Result: models.PickResultPending},
		},
	}
	models.RegisterSchedule(2026, data.games)
	h := NewAnalyticsHandler(analyticsTemplates(t), data, data, data, passVisibility{}, 2026)
	h.SetClock(func() time.Time { return analyticsPacific(t, "2026-09-16 12:00") })

	rec := httptest.NewRecorder()
	h.ShowAnalytics(rec, httptest.NewRequest(http.MethodGet, "/analytics?season=2026&week=2", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`id="an-members"`, `href="#an-members"`, "Member One", "Game Days hit",
		`type="radio"`, ">All<", ">Spread<", ">Over/under<",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	// Member One has a row in the table and in each of the three grids;
	// Member Two, with only a pending pick, has a table row only.
	if n := strings.Count(body, "Member One"); n != 4 {
		t.Errorf("Member One shows %d times; want 4 (table and three grids)", n)
	}
	if n := strings.Count(body, "Member Two"); n != 1 {
		t.Errorf("Member Two shows %d times; want 1 (a table row, no grid row)", n)
	}
}
