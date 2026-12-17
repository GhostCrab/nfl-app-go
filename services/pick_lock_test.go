package services_test

import (
	"context"
	"testing"
	"time"

	"nfl-app-go/models"
)

// Seam 3 tests for the Kickoff lock: the pick service over a throwaway
// database. A pick on a game can be made, changed or removed only while the
// game's reported state is scheduled, except through an Admin Correction.

// The week-2 games of newSeason. Thursday's LAR @ SEA is under way, Sunday's
// DET @ GB is final, and Sunday's BUF @ NE is still scheduled, with a line.
const (
	thuLARatSEA = 801
	sunDETatGB  = 802
	sunBUFatNE  = 803
)

// pickEm is a line with no spread, so a Spread Pick wins with the team that
// wins the game. A completed game without a line grades pending.
func pickEm() *models.Odds { return &models.Odds{Spread: 0, OU: 44.5} }

func lockWeekGames() []*models.Game {
	at := func(day, hour int) time.Time {
		return time.Date(newSeason, time.September, day, hour, 0, 0, 0, models.GetPacificTimeLocation())
	}
	return []*models.Game{
		{ID: thuLARatSEA, Season: newSeason, Week: 2, Away: "LAR", Home: "SEA", Date: at(16, 17), State: models.GameStateInPlay, AwayScore: 7, HomeScore: 3},
		{ID: sunDETatGB, Season: newSeason, Week: 2, Away: "DET", Home: "GB", Date: at(19, 10), State: models.GameStateCompleted, AwayScore: 27, HomeScore: 20, Odds: pickEm()},
		{ID: sunBUFatNE, Season: newSeason, Week: 2, Away: "BUF", Home: "NE", Date: at(19, 13), State: models.GameStateScheduled, Odds: pickEm()},
	}
}

func (c clubStore) seedLockWeek(t *testing.T, games []*models.Game, picks ...models.Pick) {
	t.Helper()
	if err := c.members.CreateUser(&models.User{ID: member, Name: "Member Zero", Email: "member0@example.test"}); err != nil {
		t.Fatalf("seed member: %v", err)
	}
	if err := c.games.BulkUpsertGames(games); err != nil {
		t.Fatalf("seed games: %v", err)
	}
	if len(picks) == 0 {
		return
	}
	weekly := &models.WeeklyPicks{UserID: member, Season: newSeason, Week: 2, Picks: picks}
	if err := c.weeklyPicks.Upsert(context.Background(), weekly); err != nil {
		t.Fatalf("seed picks: %v", err)
	}
}

// spreadPick is the member's Spread Pick on a game for the given team.
func spreadPick(gameID int, abbr string, result models.PickResult) models.Pick {
	teamID, ok := models.ESPNTeamID(abbr)
	if !ok {
		panic("unknown team " + abbr)
	}
	return models.Pick{UserID: member, Season: newSeason, Week: 2, GameID: gameID, TeamID: teamID, PickType: models.PickTypeSpread, Result: result}
}

func overPick(gameID int, result models.PickResult) models.Pick {
	teamID, _ := models.OverUnderLegacyTeamID("over")
	return models.Pick{UserID: member, Season: newSeason, Week: 2, GameID: gameID, TeamID: teamID, PickType: models.PickTypeOverUnder, Result: result}
}

func sending(picks ...models.Pick) []*models.Pick {
	out := make([]*models.Pick, len(picks))
	for i := range picks {
		p := picks[i]
		p.Result = models.PickResultPending
		out[i] = &p
	}
	return out
}

// storedPicks reads the member's stored week-2 picks, keyed by game, with the
// team ID of each pick on it.
func (c clubStore) storedPicks(t *testing.T) map[int][]int {
	t.Helper()
	weekly, err := c.weeklyPicks.FindByUserAndWeek(context.Background(), member, newSeason, 2)
	if err != nil {
		t.Fatalf("read picks: %v", err)
	}
	out := map[int][]int{}
	if weekly == nil {
		return out
	}
	for _, p := range weekly.Picks {
		out[p.GameID] = append(out[p.GameID], p.TeamID)
	}
	return out
}

func team(abbr string) int {
	id, _ := models.ESPNTeamID(abbr)
	return id
}

