package mcpserver_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"nfl-app-go/config"
	"nfl-app-go/handlers"
	"nfl-app-go/middleware"
	"nfl-app-go/models"
)

// Seam 3 for get_club_picks: the tool over the real adapter beside the site's
// real dashboard page, both over one throwaway database and one clock.

// shownPicks is what one member's section or entry shows: each pick as its game
// and side, sorted, and how many are hidden.
type shownPicks struct {
	picks  string
	hidden int
}

// dashboardPicks is what the dashboard shows a signed-in member of everyone
// else's week 16 picks, by name. Members with nothing to show are left out, as
// the tool leaves them out.
func (m mongoClub) dashboardPicks(t *testing.T, viewer int, query string) map[string]shownPicks {
	t.Helper()
	cfg := &config.Config{}
	cfg.App.CurrentSeason = season
	page := handlers.NewGameDisplayHandler(parseTemplates(t), m.gameService, cfg)
	page.SetClubPicks(m.clubPicks)
	r := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/?season=%d&week=16%s", season, query), nil)
	r = r.WithContext(context.WithValue(r.Context(), middleware.UserKey, &models.User{ID: viewer, Name: fmt.Sprintf("Member %d", viewer)}))
	w := httptest.NewRecorder()
	page.GetGames(w, r)

	sections := regexp.MustCompile(`id="user-picks-\d+-`).Split(w.Body.String(), -1)[1:]
	if len(sections) != 4 {
		t.Fatalf("the dashboard has %d members' sections (status %d); want 4", len(sections), w.Code)
	}
	out := map[string]shownPicks{}
	for _, section := range sections {
		name := regexp.MustCompile(`(\w+)(?:'|&#39;)S PICKS`).FindStringSubmatch(section)
		if name == nil {
			continue // MY PICKS
		}
		var shown shownPicks
		var picks []string
		for _, row := range regexp.MustCompile(`id="pick-item-\d+-(\d+)-(\d+)"`).FindAllStringSubmatch(section, -1) {
			teamID, _ := strconv.Atoi(row[2])
			side, ok := models.TeamAbbreviation(teamID)
			if !ok {
				side = models.OverUnderSideFromLegacyTeamID(teamID)
			}
			picks = append(picks, row[1]+" "+side)
		}
		for _, count := range regexp.MustCompile(`count-value">(\d+) pick`).FindAllStringSubmatch(section, -1) {
			n, _ := strconv.Atoi(count[1])
			shown.hidden += n
		}
		slices.Sort(picks)
		shown.picks = strings.Join(picks, ", ")
		if shown != (shownPicks{}) {
			out[name[1]] = shown
		}
	}
	return out
}

// toolPicks is what get_club_picks gives a member's agent for week 16, by name.
func (m mongoClub) toolPicks(t *testing.T, viewer int) map[string]shownPicks {
	t.Helper()
	var result clubPicksOut
	callTool(t, connectAs(t, m.club, viewer, m.now()), "get_club_picks", map[string]any{"week": 16}, &result)
	out := map[string]shownPicks{}
	for _, member := range result.Members {
		var picks []string
		for _, day := range member.GameDays {
			for _, p := range day.Picks {
				picks = append(picks, fmt.Sprintf("%d %s", p.GameID, p.Side))
			}
		}
		slices.Sort(picks)
		out[member.Name] = shownPicks{strings.Join(picks, ", "), member.HiddenPicks}
	}
	return out
}

// An agent is told what its member's dashboard shows at that moment, the
// admin's agent included: it is never in Admin Mode.
func TestGetClubPicksMatchesTheMembersDashboard(t *testing.T) {
	const (
		admin      = models.AdminMemberID
		monKCatDEN = 505
	)
	m := newMongoClub(t)
	m.seedMember(t, 0, "ALICE")
	m.seedMember(t, 3, "BOB") // no picks this week
	m.seedMember(t, admin, "ADA")
	m.seedMember(t, memberID, "ME")
	games := week16Games()
	games[0].State = models.GameStateCompleted
	games = append(games, models.Game{ID: monKCatDEN, Season: season, Week: 16, Away: "KC", Home: "DEN", Date: pt(21, 17, 15), State: models.GameStateScheduled, Odds: &models.Odds{Spread: 1, OU: 40}})
	m.seedGames(t, games)
	m.seedPicks(t, 0, 16,
		pick(thuLARatSEA, team("LAR"), models.PickResultWin), pick(satDETatGB, team("DET"), models.PickResultPending),
		pick(satDETatGB, overID, models.PickResultPending), pick(monKCatDEN, underID, models.PickResultPending))
	m.seedPicks(t, admin, 16, pick(satBUFatNE, underID, models.PickResultPending))
	m.seedPicks(t, memberID, 16, pick(monKCatDEN, team("KC"), models.PickResultPending))
	m.seedPicks(t, 0, 17, pick(friDALatPHI, team("PHI"), models.PickResultPending))

	for _, tc := range []struct {
		name  string
		now   time.Time
		alice shownPicks
	}{
		{"Friday", pt(18, 9, 0), shownPicks{"501 LAR", 3}},
		{"Saturday", pt(19, 10, 0), shownPicks{"501 LAR, 502 DET, 502 over", 1}},
		{"Monday night", pt(21, 18, 0), shownPicks{"501 LAR, 502 DET, 502 over, 505 under", 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m.setNow(tc.now)
			for _, viewer := range []int{0, 3, admin, memberID} {
				tool, dashboard := m.toolPicks(t, viewer), m.dashboardPicks(t, viewer, "")
				if fmt.Sprint(tool) != fmt.Sprint(dashboard) {
					t.Errorf("member %d's agent is told %v; their dashboard shows %v", viewer, tool, dashboard)
				}
				if viewer != 0 && tool["ALICE"] != tc.alice {
					t.Errorf("member %d's agent is told Alice has %+v; want %+v", viewer, tool["ALICE"], tc.alice)
				}
			}
		})
	}

	// The admin's dashboard in Admin Mode shows more than their agent is told.
	m.setNow(pt(18, 9, 0))
	if got := m.dashboardPicks(t, admin, "&admin=true")["ALICE"]; got.hidden != 0 || strings.Count(got.picks, ",") != 3 {
		t.Errorf("the admin in Admin Mode sees %+v of Alice's picks; want all 4", got)
	}
}

func TestGetClubPicksReturnsNoPicksWhenTheyCannotBeJudged(t *testing.T) {
	m := newMongoClub(t)
	m.seedMember(t, 0, "Alice")
	m.seedGames(t, week16Games())
	m.seedPicks(t, 0, 16, pick(satDETatGB, team("DET"), models.PickResultPending))
	if _, err := m.db.GetCollection("games").InsertOne(context.Background(), map[string]any{"id": 999, "season": season, "week": 16, "date": "not a date"}); err != nil {
		t.Fatalf("store a broken game: %v", err)
	}

	picks, err := m.club.VisiblePicks(context.Background(), season, 16, memberID)
	if err == nil || picks != nil {
		t.Errorf("VisiblePicks = %+v, %v; want an error and no picks", picks, err)
	}
}
