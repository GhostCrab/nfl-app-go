package services_test

import (
	"context"
	"testing"
	"time"

	"nfl-app-go/models"
)

// Seam 3 tests for games off the board: once a week's Locked Line has taken
// effect, a game in it with no line cannot be picked. The pick service refuses
// it the way it refuses a game past Kickoff.

// sunMIAatNYJ is a week-2 game ESPN added with no line.
const sunMIAatNYJ = 805

// Week 2 of newSeason opens Thursday, September 16, so its Locked Line takes
// effect Wednesday, September 15 at 10 PM PT.
func week2Clock(day, hour int) func() time.Time {
	at := time.Date(newSeason, time.September, day, hour, 0, 0, 0, models.GetPacificTimeLocation())
	return func() time.Time { return at }
}

func offTheBoardWeek() []*models.Game {
	games := lockWeekGames()
	return append(games, &models.Game{ID: sunMIAatNYJ, Season: newSeason, Week: 2, Away: "MIA", Home: "NYJ",
		Date: time.Date(newSeason, time.September, 19, 10, 0, 0, 0, models.GetPacificTimeLocation()), State: models.GameStateScheduled})
}

func TestPickWritesRefuseAGameWithNoLineAfterTheLockedLine(t *testing.T) {
	store := newClubStore(t)
	store.seedLockWeek(t, offTheBoardWeek())
	picks, _ := store.newPickService()
	picks.SetClock(week2Clock(16, 9)) // Thursday morning: the Locked Line has taken effect

	refused, err := picks.UpdateUserPicksForScheduledGames(context.Background(), member, newSeason, 2, sending(
		spreadPick(sunMIAatNYJ, "MIA", ""),
		spreadPick(sunBUFatNE, "BUF", "")))
	if err != nil {
		t.Fatalf("UpdateUserPicksForScheduledGames: %v", err)
	}

	if len(refused) != 1 || refused[0].ID != sunMIAatNYJ {
		t.Errorf("games reported refused = %+v; want only MIA @ NYJ, off the board", refused)
	}
	stored := store.storedPicks(t)
	if got := stored[sunMIAatNYJ]; len(got) != 0 {
		t.Errorf("stored picks on MIA @ NYJ = %v; want none", got)
	}
	if got := stored[sunBUFatNE]; len(got) != 1 || got[0] != team("BUF") {
		t.Errorf("stored picks on BUF @ NE = %v; want the BUF pick, the game has a line", got)
	}
}

func TestPickWritesAcceptAGameWithNoLineYetBeforeTheLockedLine(t *testing.T) {
	store := newClubStore(t)
	store.seedLockWeek(t, offTheBoardWeek())
	picks, _ := store.newPickService()
	picks.SetClock(week2Clock(15, 9)) // Wednesday morning: lines can still post

	refused, err := picks.UpdateUserPicksForScheduledGames(context.Background(), member, newSeason, 2, sending(
		spreadPick(sunMIAatNYJ, "MIA", "")))
	if err != nil {
		t.Fatalf("UpdateUserPicksForScheduledGames: %v", err)
	}

	if len(refused) != 0 {
		t.Errorf("games reported refused = %+v; want none before the Locked Line", refused)
	}
	if got := store.storedPicks(t)[sunMIAatNYJ]; len(got) != 1 || got[0] != team("MIA") {
		t.Errorf("stored picks on MIA @ NYJ = %v; want the MIA pick", got)
	}
}

// A pick made before the Locked Line on a game that never got a line stays as
// it was once the game is off the board, as a pick past Kickoff does.
func TestPickWritesLeaveAStoredPickOnAGameOffTheBoardAsStored(t *testing.T) {
	store := newClubStore(t)
	store.seedLockWeek(t, offTheBoardWeek(), spreadPick(sunMIAatNYJ, "MIA", models.PickResultPending))
	picks, _ := store.newPickService()
	picks.SetClock(week2Clock(16, 9))

	if _, err := picks.UpdateUserPicksForScheduledGames(context.Background(), member, newSeason, 2, sending(
		spreadPick(sunBUFatNE, "BUF", ""))); err != nil {
		t.Fatalf("UpdateUserPicksForScheduledGames: %v", err)
	}

	if got := store.storedPicks(t)[sunMIAatNYJ]; len(got) != 1 || got[0] != team("MIA") {
		t.Errorf("stored picks on MIA @ NYJ = %v; want the MIA pick as it was", got)
	}
}

// An Admin Correction can pick any game of the week, off the board included.
func TestAdminCorrectionCanPickAGameOffTheBoard(t *testing.T) {
	store := newClubStore(t)
	store.seedLockWeek(t, offTheBoardWeek())
	picks, _ := store.newPickService()
	picks.SetClock(week2Clock(16, 9))

	if err := picks.CorrectUserPicks(context.Background(), member, newSeason, 2, sending(
		spreadPick(sunMIAatNYJ, "NYJ", ""))); err != nil {
		t.Fatalf("CorrectUserPicks: %v", err)
	}

	if got := store.storedPicks(t)[sunMIAatNYJ]; len(got) != 1 || got[0] != team("NYJ") {
		t.Errorf("stored picks on MIA @ NYJ = %v; want the corrected NYJ pick", got)
	}
}
