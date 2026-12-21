package handlers

import (
	"context"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nfl-app-go/models"
	tmpl "nfl-app-go/templates"
)

type fakeAnalyticsData struct {
	games map[int][]models.Game
	picks map[int][]models.Pick
}

func (f fakeAnalyticsData) GetGamesBySeason(season int) ([]models.Game, error) {
	return f.games[season], nil
}

func (f fakeAnalyticsData) GetPicksForAnalytics(ctx context.Context, season int) ([]models.Pick, error) {
	return f.picks[season], nil
}

func (f fakeAnalyticsData) GetAllUsers() ([]models.User, error) {
	return []models.User{{ID: 0, Name: "Member Zero"}}, nil
}

func analyticsTemplates(t *testing.T) *template.Template {
	t.Helper()
	templates, err := template.New("").Funcs(tmpl.GetTemplateFuncs()).ParseGlob("../templates/*.html")
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}
	if templates, err = templates.ParseGlob("../templates/partials/*.html"); err != nil {
		t.Fatalf("parse partials: %v", err)
	}
	return templates
}

func analyticsPacific(t *testing.T, s string) time.Time {
	t.Helper()
	ts, err := time.ParseInLocation("2006-01-02 15:04", s, models.GetPacificTimeLocation())
	if err != nil {
		t.Fatal(err)
	}
	return ts
}

