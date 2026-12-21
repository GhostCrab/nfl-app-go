package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"nfl-app-go/models"
)

// fakeMemberPicks serves one season's games and picks for two members.
type fakeMemberPicks struct {
	games []models.Game
	picks []models.Pick
}

func (f fakeMemberPicks) GetGamesBySeason(season int) ([]models.Game, error) {
	if season == 2026 {
		return f.games, nil
	}
	return nil, nil
}

func (f fakeMemberPicks) GetPicksForAnalytics(ctx context.Context, season int) ([]models.Pick, error) {
	if season == 2026 {
		return f.picks, nil
	}
	return nil, nil
}

func (f fakeMemberPicks) GetAllUsers() ([]models.User, error) {
	return []models.User{{ID: 1, Name: "Member One"}, {ID: 2, Name: "Member Two"}}, nil
}

// The club member table and the grid render with graded picks only, and the
// grid's All | Spread | Over/under | Against buttons switch it without a
// request. The table names the team each member most often picked against.
func TestAnalyticsClubMembersRender(t *testing.T) {
	game := func(id, week int, kickoff string, state models.GameState) models.Game {
		return models.Game{ID: id, Season: 2026, Week: week, Date: analyticsPacific(t, kickoff), Away: "GB", Home: "DET",
			State: state, AwayScore: 20, HomeScore: 30, Odds: &models.Odds{Spread: -3, OU: 44.5}}
	}
	det, _ := models.ESPNTeamID("DET")
	data := fakeMemberPicks{
		games: []models.Game{game(1, 1, "2026-09-13 10:00", models.GameStateCompleted), game(2, 2, "2026-09-20 10:00", models.GameStateScheduled)},
		picks: []models.Pick{
			{UserID: 1, GameID: 1, TeamID: det, PickType: models.PickTypeSpread, Result: models.PickResultWin},
			{UserID: 1, GameID: 1, TeamID: 99, PickType: models.PickTypeOverUnder, Result: models.PickResultWin},
			{UserID: 2, GameID: 2, TeamID: det, PickType: models.PickTypeSpread, Result: models.PickResultPending},
		},
	}
	models.RegisterSchedule(2026, data.games)
	h := NewAnalyticsHandler(analyticsTemplates(t), data, data, data, passVisibility{}, 2026)
	h.SetClock(func() time.Time { return analyticsPacific(t, "2026-09-16 12:00") })

	rec := httptest.NewRecorder()
	h.ShowAnalytics(rec, httptest.NewRequest(http.MethodGet, "/analytics?season=2026&week=2", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`id="an-members"`, `href="#an-members"`, "Member One", "Game Days hit",
		`type="radio"`, ">All<", ">Spread<", ">Over/under<", ">Against<", `id="anm-p-against"`,
		"Most picked against", "GB</span> <small>1 pick · 1-0</small>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	// Each grid button needs a CSS rule showing its pane, or picking it shows
	// nothing.
	keys := regexp.MustCompile(`id="anm-k-(\w+)"`).FindAllStringSubmatch(body, -1)
	if len(keys) != 4 {
		t.Errorf("page has %d grid buttons; want 4", len(keys))
	}
	for _, k := range keys {
		if rule := "#anm-k-" + k[1] + ":checked ~ #anm-p-" + k[1]; !strings.Contains(body, rule) {
			t.Errorf("no CSS rule %q shows the %s grid", rule, k[1])
		}
	}
	// Member One has a row in the table and in each of the four grids;
	// Member Two, with only a pending pick, has a table row only.
	if n := strings.Count(body, "Member One"); n != 5 {
		t.Errorf("Member One shows %d times; want 5 (table and four grids)", n)
	}
	if n := strings.Count(body, "Member Two"); n != 1 {
		t.Errorf("Member Two shows %d times; want 1 (a table row, no grid row)", n)
	}
}

// section cuts one section of the page out of its HTML, by id.
func section(t *testing.T, body, id string) string {
	t.Helper()
	start := strings.Index(body, `<section id="`+id+`"`)
	if start < 0 {
		t.Fatalf("page has no section %q", id)
	}
	end := strings.Index(body[start:], "</section>")
	if end < 0 {
		t.Fatalf("section %q never closes", id)
	}
	return body[start : start+end]
}

// Going into week 1 the club tables count last season's graded picks and say
// so with the team records' label.
func TestAnalyticsClubTablesGoingIntoWeek1UseLastSeason(t *testing.T) {
	det, _ := models.ESPNTeamID("DET")
	data := fakeAnalyticsData{
		games: map[int][]models.Game{
			2025: {{ID: 1, Season: 2025, Week: 3, Date: analyticsPacific(t, "2025-09-21 10:00"), Away: "GB", Home: "DET",
				State: models.GameStateCompleted, AwayScore: 10, HomeScore: 30, Odds: &models.Odds{Spread: -3, OU: 44}}},
			2026: {{ID: 2, Season: 2026, Week: 1, Date: analyticsPacific(t, "2026-09-13 10:00"), Away: "GB", Home: "DET",
				State: models.GameStateScheduled, Odds: &models.Odds{Spread: -3, OU: 44}}},
		},
		picks: map[int][]models.Pick{2025: {{UserID: 0, GameID: 1, TeamID: det, PickType: models.PickTypeSpread, Result: models.PickResultWin}}},
	}
	models.RegisterSchedule(2026, data.games[2026])
	h := NewAnalyticsHandler(analyticsTemplates(t), data, data, data, passVisibility{}, 2026)
	h.SetClock(func() time.Time { return analyticsPacific(t, "2026-09-01 12:00") })

	rec := httptest.NewRecorder()
	h.ShowAnalytics(rec, httptest.NewRequest(http.MethodGet, "/analytics?season=2026&week=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	members := section(t, body, "an-members")
	if n := strings.Count(members, "Last season · 2025 final"); n != 2 {
		t.Errorf("club member tables carry the last-season label %d times; want 2 (table and grid)", n)
	}
	if !strings.Contains(members, "100% <small>1-0</small>") {
		t.Errorf("member table lacks last season's 1-0 spread record")
	}
	if teams := section(t, body, "an-teams"); !strings.Contains(teams, "Last season · 2025 final") || !strings.Contains(teams, "<td>1-0</td>") {
		t.Errorf("teams table lacks the last-season label or the club's 1-0 on DET")
	}
}
