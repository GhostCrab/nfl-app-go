package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nfl-app-go/models"
)

// The teams table renders over real templates, and ?sort= sorts it with the
// moment kept in every sort link.
func TestAnalyticsTeamsTableSorts(t *testing.T) {
	game := func(id, week int, kickoff, away string, awayScore int, home string, homeScore int) models.Game {
		return models.Game{ID: id, Season: 2026, Week: week, Date: analyticsPacific(t, kickoff), Away: away, Home: home,
			State: models.GameStateCompleted, AwayScore: awayScore, HomeScore: homeScore, Odds: &models.Odds{Spread: -3, OU: 44}}
	}
	data := fakeAnalyticsData{games: map[int][]models.Game{2026: {
		game(1, 1, "2026-09-13 10:00", "DEN", 20, "KC", 30),  // KC covers, over
		game(2, 1, "2026-09-13 13:25", "MIA", 10, "BUF", 30), // BUF covers, under
		game(3, 2, "2026-09-20 10:00", "KC", 0, "BUF", 0),
	}}}
	models.RegisterSchedule(2026, data.games[2026])
	h := NewAnalyticsHandler(analyticsTemplates(t), data, data, data, passVisibility{}, 2026)
	h.SetClock(func() time.Time { return analyticsPacific(t, "2026-09-15 12:00") })

	rec := httptest.NewRecorder()
	h.ShowAnalytics(rec, httptest.NewRequest(http.MethodGet, "/analytics?season=2026&week=2&sort=avgcover", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`id="an-teams"`,
		`href="/analytics?season=2026&amp;week=2&amp;sort=over#an-teams"`,
		`sort=avgcover#an-teams" class="on"`,
		"KC splits", "Favored by 7", "After a loss",
		`<th title="Spread picks only: the club's graded spread picks on the team">`, ">Club ATS<",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if bufAt, kcAt := strings.Index(body, `aria-label="BUF splits"`), strings.Index(body, `aria-label="KC splits"`); bufAt < 0 || kcAt < 0 || bufAt > kcAt {
		t.Errorf("sorted by avg cover, BUF (+17) should come before KC (+7)")
	}
}