// Direct loads of any season/week URL return the page, over real templates:
// the old page returned a 500 for ?week=N.
func TestAnalyticsDirectLoadsReturnThePage(t *testing.T) {
	game := func(id, season, week int, kickoff, away, home string, state models.GameState) models.Game {
		return models.Game{ID: id, Season: season, Week: week, Date: analyticsPacific(t, kickoff), Away: away, Home: home,
			State: state, AwayScore: 20, HomeScore: 24, Odds: &models.Odds{Spread: -3, OU: 44.5}}
	}
	noLine := game(4, 2026, 3, "2026-09-27 13:25", "SF", "SEA", models.GameStateScheduled)
	noLine.Odds = nil
	data := fakeAnalyticsData{games: map[int][]models.Game{
		2025: {game(1, 2025, 18, "2026-01-04 10:00", "DET", "GB", models.GameStateCompleted)},
		2026: {
			game(2, 2026, 1, "2026-09-13 10:00", "GB", "DET", models.GameStateCompleted),
			game(3, 2026, 3, "2026-09-27 10:00", "WSH", "DAL", models.GameStateScheduled),
			noLine,
		},
	}}
	models.RegisterSchedule(2026, data.games[2026]) // main indexes the current season at boot
	h := NewAnalyticsHandler(analyticsTemplates(t), data, data, data, passVisibility{}, 2026)
	h.SetClock(func() time.Time { return analyticsPacific(t, "2026-09-22 12:00") })

	tests := []struct {
		url  string
		want []string
	}{
		{"/analytics", []string{"selected>Going into Week 3", "Week 3 games", "WSH", "division", "No line yet", "Lines lock Wed 9/23 10:00 PM PT", "Cover %"}},
		{"/analytics?season=2026&week=1", []string{"selected>Going into Week 1", "Last season · 2025 final", "DET 24"}},
		{"/analytics?season=2025&week=final", []string{"selected>Season Final", "2025 final"}},
		{"/analytics?season=2024", []string{"selected>Season Final"}},
		{"/analytics?season=2026&week=19", []string{"selected>Going into Week 3"}},
		{"/analytics?season=abc&week=xyz", []string{"selected>Going into Week 3"}},
	}
	for _, tt := range tests {
		rec := httptest.NewRecorder()
		h.ShowAnalytics(rec, httptest.NewRequest(http.MethodGet, tt.url, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d; want 200: %s", tt.url, rec.Code, rec.Body.String())
			continue
		}
		body := rec.Body.String()
		for _, w := range tt.want {
			if !strings.Contains(body, template.HTMLEscapeString(w)) && !strings.Contains(body, w) {
				t.Errorf("%s: page lacks %q", tt.url, w)
			}
		}
	}
}

// Members step no further than the current week, and a season still being
// played has no Season Final. A URL past it still returns the page, at the
// current week.
func TestAnalyticsStopsAtTheCurrentWeek(t *testing.T) {
	game := func(id, week int, kickoff string, state models.GameState) models.Game {
		return models.Game{ID: id, Season: 2026, Week: week, Date: analyticsPacific(t, kickoff), Away: "GB", Home: "DET",
			State: state, AwayScore: 20, HomeScore: 24, Odds: &models.Odds{Spread: -3, OU: 44.5}}
	}
	data := fakeAnalyticsData{games: map[int][]models.Game{2026: {
		game(1, 1, "2026-09-13 10:00", models.GameStateCompleted),
		game(2, 2, "2026-09-20 10:00", models.GameStateCompleted),
		game(3, 3, "2026-09-27 10:00", models.GameStateScheduled),
		game(4, 18, "2027-01-10 10:00", models.GameStateScheduled),
	}}}
	models.RegisterSchedule(2026, data.games[2026])
	h := NewAnalyticsHandler(analyticsTemplates(t), data, data, data, passVisibility{}, 2026)
	h.SetClock(func() time.Time { return analyticsPacific(t, "2026-09-22 12:00") })

	for _, url := range []string{"/analytics", "/analytics?season=2026&week=3", "/analytics?season=2026&week=9", "/analytics?season=2026&week=final"} {
		rec := httptest.NewRecorder()
		h.ShowAnalytics(rec, httptest.NewRequest(http.MethodGet, url, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d; want 200", url, rec.Code)
			continue
		}
		body := rec.Body.String()
		if !strings.Contains(body, "selected>Going into Week 3<") {
			t.Errorf("%s: not at the current week, going into week 3", url)
		}
		if strings.Contains(body, `id="an-next"`) {
			t.Errorf("%s: › steps past the current week", url)
		}
		if strings.Contains(body, ">Going into Week 4<") || strings.Contains(body, ">Season Final<") {
			t.Errorf("%s: the week dropdown lists a moment past the current week", url)
		}
		if !strings.Contains(body, `id="an-prev"`) || !strings.Contains(body, ">Going into Week 2<") {
			t.Errorf("%s: earlier weeks unreachable", url)
		}
	}

	// A finished season keeps every week and its Season Final.
	rec := httptest.NewRecorder()
	h.ShowAnalytics(rec, httptest.NewRequest(http.MethodGet, "/analytics?season=2025&week=18", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("2025 week 18: status %d; want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `id="an-next"`) || !strings.Contains(body, ">Season Final<") {
		t.Errorf("2025 week 18: Season Final unreachable")
	}
}

// The page never names a side to pick.
func TestAnalyticsPageHasNoAdvice(t *testing.T) {
	data := fakeAnalyticsData{games: map[int][]models.Game{2026: {{ID: 1, Season: 2026, Week: 1,
		Date: analyticsPacific(t, "2026-09-13 10:00"), Away: "GB", Home: "DET", Odds: &models.Odds{Spread: -3, OU: 44.5}}}}}
	h := NewAnalyticsHandler(analyticsTemplates(t), data, data, data, passVisibility{}, 2026)
	h.SetClock(func() time.Time { return analyticsPacific(t, "2026-09-01 12:00") })
	rec := httptest.NewRecorder()
	h.ShowAnalytics(rec, httptest.NewRequest(http.MethodGet, "/analytics", nil))
	body := strings.ToLower(rec.Body.String())
	for _, word := range []string{"lean", "projected", "strong", "coin flip", "/api/analytics", "all seasons", "whole season"} {
		if strings.Contains(body, word) {
			t.Errorf("page contains %q", word)
		}
	}
}

// The Trends section renders each trend with its record and distance from
// even, then how games finished.
func TestAnalyticsPageShowsTrendsAndMargins(t *testing.T) {
	var games []models.Game
	first := analyticsPacific(t, "2025-09-14 10:00")
	for i := 0; i < 8; i++ {
		games = append(games, models.Game{ID: i + 1, Season: 2025, Week: i + 1, Date: first.AddDate(0, 0, 7*i),
			Away: "NYJ", Home: "MIA", AwayScore: 20, HomeScore: 30, State: models.GameStateCompleted,
			Odds: &models.Odds{Spread: -3, OU: 44}})
	}
	data := fakeAnalyticsData{games: map[int][]models.Game{2025: games}}
	h := NewAnalyticsHandler(analyticsTemplates(t), data, data, data, passVisibility{}, 2026)
	h.SetClock(func() time.Time { return analyticsPacific(t, "2026-03-01 12:00") })
	rec := httptest.NewRecorder()
	h.ShowAnalytics(rec, httptest.NewRequest(http.MethodGet, "/analytics?season=2025&week=final", nil))
	body := strings.ReplaceAll(rec.Body.String(), "&#43;", "+") // html/template escapes +
	for _, w := range []string{`href="#an-trends"`, "Favorites cover", "100%", "8-0 · +50 from even", "How games finished", "Blowouts", "0 of 8 games", "One-score games"} {
		if !strings.Contains(body, w) {
			t.Errorf("page lacks %q", w)
		}
	}
}
