package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"nfl-app-go/models"
)

// Seam 3 tests for games off the board on the site: once a week's Locked Line
// has taken effect, a game in it with no line cannot be picked.

const sunMIAatNYJ = 805

// offTheBoardWeek is week 2 opening Thursday, September 16 2027, so its Locked
// Line takes effect Wednesday, September 15 at 10 PM PT. BUF @ NE has a line;
// MIA @ NYJ, added late, has none.
func offTheBoardWeek() []*models.Game {
	pacific := models.GetPacificTimeLocation()
	line := &models.Odds{Spread: -3, OU: 44.5}
	return []*models.Game{
		{ID: thuLARatSEA, Season: season, Week: week, Away: "LAR", Home: "SEA", Date: time.Date(season, time.September, 16, 17, 15, 0, 0, pacific), State: models.GameStateScheduled, Odds: line},
		{ID: sunBUFatNE, Season: season, Week: week, Away: "BUF", Home: "NE", Date: time.Date(season, time.September, 19, 10, 0, 0, 0, pacific), State: models.GameStateScheduled, Odds: line},
		{ID: sunMIAatNYJ, Season: season, Week: week, Away: "MIA", Home: "NYJ", Date: time.Date(season, time.September, 19, 13, 25, 0, 0, pacific), State: models.GameStateScheduled},
	}
}

var (
	afterTheLockedLine  = time.Date(season, time.September, 16, 9, 0, 0, 0, models.GetPacificTimeLocation())
	beforeTheLockedLine = time.Date(season, time.September, 15, 9, 0, 0, 0, models.GetPacificTimeLocation())
)

func submit(t *testing.T, site pickSite, form url.Values) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/submit-picks", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	site.handler.SubmitPicks(rec, asMember(req))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %q; want 200", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func TestSiteSubmissionRefusesAGameWithNoLineAfterTheLockedLine(t *testing.T) {
	site := newPickSite(t)
	site.seedWeek(t, offTheBoardWeek())
	site.setClock(afterTheLockedLine)

	body := submit(t, site, url.Values{
		"season":        {"2027"},
		"week":          {"2"},
		"pick-805-away": {"1"}, // MIA, a hand-crafted post: the form disables the game
		"pick-803-away": {"1"}, // BUF
	})

	if got := site.storedTeams(t, sunMIAatNYJ); len(got) != 0 {
		t.Errorf("stored picks on MIA @ NYJ = %v; want none, the game has no line", got)
	}
	if got := site.storedTeams(t, sunBUFatNE); len(got) != 1 || got[0] != team("BUF") {
		t.Errorf("stored picks on BUF @ NE = %v; want the BUF pick", got)
	}
	if !strings.Contains(body, "Saved 1 pick") || !strings.Contains(body, "no line: MIA @ NYJ") {
		t.Errorf("response %q; want it to count 1 pick saved and name MIA @ NYJ as not saved for having no line", body)
	}
	if strings.Contains(body, "kicked off") {
		t.Errorf("response %q; want no game named as kicked off", body)
	}
}

func TestSiteSubmissionAcceptsAGameWithNoLineYetBeforeTheLockedLine(t *testing.T) {
	site := newPickSite(t)
	site.seedWeek(t, offTheBoardWeek())
	site.setClock(beforeTheLockedLine)

	body := submit(t, site, url.Values{"season": {"2027"}, "week": {"2"}, "pick-805-home": {"1"}})

	if got := site.storedTeams(t, sunMIAatNYJ); len(got) != 1 || got[0] != team("NYJ") {
		t.Errorf("stored picks on MIA @ NYJ = %v; want the NYJ pick", got)
	}
	if !strings.Contains(body, "Saved 1 pick.") {
		t.Errorf("response %q; want 1 pick saved and nothing refused", body)
	}
}

func TestPickFormDisablesAGameWithNoLineAfterTheLockedLine(t *testing.T) {
	cases := []struct {
		name     string
		now      time.Time
		disabled bool
	}{
		{"after the Locked Line", afterTheLockedLine, true},
		{"before the Locked Line", beforeTheLockedLine, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			site := newPickSite(t)
			site.seedWeek(t, offTheBoardWeek())
			site.setClock(tc.now)

			req := httptest.NewRequest(http.MethodGet, "/pick-picker?season=2027&week=2", nil)
			rec := httptest.NewRecorder()
			site.handler.ShowPickPicker(rec, asMember(req))

			body := rec.Body.String()
			if !strings.Contains(body, `data-game-id="805"`) {
				t.Fatalf("MIA @ NYJ is missing from the pick form")
			}
			if got := strings.Contains(body, `game-disabled" data-game-id="805"`); got != tc.disabled {
				t.Errorf("MIA @ NYJ disabled = %t; want %t", got, tc.disabled)
			}
			if strings.Contains(body, `game-disabled" data-game-id="803"`) {
				t.Errorf("BUF @ NE, with a line, is disabled on the pick form")
			}
		})
	}
}
