package handlers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nfl-app-go/config"
	"nfl-app-go/database"
	"nfl-app-go/database/mongotest"
	"nfl-app-go/handlers"
	"nfl-app-go/models"
	"nfl-app-go/services"
)

// Seam 3 tests for hidden picks on the dashboard: the real handler, services
// and templates over a throwaway database, read as a signed-out visitor.

const hiddenPickRow = `id="pick-item-`

// newDashboard serves a week whose one game, a month from now, carries a
// pick by the member, so its Reveal Time has not come.
func newDashboard(t *testing.T) http.Handler {
	t.Helper()
	db := mongotest.New(t)
	games := database.NewMongoGameRepository(db)
	weeklyPicks := database.NewMongoWeeklyPicksRepository(db)
	members := database.NewMongoUserRepository(db)
	if err := members.CreateUser(&models.User{ID: memberID, Name: "Member One", Email: "member1@example.test"}); err != nil {
		t.Fatalf("seed member: %v", err)
	}
	game := sundayGames(models.GameStateScheduled)[1]
	game.Date = time.Now().AddDate(0, 1, 0)
	if err := games.BulkUpsertGames([]*models.Game{game}); err != nil {
		t.Fatalf("seed game: %v", err)
	}
	if err := weeklyPicks.Upsert(context.Background(), &models.WeeklyPicks{UserID: memberID, Season: season, Week: week, Picks: []models.Pick{
		memberPick(sunNYJatBUF, team("BUF"), models.PickTypeSpread, models.PickResultPending),
	}}); err != nil {
		t.Fatalf("seed picks: %v", err)
	}

	gameService := services.NewDatabaseGameService(games, season)
	pickService := services.NewPickService(weeklyPicks, games, members)
	parlayService := services.NewParlayService(weeklyPicks, games)
	pickService.SetSpecializedServices(parlayService,
		services.NewResultCalculationService(weeklyPicks, games, pickService),
		services.NewAnalyticsService(weeklyPicks, games, members))
	scorer := services.NewMemoryParlayScorer(parlayService, pickService)
	parlayService.SetMemoryScorer(scorer)
	pickService.SetMemoryScorer(scorer)

	cfg := &config.Config{}
	cfg.App.CurrentSeason = season
	dashboard := handlers.NewGameDisplayHandler(parseTemplates(t), gameService, cfg)
	dashboard.SetServices(pickService, nil, services.NewPickVisibilityService(gameService), members)
	return http.HandlerFunc(dashboard.GetGames)
}

// A visitor cannot move the clock that Reveal Time is judged by, for
// themselves or for anyone who loads the dashboard after them.
func TestAVisitorCannotMoveTheRevealClock(t *testing.T) {
	dashboard := newDashboard(t)
	afterReveal := time.Now().AddDate(0, 2, 0).Format("2006-01-02T15:04")

	for _, visit := range []struct{ name, url string }{
		{"asking for a later time", "/?season=2027&week=2&datetime=" + afterReveal},
		{"the next plain visit", "/?season=2027&week=2"},
	} {
		w := httptest.NewRecorder()
		dashboard.ServeHTTP(w, httptest.NewRequest("GET", visit.url, nil))
		body := w.Body.String()
		if w.Code != http.StatusOK || !strings.Contains(body, "Member One") {
			t.Fatalf("%s: status %d, dashboard with the member's section expected", visit.name, w.Code)
		}
		if strings.Contains(body, hiddenPickRow) {
			t.Errorf("%s shows a pick before its Reveal Time", visit.name)
		}
	}
}
