package handlers_test

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"nfl-app-go/config"
	"nfl-app-go/handlers"
	"nfl-app-go/models"
	"nfl-app-go/services"
)

// Seam 3 tests for the dashboard page: the real handler, services and templates
// over a throwaway database.

const (
	otherMemberID = 2
	adminID       = models.AdminMemberID

	anyPickRow = `id="pick-item-` // every pick the page shows has one
	week2      = "/?season=2027&week=2"
)

// Sunday's picks are revealed at 10 AM Pacific.
var (
	beforeSundayReveal = sundayAt(9)
	afterSundayReveal  = sundayAt(11)
)

// newClubWithASundayPick is a club of three where Member One has one pick, on a
// 1 PM Sunday game, and the others have none.
func newClubWithASundayPick(t *testing.T, now func() time.Time) clubSite {
	t.Helper()
	club := newClubSite(t, now)
	club.seedMember(t, memberID, "Member One")
	club.seedMember(t, otherMemberID, "Member Two")
	club.seedMember(t, adminID, "Admin")
	club.seedGames(t, sundayGames(models.GameStateScheduled)[1])
	club.seedPicks(t, memberID, memberPick(sunNYJatBUF, team("BUF"), models.PickTypeSpread, models.PickResultPending))
	return club
}

func dashboardPage(t *testing.T, dashboard http.Handler, url string, id int) string {
	t.Helper()
	code, body := get(dashboard, url, id)
	if code != http.StatusOK || !strings.Contains(body, `id="picks-container"`) {
		t.Fatalf("GET %s as %d: status %d; want the dashboard", url, id, code)
	}
	return body
}

// ?admin=true shows every pick to the admin alone. For anyone else, and for the
// admin without it, a pick shows from its Reveal Time.
func TestDashboardShowsAPickFromItsRevealTime(t *testing.T) {
	now := beforeSundayReveal
	club := newClubWithASundayPick(t, func() time.Time { return now })
	dashboard := club.dashboard(t)

	for _, tc := range []struct {
		who        string
		id         int
		url        string
		seesBefore bool
		adminMode  bool
	}{
		{"a visitor", visitor, week2, false, false},
		{"a visitor asking for Admin Mode", visitor, week2 + "&admin=true", false, false},
		{"another member", otherMemberID, week2, false, false},
		{"another member asking for Admin Mode", otherMemberID, week2 + "&admin=true", false, false},
		{"the pick's owner", memberID, week2, true, false},
		{"the admin", adminID, week2, false, false},
		{"the admin in Admin Mode", adminID, week2 + "&admin=true", true, true},
	} {
		now = beforeSundayReveal
		body := dashboardPage(t, dashboard, tc.url, tc.id)
		if strings.Contains(body, anyPickRow) != tc.seesBefore {
			t.Errorf("before its Reveal Time %s sees the pick: %t; want %t", tc.who, !tc.seesBefore, tc.seesBefore)
		}
		if strings.Contains(body, "Sunday:</span>") == tc.seesBefore {
			t.Errorf("before its Reveal Time %s is told of a hidden Sunday pick: %t; want %t", tc.who, tc.seesBefore, !tc.seesBefore)
		}
		if strings.Contains(body, "Admin Edit Picks") != tc.adminMode {
			t.Errorf("%s gets the Admin Mode controls: %t; want %t", tc.who, !tc.adminMode, tc.adminMode)
		}
		if admin := tc.id == adminID; strings.Contains(body, `href="/odds-details"`) != admin {
			t.Errorf("%s gets the Odds Details link: %t; want %t", tc.who, !admin, admin)
		}
		now = afterSundayReveal
		if !strings.Contains(dashboardPage(t, dashboard, tc.url, tc.id), anyPickRow) {
			t.Errorf("after its Reveal Time %s does not see the pick", tc.who)
		}
	}
}

// A visitor cannot move the clock that Reveal Time is judged by, for
// themselves or for anyone who loads the dashboard after them.
func TestAVisitorCannotMoveTheRevealClock(t *testing.T) {
	dashboard := newClubWithASundayPick(t, at(beforeSundayReveal)).dashboard(t)
	for _, url := range []string{week2 + "&datetime=2027-12-01T15:04", week2} {
		if strings.Contains(dashboardPage(t, dashboard, url, visitor), anyPickRow) {
			t.Errorf("GET %s shows a pick before its Reveal Time", url)
		}
	}
}

// pageGames is the game service behind the page's own game grid, answering
// apart from the database that the club's picks are judged by.
type pageGames struct {
	services.GameService
	games []models.Game
}

func (g pageGames) GetGamesBySeason(int) ([]models.Game, error) { return g.games, nil }

func TestDashboardShowsNoPicksWhenTheyCannotBeJudged(t *testing.T) {
	club := newClubWithASundayPick(t, at(afterSundayReveal))
	club.gameService = pageGames{games: []models.Game{*sundayGames(models.GameStateScheduled)[1]}}
	dashboard := club.dashboard(t)
	if !strings.Contains(dashboardPage(t, dashboard, week2, visitor), anyPickRow) {
		t.Fatal("the pick is missing while games can be read")
	}
	club.breakGames(t)

	for _, url := range []string{week2, week2 + "&admin=true"} {
		for _, id := range []int{visitor, memberID, adminID} {
			body := dashboardPage(t, dashboard, url, id)
			if strings.Contains(body, anyPickRow) {
				t.Errorf("GET %s as %d shows a pick with no games to judge it by", url, id)
			}
			if !strings.Contains(body, "Picks can't be shown right now") || !strings.Contains(body, "Scores can't be shown right now") {
				t.Errorf("GET %s as %d doesn't say picks and scores can't be shown", url, id)
			}
		}
	}
}