func TestPickWritesLeavePicksOnGamesPastKickoffAsStored(t *testing.T) {
	store := newClubStore(t)
	store.seedLockWeek(t, lockWeekGames(),
		spreadPick(thuLARatSEA, "LAR", models.PickResultPending),
		spreadPick(sunDETatGB, "DET", models.PickResultWin))
	picks, _ := store.newPickService()

	locked, err := picks.UpdateUserPicksForScheduledGames(context.Background(), member, newSeason, 2, sending(
		spreadPick(thuLARatSEA, "SEA", ""),
		spreadPick(sunBUFatNE, "BUF", "")))
	if err != nil {
		t.Fatalf("UpdateUserPicksForScheduledGames: %v", err)
	}

	if len(locked) != 1 || locked[0].ID != thuLARatSEA {
		t.Errorf("games reported locked = %+v; want only LAR @ SEA, the game past Kickoff the write carried a pick on", locked)
	}
	stored := store.storedPicks(t)
	want := map[int][]int{thuLARatSEA: {team("LAR")}, sunDETatGB: {team("DET")}, sunBUFatNE: {team("BUF")}}
	for game, teams := range want {
		if got := stored[game]; len(got) != 1 || got[0] != teams[0] {
			t.Errorf("stored picks on game %d = %v; want %v", game, got, teams)
		}
	}
}

// Kickoff follows the reported state, not the posted start time: during a
// weather delay a member can still pick a game whose posted time has passed.
func TestPickWritesAcceptAPickPastThePostedStartTimeBeforeKickoff(t *testing.T) {
	store := newClubStore(t)
	games := lockWeekGames()
	games[2].Date = time.Date(2026, time.September, 13, 10, 0, 0, 0, models.GetPacificTimeLocation()) // BUF @ NE: posted time long past, still scheduled
	store.seedLockWeek(t, games)
	picks, _ := store.newPickService()

	locked, err := picks.UpdateUserPicksForScheduledGames(context.Background(), member, newSeason, 2, sending(
		spreadPick(sunBUFatNE, "NE", "")))
	if err != nil {
		t.Fatalf("UpdateUserPicksForScheduledGames: %v", err)
	}

	if len(locked) != 0 {
		t.Errorf("games reported locked = %+v; want none, BUF @ NE is still scheduled", locked)
	}
	if got := store.storedPicks(t)[sunBUFatNE]; len(got) != 1 || got[0] != team("NE") {
		t.Errorf("stored picks on BUF @ NE = %v; want the NE pick", got)
	}
}

func TestAdminCorrectionMakesChangesAndRemovesPicksPastKickoff(t *testing.T) {
	store := newClubStore(t)
	store.seedLockWeek(t, lockWeekGames(),
		spreadPick(thuLARatSEA, "LAR", models.PickResultPending),
		overPick(sunDETatGB, models.PickResultWin))
	picks, _ := store.newPickService()

	// Change LAR to SEA on the game under way, remove the Over on the final
	// game, and make a DET pick on it.
	err := picks.CorrectUserPicks(context.Background(), member, newSeason, 2, sending(
		spreadPick(thuLARatSEA, "SEA", ""),
		spreadPick(sunDETatGB, "DET", "")))
	if err != nil {
		t.Fatalf("CorrectUserPicks: %v", err)
	}

	stored := store.storedPicks(t)
	if got := stored[thuLARatSEA]; len(got) != 1 || got[0] != team("SEA") {
		t.Errorf("stored picks on LAR @ SEA = %v; want the corrected SEA pick", got)
	}
	if got := stored[sunDETatGB]; len(got) != 1 || got[0] != team("DET") {
		t.Errorf("stored picks on DET @ GB = %v; want only the DET pick, the Over removed", got)
	}
}

// seedWinningSunday's week 1 scores 2 points: DET and BUF both won on Sunday.
// Correcting BUF to NE, a loss, zeroes that Daily Parlay.
func TestAdminCorrectionOnAFinalGameRescoresTheDailyParlay(t *testing.T) {
	store := newClubStore(t)
	store.seedWinningSunday(t)
	picks, scorer := store.newPickService()
	if err := scorer.InitializeClubScores(context.Background(), newSeason); err != nil {
		t.Fatalf("InitializeClubScores: %v", err)
	}

	corrected := []*models.Pick{
		{UserID: member, Season: newSeason, Week: 1, GameID: 701, TeamID: team("DET"), PickType: models.PickTypeSpread, Result: models.PickResultPending},
		{UserID: member, Season: newSeason, Week: 1, GameID: 702, TeamID: team("NE"), PickType: models.PickTypeSpread, Result: models.PickResultPending},
	}
	if err := picks.CorrectUserPicks(context.Background(), member, newSeason, 1, corrected); err != nil {
		t.Fatalf("CorrectUserPicks: %v", err)
	}

	weekly, err := store.weeklyPicks.FindByUserAndWeek(context.Background(), member, newSeason, 1)
	if err != nil || weekly == nil {
		t.Fatalf("read week 1 picks: %v (found %t)", err, weekly != nil)
	}
	for _, p := range weekly.Picks {
		if p.GameID == 702 && (p.TeamID != team("NE") || p.Result != models.PickResultLoss) {
			t.Errorf("stored pick on BUF @ NE = %+v; want NE graded a loss at once", p)
		}
	}
	score, ok := scorer.GetUserScore(newSeason, 1, member)
	if !ok || score.TotalPoints != 0 {
		t.Errorf("week 1 score after correcting BUF to NE = %+v (found %t); want 0 points, the Daily Parlay lost", score, ok)
	}
}

