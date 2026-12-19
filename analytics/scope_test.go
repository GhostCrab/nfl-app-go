package analytics

import (
	"sort"
	"testing"

	"nfl-app-go/models"
)

func gameIDs(games []models.Game) []int {
	var ids []int
	for _, g := range games {
		ids = append(ids, g.ID)
	}
	sort.Ints(ids)
	return ids
}

func sameIDs(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func scopeGames(t *testing.T) map[int][]models.Game {
	t.Helper()
	return map[int][]models.Game{
		2024: {final(t, 240, 2024, 10, "2024-11-10 10:00", "DET", 24, "GB", 20, -1, 45)},
		2025: {
			final(t, 251, 2025, 1, "2025-09-07 10:00", "DET", 17, "GB", 27, 1.5, 47),
			final(t, 2518, 2025, 18, "2026-01-04 13:25", "GB", 20, "DET", 30, -3, 49),
		},
		2026: {
			final(t, 261, 2026, 1, "2026-09-13 10:00", "GB", 20, "DET", 23, -2.5, 48),
			final(t, 262, 2026, 2, "2026-09-20 10:00", "DET", 13, "CHI", 16, -1, 44),
			scheduled(t, 264, 2026, 3, "2026-09-28 17:15", "MIN", "GB", -3, 45),
			final(t, 263, 2026, 3, "2026-09-27 10:00", "DET", 31, "MIN", 21, 2, 46),
			scheduled(t, 2618, 2026, 18, "2027-01-10 10:00", "DET", "GB", -1, 47),
		},
	}
}

// Going into week 3, records count weeks 1 and 2: week 3's finished Sunday
// game does not count, and the week's games are week 3's in kickoff order.
func TestScopeGoingIntoAWeekCountsOnlyEarlierWeeks(t *testing.T) {
	s := NewScope(Inputs{Moment: Moment{Season: 2026, Week: 3}, Games: scopeGames(t), Now: pacific(t, "2026-09-28 12:00")})
	if got := gameIDs(s.RecordGames); !sameIDs(got, []int{261, 262}) {
		t.Errorf("record games %v; want [261 262]", got)
	}
	if len(s.WeekGames) != 2 || s.WeekGames[0].ID != 263 || s.WeekGames[1].ID != 264 {
		t.Errorf("week games %v; want 263 then 264", gameIDs(s.WeekGames))
	}
	if got := gameIDs(s.PrevSeasonGames); !sameIDs(got, []int{251, 2518}) {
		t.Errorf("last season games %v; want 2025's", got)
	}
}

// Going into week 1, records are last season's final records.
func TestScopeGoingIntoWeekOneUsesLastSeasonFinal(t *testing.T) {
	s := NewScope(Inputs{Moment: Moment{Season: 2026, Week: 1}, Games: scopeGames(t), Now: pacific(t, "2026-09-01 12:00")})
	if got := gameIDs(s.RecordGames); !sameIDs(got, []int{251, 2518}) {
		t.Errorf("record games %v; want 2025's [251 2518]", got)
	}
	if s.RecordsLabel() != "Last season · 2025 final" {
		t.Errorf("records label %q; want %q", s.RecordsLabel(), "Last season · 2025 final")
	}
	if got := gameIDs(s.WeekGames); !sameIDs(got, []int{261}) {
		t.Errorf("week games %v; want [261]", got)
	}
}

// Season Final counts every week and lists no games.
func TestScopeSeasonFinalCountsEveryWeek(t *testing.T) {
	s := NewScope(Inputs{Moment: Moment{Season: 2026, Final: true}, Games: scopeGames(t), Now: pacific(t, "2027-02-01 12:00")})
	if got := gameIDs(s.RecordGames); !sameIDs(got, []int{261, 262, 263}) {
		t.Errorf("record games %v; want every graded 2026 game", got)
	}
	if len(s.WeekGames) != 0 {
		t.Errorf("week games %v; want none at Season Final", gameIDs(s.WeekGames))
	}
}

// Club picks in scope are graded ones from counted weeks only, so nothing shows
// a pick before its Reveal Time. A Void pick stays (Game Days need it) only
// once its game's posted start has passed.
func TestScopePicksAreGradedAndFromCountedWeeks(t *testing.T) {
	games := scopeGames(t)
	voidLate := models.Game{ID: 265, Season: 2026, Week: 2, Date: pacific(t, "2026-09-30 10:00"), Away: "NYG", Home: "DAL", State: models.GameStatePostponed}
	voidPlayed := models.Game{ID: 266, Season: 2026, Week: 2, Date: pacific(t, "2026-09-20 10:00"), Away: "NE", Home: "MIA", State: models.GameStatePostponed}
	games[2026] = append(games[2026], voidLate, voidPlayed)
	picks := []models.Pick{
		{UserID: 0, Season: 2026, Week: 1, GameID: 261, Result: models.PickResultWin},
		{UserID: 0, Season: 2026, Week: 2, GameID: 262, Result: models.PickResultLoss},
		{UserID: 1, Season: 2026, Week: 2, GameID: 262, Result: models.PickResultPending},
		{UserID: 1, Season: 2026, Week: 2, GameID: 265, Result: models.PickResultVoid},
		{UserID: 1, Season: 2026, Week: 2, GameID: 266, Result: models.PickResultVoid},
		{UserID: 1, Season: 2026, Week: 3, GameID: 263, Result: models.PickResultWin},
		{UserID: 1, Season: 2026, Week: 2, GameID: 999, Result: models.PickResultWin},
	}
	s := NewScope(Inputs{Moment: Moment{Season: 2026, Week: 3}, Games: games, Picks: picks, Now: pacific(t, "2026-09-28 12:00")})
	var got []int
	for _, p := range s.Picks {
		got = append(got, p.GameID)
	}
	if !sameIDs(got, []int{261, 262, 266}) {
		t.Errorf("picks in scope on games %v; want [261 262 266]", got)
	}
}
