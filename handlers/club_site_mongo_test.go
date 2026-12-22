package handlers_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"nfl-app-go/config"
	"nfl-app-go/database"
	"nfl-app-go/database/mongotest"
	"nfl-app-go/handlers"
	"nfl-app-go/middleware"
	"nfl-app-go/models"
	"nfl-app-go/services"
)

// clubSite is the harness for handler tests (Seam 3): the real services wired as
// main wires them, over a throwaway database and one clock. Build the handler a
// test needs from it, seed members, games and picks, and assert on the response.
type clubSite struct {
	db          *database.MongoDB
	games       *database.MongoGameRepository
	weeklyPicks *database.MongoWeeklyPicksRepository
	members     *database.MongoUserRepository
	gameService services.GameService
	wired       services.PickServices
	now         func() time.Time
}

// newClubSite wires the services with "now" read from the clock. It seeds
// nothing.
func newClubSite(t *testing.T, now func() time.Time) clubSite {
	t.Helper()
	db := mongotest.New(t)
	games := database.NewMongoGameRepository(db)
	weeklyPicks := database.NewMongoWeeklyPicksRepository(db)
	members := database.NewMongoUserRepository(db)
	return clubSite{
		db: db, games: games, weeklyPicks: weeklyPicks, members: members, now: now,
		gameService: services.NewDatabaseGameService(games, season),
		wired:       services.NewPickServices(services.PickRepositories{WeeklyPicks: weeklyPicks, Games: games, Members: members}, now),
	}
}

// at is a clock stopped at a moment.
func at(moment time.Time) func() time.Time { return func() time.Time { return moment } }

// dashboard is the dashboard page's handler, with season as CURRENT_SEASON.
func (c clubSite) dashboard(t *testing.T) http.Handler {
	t.Helper()
	cfg := &config.Config{}
	cfg.App.CurrentSeason = season
	dashboard := handlers.NewGameDisplayHandler(parseTemplates(t), c.gameService, cfg)
	dashboard.SetClubPicks(c.wired.ClubPicks)
	return http.HandlerFunc(dashboard.GetGames)
}

// sseHandler sends the live updates.
func (c clubSite) sseHandler(t *testing.T) *handlers.SSEHandler {
	t.Helper()
	sse := handlers.NewSSEHandler(parseTemplates(t), c.gameService, nil)
	sse.SetServices(c.wired.ClubPicks, c.wired.Picks, c.wired.Scorer)
	t.Cleanup(sse.Stop)
	return sse
}

func (c clubSite) seedMember(t *testing.T, id int, name string) {
	t.Helper()
	if err := c.members.CreateUser(&models.User{ID: id, Name: name, Email: fmt.Sprintf("member%d@example.test", id)}); err != nil {
		t.Fatalf("seed member %d: %v", id, err)
	}
}

func (c clubSite) seedGames(t *testing.T, games ...*models.Game) {
	t.Helper()
	if err := c.games.BulkUpsertGames(games); err != nil {
		t.Fatalf("seed games: %v", err)
	}
}

// seedPicks stores a member's week of picks, in the season and week of the
// first.
func (c clubSite) seedPicks(t *testing.T, id int, picks ...models.Pick) {
	t.Helper()
	weekly := &models.WeeklyPicks{UserID: id, Season: picks[0].Season, Week: picks[0].Week, Picks: picks}
	if err := c.weeklyPicks.Upsert(context.Background(), weekly); err != nil {
		t.Fatalf("seed picks for member %d: %v", id, err)
	}
}

// breakGames stores a game document that can't be decoded, which fails every
// read of the test week's games until mend removes it.
func (c clubSite) breakGames(t *testing.T) (mend func()) {
	t.Helper()
	games := c.db.GetCollection("games")
	if _, err := games.InsertOne(context.Background(), map[string]any{"id": 999, "season": season, "week": week, "date": "not a date"}); err != nil {
		t.Fatalf("store a broken game: %v", err)
	}
	return func() {
		t.Helper()
		if _, err := games.DeleteOne(context.Background(), map[string]any{"id": 999}); err != nil {
			t.Fatalf("remove the broken game: %v", err)
		}
	}
}

// signedInAs is the request as the auth middleware hands it on for a signed-in
// member.
func signedInAs(r *http.Request, id int) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), middleware.UserKey, &models.User{ID: id, Name: fmt.Sprintf("Member %d", id)}))
}

// visitor is signedInAs' id for someone who hasn't signed in.
const visitor = -1

// get serves a page to a signed-in member, or to a visitor, and returns the
// status and body.
func get(handler http.Handler, url string, id int) (int, string) {
	r := httptest.NewRequest(http.MethodGet, url, nil)
	if id != visitor {
		r = signedInAs(r, id)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}
