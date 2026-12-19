package analytics

import (
	"testing"

	"nfl-app-go/models"
)

// Covers are graded against the Locked Line: KC -3.5 at home wins 24-20, so KC
// covers by 0.5 and BUF misses by 0.5; 44 points against 44.5 is an under.
func TestTeamGamesGradeEachSideAgainstTheLockedLine(t *testing.T) {
	g := final(t, 1, 2026, 1, "2026-09-13 13:25", "BUF", 20, "KC", 24, -3.5, 44.5)
	byTeam := TeamGames([]models.Game{g})

	kc, buf := byTeam["KC"], byTeam["BUF"]
	if len(kc) != 1 || len(buf) != 1 {
		t.Fatalf("got %d KC and %d BUF games; want 1 each", len(kc), len(buf))
	}
	if kc[0].CoverMargin != 0.5 || !kc[0].Home || !kc[0].Favorite() || kc[0].Opp != "BUF" {
		t.Errorf("KC = %+v; want home favorite covering by 0.5 against BUF", kc[0])
	}
	if buf[0].CoverMargin != -0.5 || buf[0].Home || !buf[0].Underdog() || buf[0].Spread != 3.5 {
		t.Errorf("BUF = %+v; want road underdog at +3.5 missing by 0.5", buf[0])
	}
	if kc[0].TotalMargin != -0.5 || buf[0].TotalMargin != -0.5 {
		t.Errorf("total margins %v, %v; want -0.5 (an under) for both", kc[0].TotalMargin, buf[0].TotalMargin)
	}
}

// Only completed games with a line count: an unfinished game, a postponed one
// and a game that never got a line are left out.
func TestTeamGamesSkipGamesWithNoGradedResult(t *testing.T) {
	noLine := final(t, 3, 2026, 1, "2026-09-13 10:00", "NYJ", 10, "NE", 13, 0, 0)
	noLine.Odds = nil
	postponed := final(t, 4, 2026, 1, "2026-09-13 10:00", "CLE", 0, "PIT", 0, -3, 40)
	postponed.State = models.GameStatePostponed
	games := []models.Game{
		scheduled(t, 2, 2026, 1, "2026-09-14 17:15", "DAL", "NYG", 2.5, 45),
		noLine, postponed,
	}
	if got := TeamGames(games); len(got) != 0 {
		t.Errorf("TeamGames = %v; want none", got)
	}
}

// Washington is WSH in ESPN data and WAS in older data: both are one team.
func TestTeamGamesTreatWASAndWSHAsOneTeam(t *testing.T) {
	games := []models.Game{
		final(t, 1, 2024, 3, "2024-09-22 10:00", "WAS", 20, "DAL", 17, -3, 44),
		final(t, 2, 2026, 3, "2026-09-27 10:00", "NYG", 14, "WSH", 21, -3, 44),
	}
	if got := len(TeamGames(games)["WSH"]); got != 2 {
		t.Errorf("WSH has %d games; want 2", got)
	}
}

// A record lists covers, non-covers and pushes; its % leaves pushes out.
func TestRecordPercentLeavesPushesOut(t *testing.T) {
	var r Record
	for _, m := range []float64{3, 0.5, -7, 0, 0} {
		r.Add(m)
	}
	if r.String() != "2-1-2" || r.PctInt() != 67 || r.Decided() != 3 {
		t.Errorf("record %s, %d%%, %d decided; want 2-1-2, 67%%, 3", r, r.PctInt(), r.Decided())
	}
	if (Record{W: 3, L: 1}).String() != "3-1" {
		t.Errorf("a record with no pushes reads %q; want 3-1", Record{W: 3, L: 1})
	}
}
