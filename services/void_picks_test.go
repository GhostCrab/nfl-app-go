package services_test

import (
	"context"
	"testing"

	"nfl-app-go/models"
	"nfl-app-go/services"
)

// Seam 3 tests for Void picks in the pick service: a game postponed or
// cancelled is settled, and every pick on it is void.

// calledOffWeek is week 2 with Thursday's LAR @ SEA still scheduled, Sunday's
// DET @ GB final (DET won on a pick'em line) and Sunday's BUF @ NE in the given
// state. Every game has a line.
func calledOffWeek(state models.GameState) []*models.Game {
	games := lockWeekGames()
	games[0].State, games[0].AwayScore, games[0].HomeScore, games[0].Odds = models.GameStateScheduled, 0, 0, pickEm()
	games[2].State = state
	return games
}

// A pick write checks whether the games the week's scoring waits on have
// settled, and scores them once they have. In week 2 that is Thursday through
// Sunday: Thursday's game and DET @ GB are final, and Sunday's only other game
// is cancelled, so Sunday scores: DET won and the void BUF pick counts toward
// the minimum. The write carries no change, so only that check can score it.
func TestADayWhoseOnlyUnsettledGameIsCancelledStillScores(t *testing.T) {
	store := newClubStore(t)
	games := calledOffWeek(models.GameStateCancelled)
	games[0].State, games[0].AwayScore, games[0].HomeScore = models.GameStateCompleted, 7, 3
	store.seedLockWeek(t, games,
		spreadPick(sunDETatGB, "DET", models.PickResultWin),
		spreadPick(sunBUFatNE, "BUF", models.PickResultVoid))
	picks, scorer := store.newPickService()

	if _, err := picks.UpdateUserPicksForScheduledGames(context.Background(), member, newSeason, 2, sending(
		spreadPick(sunDETatGB, "DET", ""),
		spreadPick(sunBUFatNE, "BUF", ""))); err != nil {
		t.Fatalf("UpdateUserPicksForScheduledGames: %v", err)
	}

	score, ok := scorer.GetUserScore(newSeason, 2, member)
	if !ok || score.TotalPoints != 1 {
		t.Errorf("week 2 score = %+v (found %t); want 1 point from Sunday, its cancelled game settled", score, ok)
	}
}

// An Admin Correction on a postponed or cancelled game can change its pick,
// and the pick it makes is void at once and scores like a Push.
func TestAdminCorrectionOnACalledOffGameMakesAVoidPick(t *testing.T) {
	for _, state := range []models.GameState{models.GameStatePostponed, models.GameStateCancelled} {
		t.Run(string(state), func(t *testing.T) {
			store := newClubStore(t)
			store.seedLockWeek(t, calledOffWeek(state),
				spreadPick(sunDETatGB, "DET", models.PickResultWin),
				spreadPick(sunBUFatNE, "BUF", models.PickResultVoid))
			picks, scorer := store.newPickService()

			if err := picks.CorrectUserPicks(context.Background(), member, newSeason, 2, sending(
				spreadPick(sunDETatGB, "DET", ""),
				spreadPick(sunBUFatNE, "NE", ""),
				spreadPick(thuLARatSEA, "SEA", ""))); err != nil {
				t.Fatalf("CorrectUserPicks: %v", err)
			}

			weekly, err := store.weeklyPicks.FindByUserAndWeek(context.Background(), member, newSeason, 2)
			if err != nil || weekly == nil {
				t.Fatalf("read picks: %v (found %t)", err, weekly != nil)
			}
			for _, p := range weekly.Picks {
				if p.GameID == sunBUFatNE && (p.TeamID != team("NE") || p.Result != models.PickResultVoid) {
					t.Errorf("stored pick on BUF @ NE = %+v; want the corrected NE pick, void", p)
				}
			}
			score, ok := scorer.GetUserScore(newSeason, 2, member)
			if !ok || score.TotalPoints != 1 {
				t.Errorf("week 2 score = %+v (found %t); want 1 point: DET won, the void NE pick counts toward the minimum", score, ok)
			}
		})
	}
}

// A postponed game is past Kickoff: picks on it lock for club members.
func TestPickWritesLeavePicksOnACalledOffGameAsStored(t *testing.T) {
	store := newClubStore(t)
	store.seedLockWeek(t, calledOffWeek(models.GameStatePostponed),
		spreadPick(sunBUFatNE, "BUF", models.PickResultVoid))
	picks, _ := store.newPickService()

	locked, err := picks.UpdateUserPicksForScheduledGames(context.Background(), member, newSeason, 2, sending(
		spreadPick(sunBUFatNE, "NE", "")))
	if err != nil {
		t.Fatalf("UpdateUserPicksForScheduledGames: %v", err)
	}
	if len(locked) != 1 || locked[0].ID != sunBUFatNE {
		t.Errorf("games reported locked = %+v; want BUF @ NE", locked)
	}
	if got := store.storedPicks(t)[sunBUFatNE]; len(got) != 1 || got[0] != team("BUF") {
		t.Errorf("stored picks on BUF @ NE = %v; want the BUF pick as it was", got)
	}
}

// The game list puts games under way first, then scheduled, then final, then
// games called off.
func TestGameListSortsCalledOffGamesLast(t *testing.T) {
	store := newClubStore(t)
	games := calledOffWeek(models.GameStateCancelled) // LAR @ SEA scheduled, DET @ GB final, BUF @ NE cancelled
	games[1].State = models.GameStateInPlay
	store.seedLockWeek(t, games)

	listed, err := services.NewDatabaseGameService(store.games, newSeason).GetGamesBySeason(newSeason)
	if err != nil {
		t.Fatalf("GetGamesBySeason: %v", err)
	}

	var order []int
	for _, g := range listed {
		order = append(order, g.ID)
	}
	if want := []int{sunDETatGB, thuLARatSEA, sunBUFatNE}; len(order) != 3 || order[0] != want[0] || order[1] != want[1] || order[2] != want[2] {
		t.Errorf("game order = %v; want %v: in play, scheduled, cancelled", order, want)
	}
}
