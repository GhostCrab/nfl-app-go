package handlers_test

import (
	"context"
	"testing"
	"time"

	"nfl-app-go/database"
	"nfl-app-go/database/mongotest"
	"nfl-app-go/handlers"
	"nfl-app-go/models"
	"nfl-app-go/services"
)

// Seam 3 tests for grading on a game's state change: the SSE handler handed a
// games change event, the way the change stream hands it one, over real
// services and a throwaway database. A game postponed or cancelled makes its
// picks Void, which score like a Push.

const (
	sunDETatGB  = 802
	sunNYJatBUF = 804
)

type gradingClub struct {
	sse         *handlers.SSEHandler
	scorer      *services.MemoryParlayScorer
	games       *database.MongoGameRepository
	weeklyPicks *database.MongoWeeklyPicksRepository
}

func newGradingClub(t *testing.T) gradingClub {
	t.Helper()
	db := mongotest.New(t)
	games := database.NewMongoGameRepository(db)
	weeklyPicks := database.NewMongoWeeklyPicksRepository(db)
	members := database.NewMongoUserRepository(db)
	if err := members.CreateUser(&models.User{ID: memberID, Name: "Member One", Email: "member1@example.test"}); err != nil {
		t.Fatalf("seed member: %v", err)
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

	sse := handlers.NewSSEHandler(parseTemplates(t), gameService, nil)
	sse.SetServices(pickService, nil, services.NewPickVisibilityService(gameService), scorer, members)
	t.Cleanup(sse.Stop)
	return gradingClub{sse: sse, scorer: scorer, games: games, weeklyPicks: weeklyPicks}
}

// sundayAt is a posted start time on Sunday of week 2.
func sundayAt(hour int) time.Time {
	return time.Date(season, time.September, 19, hour, 0, 0, 0, models.GetPacificTimeLocation())
}

// sundayGames is DET @ GB, final with DET winning 27-20 on a pick'em line,
// and NYJ @ BUF in the given state.
func sundayGames(state models.GameState) []*models.Game {
	line := &models.Odds{Spread: 0, OU: 44.5}
	return []*models.Game{
		{ID: sunDETatGB, Season: season, Week: week, Away: "DET", Home: "GB", Date: sundayAt(10), State: models.GameStateCompleted, AwayScore: 27, HomeScore: 20, Odds: line},
		{ID: sunNYJatBUF, Season: season, Week: week, Away: "NYJ", Home: "BUF", Date: sundayAt(13), State: state, Odds: line},
	}
}

func memberPick(gameID, teamID int, pickType models.PickType, result models.PickResult) models.Pick {
	return models.Pick{UserID: memberID, Season: season, Week: week, GameID: gameID, TeamID: teamID, PickType: pickType, Result: result}
}

func (c gradingClub) seed(t *testing.T, games []*models.Game, picks ...models.Pick) {
	t.Helper()
	if err := c.games.BulkUpsertGames(games); err != nil {
		t.Fatalf("seed games: %v", err)
	}
	if err := c.weeklyPicks.Upsert(context.Background(), &models.WeeklyPicks{UserID: memberID, Season: season, Week: week, Picks: picks}); err != nil {
		t.Fatalf("seed picks: %v", err)
	}
}

// moveGame stores the game in a new state and hands the SSE handler the
// change event the change stream would.
func (c gradingClub) moveGame(t *testing.T, game *models.Game) {
	t.Helper()
	if err := c.games.BulkUpsertGames([]*models.Game{game}); err != nil {
		t.Fatalf("store game %d: %v", game.ID, err)
	}
	c.sse.HandleDatabaseChange(services.ChangeEvent{
		Collection:    "games",
		Operation:     "update",
		Season:        season,
		Week:          week,
		GameID:        "804",
		UpdatedFields: map[string]interface{}{"state": string(game.State)},
	})
}

// storedResults reads the member's stored results on a game.
func (c gradingClub) storedResults(t *testing.T, gameID int) []models.PickResult {
	t.Helper()
	weekly, err := c.weeklyPicks.FindByUserAndWeek(context.Background(), memberID, season, week)
	if err != nil || weekly == nil {
		t.Fatalf("read picks: %v (found %t)", err, weekly != nil)
	}
	var out []models.PickResult
	for _, p := range weekly.Picks {
		if p.GameID == gameID {
			out = append(out, p.Result)
		}
	}
	return out
}

func TestGamesCalledOffVoidTheirPicksAndTheDailyParlayScoresLikeAPush(t *testing.T) {
	for _, state := range []models.GameState{models.GameStatePostponed, models.GameStateCancelled} {
		t.Run(string(state), func(t *testing.T) {
			club := newGradingClub(t)
			club.seed(t, sundayGames(models.GameStateScheduled),
				memberPick(sunDETatGB, team("DET"), models.PickTypeSpread, models.PickResultWin),
				memberPick(sunNYJatBUF, team("BUF"), models.PickTypeSpread, models.PickResultPending),
				memberPick(sunNYJatBUF, 98, models.PickTypeOverUnder, models.PickResultPending))

			club.moveGame(t, sundayGames(state)[1])

			results := club.storedResults(t, sunNYJatBUF)
			if len(results) != 2 || results[0] != models.PickResultVoid || results[1] != models.PickResultVoid {
				t.Errorf("stored results on NYJ @ BUF = %v; want both picks void", results)
			}
			score, ok := club.scorer.GetUserScore(season, week, memberID)
			if !ok || score.TotalPoints != 1 {
				t.Errorf("week score = %+v (found %t); want 1 point: DET won, the two void picks count toward the minimum", score, ok)
			}
		})
	}
}

// If ESPN later reports a postponed game as played, its picks grade on the
// result: NYJ 10, BUF 31 on a pick'em line with a 44.5 total.
func TestAPostponedGameReportedFinalGradesItsPicks(t *testing.T) {
	club := newGradingClub(t)
	club.seed(t, sundayGames(models.GameStatePostponed),
		memberPick(sunDETatGB, team("DET"), models.PickTypeSpread, models.PickResultWin),
		memberPick(sunNYJatBUF, team("BUF"), models.PickTypeSpread, models.PickResultVoid),
		memberPick(sunNYJatBUF, 98, models.PickTypeOverUnder, models.PickResultVoid))

	final := sundayGames(models.GameStateCompleted)[1]
	final.AwayScore, final.HomeScore = 10, 31
	club.moveGame(t, final)

	results := club.storedResults(t, sunNYJatBUF)
	if len(results) != 2 || results[0] != models.PickResultWin || results[1] != models.PickResultWin {
		t.Errorf("stored results on NYJ @ BUF = %v; want BUF and the Under graded wins", results)
	}
	score, ok := club.scorer.GetUserScore(season, week, memberID)
	if !ok || score.TotalPoints != 3 {
		t.Errorf("week score = %+v (found %t); want 3 points, all three picks won", score, ok)
	}
}
