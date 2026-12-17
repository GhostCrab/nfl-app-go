package services_test

import (
	"context"
	"testing"
	"time"

	"nfl-app-go/models"
)

// seedWinningSunday gives the member a two-pick Daily Parlay on Sunday of week 1
// of newSeason, both Picks won: a 2-point week.
func (c clubStore) seedWinningSunday(t *testing.T) {
	t.Helper()
	if err := c.members.CreateUser(&models.User{ID: member, Name: "Member Zero", Email: "member0@example.test"}); err != nil {
		t.Fatalf("seed member: %v", err)
	}
	sunday := func(hour, minute int) time.Time {
		return time.Date(newSeason, time.September, 12, hour, minute, 0, 0, models.GetPacificTimeLocation())
	}
	games := []*models.Game{
		{ID: 701, Season: newSeason, Week: 1, Away: "DET", Home: "GB", Date: sunday(10, 0), State: models.GameStateCompleted, AwayScore: 27, HomeScore: 20, Odds: pickEm()},
		{ID: 702, Season: newSeason, Week: 1, Away: "BUF", Home: "NE", Date: sunday(13, 25), State: models.GameStateCompleted, AwayScore: 31, HomeScore: 10, Odds: pickEm()},
	}
	if err := c.games.BulkUpsertGames(games); err != nil {
		t.Fatalf("seed games: %v", err)
	}
	won := func(gameID int, abbr string) models.Pick {
		teamID, _ := models.ESPNTeamID(abbr)
		return models.Pick{GameID: gameID, TeamID: teamID, PickType: models.PickTypeSpread, Result: models.PickResultWin, UserID: member, Season: newSeason, Week: 1}
	}
	weekly := &models.WeeklyPicks{UserID: member, Season: newSeason, Week: 1, Picks: []models.Pick{won(701, "DET"), won(702, "BUF")}}
	if err := c.weeklyPicks.Upsert(context.Background(), weekly); err != nil {
		t.Fatalf("seed picks: %v", err)
	}
}

func TestInitializeClubScoresScoresTheSeasonItIsGiven(t *testing.T) {
	store := newClubStore(t)
	store.seedWinningSunday(t)
	scorer := store.newScorer()

	if err := scorer.InitializeClubScores(context.Background(), newSeason); err != nil {
		t.Fatalf("InitializeClubScores(%d): %v", newSeason, err)
	}

	score, ok := scorer.GetUserScore(newSeason, 1, member)
	if !ok {
		t.Fatalf("no score for member %d in week 1 of %d after initializing club scores for %d", member, newSeason, newSeason)
	}
	if score.TotalPoints != 2 {
		t.Errorf("week 1 of %d scored %d points, want 2 for a winning two-pick Sunday", newSeason, score.TotalPoints)
	}
}

func TestInitializeClubScoresStopsAtTheSeasonItIsGiven(t *testing.T) {
	store := newClubStore(t)
	store.seedWinningSunday(t)
	scorer := store.newScorer()

	if err := scorer.InitializeClubScores(context.Background(), newSeason-1); err != nil {
		t.Fatalf("InitializeClubScores(%d): %v", newSeason-1, err)
	}

	if score, ok := scorer.GetUserScore(newSeason, 1, member); ok {
		t.Errorf("initializing club scores for %d scored week 1 of %d (%d points); seasons after the current one are not scored", newSeason-1, newSeason, score.TotalPoints)
	}
}