// Removing both Sunday picks, with nothing sent in their place, still
// re-scores the week: the change touches final games through the stored picks.
// Monday's game is still scheduled, so the week's games are not all final.
func TestAdminCorrectionRemovingPicksOnFinalGamesRescoresTheDailyParlay(t *testing.T) {
	store := newClubStore(t)
	store.seedWinningSunday(t)
	monday := &models.Game{ID: 703, Season: newSeason, Week: 1, Away: "CHI", Home: "MIN",
		Date: time.Date(newSeason, time.September, 13, 17, 15, 0, 0, models.GetPacificTimeLocation()), State: models.GameStateScheduled}
	if err := store.games.BulkUpsertGames([]*models.Game{monday}); err != nil {
		t.Fatalf("seed game: %v", err)
	}
	picks, scorer := store.newPickService()
	if err := scorer.InitializeClubScores(context.Background(), newSeason); err != nil {
		t.Fatalf("InitializeClubScores: %v", err)
	}

	if err := picks.CorrectUserPicks(context.Background(), member, newSeason, 1, nil); err != nil {
		t.Fatalf("CorrectUserPicks: %v", err)
	}

	if score, ok := scorer.GetUserScore(newSeason, 1, member); ok && score.TotalPoints != 0 {
		t.Errorf("week 1 score after removing both Sunday picks = %d points; want 0, no Daily Parlay is left", score.TotalPoints)
	}
}

// A correction adding picks on final games, where the member had none, grades
// them at once and scores the Daily Parlay they make.
func TestAdminCorrectionAddingPicksOnFinalGamesScoresThem(t *testing.T) {
	store := newClubStore(t)
	store.seedLockWeek(t, lockWeekGames())
	sunday := &models.Game{ID: 804, Season: newSeason, Week: 2, Away: "KC", Home: "DEN",
		Date: time.Date(newSeason, time.September, 19, 13, 25, 0, 0, models.GetPacificTimeLocation()), State: models.GameStateCompleted, AwayScore: 24, HomeScore: 10, Odds: pickEm()}
	if err := store.games.BulkUpsertGames([]*models.Game{sunday}); err != nil {
		t.Fatalf("seed game: %v", err)
	}
	picks, scorer := store.newPickService()
	if err := scorer.InitializeClubScores(context.Background(), newSeason); err != nil {
		t.Fatalf("InitializeClubScores: %v", err)
	}

	// DET won 27-20 and KC won 24-10 on Sunday.
	if err := picks.CorrectUserPicks(context.Background(), member, newSeason, 2, sending(
		spreadPick(sunDETatGB, "DET", ""),
		spreadPick(804, "KC", ""))); err != nil {
		t.Fatalf("CorrectUserPicks: %v", err)
	}

	score, ok := scorer.GetUserScore(newSeason, 2, member)
	if !ok || score.TotalPoints != 2 {
		t.Errorf("week 2 score after adding DET and KC = %+v (found %t); want 2 points, both picks won", score, ok)
	}
}

// A pick on a game outside the week is neither written nor reported locked;
// a stored pick on such a game (one moved to another week) stays.
func TestPickWritesIgnorePicksOnGamesOutsideTheWeek(t *testing.T) {
	store := newClubStore(t)
	moved := spreadPick(990, "DAL", models.PickResultPending)
	store.seedLockWeek(t, lockWeekGames(), moved)
	picks, _ := store.newPickService()

	locked, err := picks.UpdateUserPicksForScheduledGames(context.Background(), member, newSeason, 2, sending(
		spreadPick(990, "PHI", ""),
		spreadPick(991, "NYG", "")))
	if err != nil {
		t.Fatalf("UpdateUserPicksForScheduledGames: %v", err)
	}

	if len(locked) != 0 {
		t.Errorf("games reported locked = %+v; want none, the picks were on games outside the week", locked)
	}
	stored := store.storedPicks(t)
	if got := stored[990]; len(got) != 1 || got[0] != team("DAL") {
		t.Errorf("stored picks on game 990 = %v; want the DAL pick as it was", got)
	}
	if got := stored[991]; len(got) != 0 {
		t.Errorf("stored picks on game 991 = %v; want none", got)
	}
}