// Demo mode runs without a database, so it has no club picks to read. That is
// not a failure to judge them.
func TestDemoModeDoesNotSayItsPicksCannotBeShown(t *testing.T) {
	cfg := &config.Config{}
	cfg.App.CurrentSeason = season
	demo := handlers.NewGameDisplayHandler(parseTemplates(t), pageGames{}, cfg)
	body := dashboardPage(t, http.HandlerFunc(demo.GetGames), week2, visitor)
	if strings.Contains(body, "can't be shown right now") || !strings.Contains(body, "Please log in to see picks") {
		t.Error("the demo page says picks or scores can't be shown; want its login prompt")
	}
}

// Every club member has a section and a Club Score, picks or not, for visitors
// and members alike.
func TestDashboardListsEveryClubMember(t *testing.T) {
	dashboard := newClubWithASundayPick(t, at(beforeSundayReveal)).dashboard(t)
	for _, id := range []int{visitor, otherMemberID} {
		body := dashboardPage(t, dashboard, week2, id)
		scores := body[strings.Index(body, `id="club-scores-2027-2"`):]
		for member, name := range map[int]string{memberID: "Member One", otherMemberID: "Member Two", adminID: "Admin"} {
			if strings.Count(body, fmt.Sprintf(`id="user-picks-%d-2027-2"`, member)) != 1 {
				t.Errorf("as %d: %s has no picks section, or several", id, name)
			}
			if strings.Count(scores, `<span class="user-name">`+name+`</span>`) != 1 {
				t.Errorf("as %d: %s has no Club Score, or several", id, name)
			}
		}
	}
}

var hiddenDay = regexp.MustCompile(`<span class="day-name">([^<]*):</span>\s*<span class="count-value">([^<]*)</span>`)

// hiddenDays reads the page's hidden picks by day, in the order shown.
func hiddenDays(body string) string {
	var days []string
	for _, m := range hiddenDay.FindAllStringSubmatch(body, -1) {
		days = append(days, m[1]+" "+m[2])
	}
	return strings.Join(days, ", ")
}

// The season alone decides which days hidden picks are listed under: a 2027
// week with none hidden on Sunday or Monday still lists Wednesday and Tuesday,
// and seasons before 2025 count Sunday and Monday as one day.
func TestDashboardCountsHiddenPicksByTheSeasonsDays(t *testing.T) {
	game := func(id, season int, date time.Time) *models.Game {
		return &models.Game{ID: id, Season: season, Week: week, Away: "NYJ", Home: "BUF", Date: date, State: models.GameStateScheduled, Odds: &models.Odds{Spread: -3, OU: 44.5}}
	}
	on := func(gameID, season int) models.Pick {
		pick := memberPick(gameID, team("BUF"), models.PickTypeSpread, models.PickResultPending)
		pick.Season = season
		return pick
	}
	september := func(year, day int) time.Time {
		return time.Date(year, time.September, day, 17, 0, 0, 0, models.GetPacificTimeLocation())
	}

	modern := newClubSite(t, at(september(2027, 14)))
	modern.seedMember(t, memberID, "Member One")
	modern.seedGames(t, game(901, 2027, september(2027, 15)), game(902, 2027, september(2027, 21)), game(903, 2027, september(2027, 21)))
	modern.seedPicks(t, memberID, on(901, 2027), on(902, 2027), on(903, 2027))
	if got := hiddenDays(dashboardPage(t, modern.dashboard(t), week2, visitor)); got != "Wednesday 1 pick, Tuesday 2 picks" {
		t.Errorf("2027 hidden picks = %q; want Wednesday 1 pick, Tuesday 2 picks", got)
	}

	legacy := newClubSite(t, at(september(2024, 11)))
	legacy.seedMember(t, memberID, "Member One")
	legacy.seedGames(t, game(904, 2024, september(2024, 12)), game(905, 2024, september(2024, 15)), game(906, 2024, september(2024, 16)))
	legacy.seedPicks(t, memberID, on(904, 2024), on(905, 2024), on(906, 2024))
	if got := hiddenDays(dashboardPage(t, legacy.dashboard(t), "/?season=2024&week=2", visitor)); got != "Thursday 1 pick, Sunday/Monday 2 picks" {
		t.Errorf("2024 hidden picks = %q; want Thursday 1 pick, Sunday/Monday 2 picks", got)
	}
}

// The dashboard shows a requested season from the first with data through
// CURRENT_SEASON (2027 here), and the current one otherwise. The page carries
// both bounds for its season arrows.
func TestDashboardKeepsToSeasonsWithData(t *testing.T) {
	dashboard := newClubSite(t, at(beforeSundayReveal)).dashboard(t)
	for requested, shown := range map[string]string{
		"2022": "2027", "2023": "2023", "2025": "2025", "2027": "2027", "2028": "2027", "next": "2027", "": "2027",
	} {
		body := dashboardPage(t, dashboard, "/?week=2&season="+requested, visitor)
		want := fmt.Sprintf(`name="season" value="%s" data-first-season="2023" data-last-season="2027"`, shown)
		if !strings.Contains(body, want) {
			t.Errorf("season %q: the page lacks %s", requested, want)
		}
	}
}
