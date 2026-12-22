package handlers_test

import (
	"context"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"nfl-app-go/handlers"
	"nfl-app-go/models"
	tmpl "nfl-app-go/templates"
)

// Seam 3 tests for the site's pick form and submission under the Kickoff lock:
// the real handler over real services and a throwaway database, driven through
// HTTP the way the browser drives it.

const (
	season      = 2027
	week        = 2
	memberID    = 1
	thuLARatSEA = 801
	sunBUFatNE  = 803
)

// pickSite is a clubSite serving the pick form and submission.
type pickSite struct {
	clubSite
	handler *handlers.PickManagementHandler
}

// newPickSite serves the pick form on one clock for the form and the pick
// service alike, with Member One seeded.
func newPickSite(t *testing.T, now func() time.Time) pickSite {
	t.Helper()
	club := newClubSite(t, now)
	club.seedMember(t, memberID, "Member One")
	handler := handlers.NewPickManagementHandler(parseTemplates(t), club.gameService, club.wired.Picks, nil, nil, now)
	return pickSite{clubSite: club, handler: handler}
}

// parseTemplates parses the site's templates the way main does.
func parseTemplates(t *testing.T) *template.Template {
	t.Helper()
	templates, err := template.New("").Funcs(tmpl.GetTemplateFuncs()).ParseGlob("../templates/*.html")
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}
	if templates, err = templates.ParseGlob("../templates/partials/*.html"); err != nil {
		t.Fatalf("parse partial templates: %v", err)
	}
	return templates
}

// seedWeek stores the week's games and the member's picks.
func (s pickSite) seedWeek(t *testing.T, games []*models.Game, picks ...models.Pick) {
	t.Helper()
	s.seedGames(t, games...)
	if len(picks) > 0 {
		s.seedPicks(t, memberID, picks...)
	}
}

// storedTeams reads the member's stored picks on a game as team IDs.
func (s pickSite) storedTeams(t *testing.T, gameID int) []int {
	t.Helper()
	weekly, err := s.weeklyPicks.FindByUserAndWeek(context.Background(), memberID, season, week)
	if err != nil {
		t.Fatalf("read picks: %v", err)
	}
	var out []int
	if weekly != nil {
		for _, p := range weekly.Picks {
			if p.GameID == gameID {
				out = append(out, p.TeamID)
			}
		}
	}
	return out
}

func asMember(r *http.Request) *http.Request {
	return signedInAs(r, memberID)
}

func team(abbr string) int {
	id, _ := models.ESPNTeamID(abbr)
	return id
}

// postedAt is a posted start time long past, in September 2026.
func postedAt(day, hour int) time.Time {
	return time.Date(2026, time.September, day, hour, 0, 0, 0, models.GetPacificTimeLocation())
}

// lockWeek is LAR @ SEA under way and BUF @ NE scheduled with a line, both
// with posted start times in the past: BUF @ NE is delayed.
func lockWeek() []*models.Game {
	return []*models.Game{
		{ID: thuLARatSEA, Season: season, Week: week, Away: "LAR", Home: "SEA", Date: postedAt(10, 17), State: models.GameStateInPlay},
		{ID: sunBUFatNE, Season: season, Week: week, Away: "BUF", Home: "NE", Date: postedAt(13, 10), State: models.GameStateScheduled, Odds: &models.Odds{Spread: -3, OU: 44.5}},
	}
}

func TestSiteSubmissionSavesUnlockedPicksAndNamesGamesPastKickoff(t *testing.T) {
	site := newPickSite(t, time.Now)
	site.seedWeek(t, lockWeek(), models.Pick{UserID: memberID, Season: season, Week: week, GameID: thuLARatSEA, TeamID: team("LAR"), PickType: models.PickTypeSpread, Result: models.PickResultPending})

	form := url.Values{
		"season":        {"2027"},
		"week":          {"2"},
		"pick-801-home": {"1"}, // SEA, on the game under way: a hand-crafted post
		"pick-803-away": {"1"}, // BUF
	}
	req := httptest.NewRequest(http.MethodPost, "/submit-picks", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	site.handler.SubmitPicks(rec, asMember(req))

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %q; want 200", rec.Code, rec.Body.String())
	}
	if got := site.storedTeams(t, thuLARatSEA); len(got) != 1 || got[0] != team("LAR") {
		t.Errorf("stored picks on LAR @ SEA = %v; want the LAR pick as it was", got)
	}
	if got := site.storedTeams(t, sunBUFatNE); len(got) != 1 || got[0] != team("BUF") {
		t.Errorf("stored picks on BUF @ NE = %v; want the BUF pick, the game is still scheduled", got)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Saved 1 pick") || !strings.Contains(body, "LAR @ SEA") {
		t.Errorf("response %q; want it to count 1 pick saved and name LAR @ SEA as not saved", body)
	}
}

func TestPickFormLocksGamesByReportedState(t *testing.T) {
	site := newPickSite(t, time.Now)
	site.seedWeek(t, lockWeek())

	req := httptest.NewRequest(http.MethodGet, "/pick-picker?season=2027&week=2", nil)
	rec := httptest.NewRecorder()
	site.handler.ShowPickPicker(rec, asMember(req))

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %q; want 200", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `class="pick-game-row game-disabled" data-game-id="801"`) {
		t.Errorf("LAR @ SEA, under way, is not disabled on the pick form")
	}
	if strings.Contains(body, `game-disabled" data-game-id="803"`) || !strings.Contains(body, `data-game-id="803"`) {
		t.Errorf("BUF @ NE, scheduled past its posted start time, is missing or disabled on the pick form")
	}
}

// The admin (club member 4) corrects member 1's pick on a game under way.
func TestAdminSubmissionCorrectsPicksPastKickoff(t *testing.T) {
	site := newPickSite(t, time.Now)
	site.seedWeek(t, lockWeek(), models.Pick{UserID: memberID, Season: season, Week: week, GameID: thuLARatSEA, TeamID: team("LAR"), PickType: models.PickTypeSpread, Result: models.PickResultPending})

	form := url.Values{
		"season":        {"2027"},
		"week":          {"2"},
		"adminMode":     {"true"},
		"targetUserID":  {"1"},
		"pick-801-home": {"1"}, // SEA
	}
	req := httptest.NewRequest(http.MethodPost, "/submit-picks", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	site.handler.SubmitPicks(rec, signedInAs(req, models.AdminMemberID))

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %q; want 200", rec.Code, rec.Body.String())
	}
	if got := site.storedTeams(t, thuLARatSEA); len(got) != 1 || got[0] != team("SEA") {
		t.Errorf("stored picks on LAR @ SEA = %v; want the corrected SEA pick", got)
	}
}
