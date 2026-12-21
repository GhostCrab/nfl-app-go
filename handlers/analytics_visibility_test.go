package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"nfl-app-go/models"
)

// passVisibility is a visibility filter that hides nothing.
type passVisibility struct{}

func (passVisibility) FilterVisibleUserPicks(ctx context.Context, userPicks []*models.UserPicks, season, week, viewer int) ([]*models.UserPicks, error) {
	return userPicks, nil
}

// hidingVisibility hides every pick on hideGame and records each call.
type hidingVisibility struct {
	hideGame int
	calls    *[]visibilityCall
}

type visibilityCall struct{ season, week, viewer int }

func (v hidingVisibility) FilterVisibleUserPicks(ctx context.Context, userPicks []*models.UserPicks, season, week, viewer int) ([]*models.UserPicks, error) {
	*v.calls = append(*v.calls, visibilityCall{season, week, viewer})
	var out []*models.UserPicks
	for _, up := range userPicks {
		kept := &models.UserPicks{UserID: up.UserID, UserName: up.UserName}
		for _, p := range up.Picks {
			if p.GameID != v.hideGame {
				kept.Picks = append(kept.Picks, p)
			}
		}
		out = append(out, kept)
	}
	return out, nil
}

// Club picks reach the page only through the site's visibility filter, one
// call per week, judged for no particular member (-1) since every visitor sees
// the same page. A pick the filter hides counts nowhere.
func TestAnalyticsClubPicksPassTheVisibilityFilter(t *testing.T) {
	game := func(id, week int, kickoff, away, home string) models.Game {
		return models.Game{ID: id, Season: 2026, Week: week, Date: analyticsPacific(t, kickoff), Away: away, Home: home,
			State: models.GameStateCompleted, AwayScore: 20, HomeScore: 30, Odds: &models.Odds{Spread: -3, OU: 44.5}}
	}
	det, _ := models.ESPNTeamID("DET")
	ne, _ := models.ESPNTeamID("NE")
	data := fakeMemberPicks{
		games: []models.Game{game(1, 1, "2026-09-13 10:00", "GB", "DET"), game(2, 2, "2026-09-20 10:00", "NYJ", "NE")},
		picks: []models.Pick{
			{UserID: 1, GameID: 1, TeamID: det, PickType: models.PickTypeSpread, Result: models.PickResultWin},
			{UserID: 1, GameID: 2, TeamID: ne, PickType: models.PickTypeSpread, Result: models.PickResultWin},
		},
	}
	models.RegisterSchedule(2026, data.games)
	var calls []visibilityCall
	h := NewAnalyticsHandler(analyticsTemplates(t), data, data, data, hidingVisibility{hideGame: 2, calls: &calls}, 2026)
	h.SetClock(func() time.Time { return analyticsPacific(t, "2026-09-23 12:00") })

	rec := httptest.NewRecorder()
	h.ShowAnalytics(rec, httptest.NewRequest(http.MethodGet, "/analytics?season=2026&week=final", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	// Member One's spread picks read 1-0 with game 2 hidden, 2-0 without.
	if !strings.Contains(body, "100% <small>1-0</small>") || strings.Contains(body, "100% <small>2-0</small>") {
		t.Error("the member table counts a pick the visibility filter hid")
	}
	sort.Slice(calls, func(i, j int) bool { return calls[i].week < calls[j].week })
	want := []visibilityCall{{2026, 1, -1}, {2026, 2, -1}}
	if len(calls) != len(want) {
		t.Fatalf("filter calls %v; want %v", calls, want)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Errorf("filter calls %v; want %v", calls, want)
			break
		}
	}
}
