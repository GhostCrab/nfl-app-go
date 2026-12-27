package services_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"nfl-app-go/config"
	"nfl-app-go/handlers"
	"nfl-app-go/middleware"
	"nfl-app-go/models"
	"nfl-app-go/services"
	tmpl "nfl-app-go/templates"
)

// Seam 3 tests for Play Labels: real sequences of ESPN responses, recorded from
// four games of December 2026 and trimmed to the fields the app reads
// (testdata/espn/live), go through the app's own update cycle one at a time. The
// strip on the dashboard page is read after each. Every response is handled by a
// new updater, as after a restart, so nothing can be remembered in memory.

// recorded is one ESPN response of a sequence, and when it arrived (UTC).
type recorded struct {
	At    string          `json:"at"`
	Event json.RawMessage `json:"event"`
}

func readSequence(t *testing.T, name string) []recorded {
	t.Helper()
	file, err := os.Open(filepath.Join("testdata", "espn", "live", name+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var out []recorded
	for lines := bufio.NewScanner(file); lines.Scan(); {
		var r recorded
		if err := json.Unmarshal(lines.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

const recordedSeason, recordedWeek = 2026, 16 // when the games were played

// liveClub is a club whose member 1 took the home team and the Over on one game.
type liveClub struct {
	clubStore
	dashboard http.Handler
	gameID    int
	home      int // the home team's ID
}

func newLiveClub(t *testing.T, first services.ESPNEvent) liveClub {
	t.Helper()
	store := newClubStore(t)
	templates, err := template.New("").Funcs(tmpl.GetTemplateFuncs()).ParseGlob("../templates/*.html")
	if err == nil {
		templates, err = templates.ParseGlob("../templates/partials/*.html")
	}
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{}
	cfg.App.CurrentSeason = recordedSeason
	page := handlers.NewGameDisplayHandler(templates, services.NewDatabaseGameService(store.games, recordedSeason), cfg)
	now := func() time.Time { return time.Date(2026, time.December, 26, 4, 0, 0, 0, time.UTC) } // during the last recorded game
	page.SetClubPicks(store.newPickServices(now).ClubPicks)

	id, _ := strconv.Atoi(first.ID)
	game := &models.Game{ID: id, Season: recordedSeason, Week: recordedWeek, State: models.GameStateInPlay, Odds: &models.Odds{Spread: -3, OU: 44.5}}
	game.Date, _ = time.Parse("2006-01-02T15:04Z", first.Date)
	for _, side := range first.Competitions[0].Competitors {
		score, _ := strconv.Atoi(side.Score)
		if side.HomeAway == "home" {
			game.Home, game.HomeScore = side.Team.Abbreviation, score
		} else {
			game.Away, game.AwayScore = side.Team.Abbreviation, score
		}
	}
	if err := store.games.BulkUpsertGames([]*models.Game{game}); err != nil {
		t.Fatal(err)
	}
	if err := store.members.CreateUser(&models.User{ID: 1, Name: "Member One", Email: "one@example.test"}); err != nil {
		t.Fatal(err)
	}
	home, _ := models.ESPNTeamID(game.Home)
	pick := func(teamID int, kind models.PickType) models.Pick {
		return models.Pick{UserID: 1, Season: recordedSeason, Week: recordedWeek, GameID: id, TeamID: teamID, PickType: kind, Result: models.PickResultPending}
	}
	if err := store.weeklyPicks.Upsert(context.Background(), &models.WeeklyPicks{UserID: 1, Season: recordedSeason, Week: recordedWeek,
		Picks: []models.Pick{pick(home, models.PickTypeSpread), pick(99, models.PickTypeOverUnder)}}); err != nil {
		t.Fatal(err)
	}
	return liveClub{clubStore: store, dashboard: http.HandlerFunc(page.GetGames), gameID: id, home: home}
}

// update runs one score update in which ESPN answers with the event.
func (c liveClub) update(t *testing.T, event []byte) {
	t.Helper()
	standIn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("week") == strconv.Itoa(recordedWeek) {
			fmt.Fprintf(w, `{"events":[%s]}`, event)
			return
		}
		fmt.Fprint(w, `{"events":[]}`)
	}))
	defer standIn.Close()
	espn := services.NewESPNService()
	services.PointESPNAt(espn, standIn.URL)
	services.RunScoreUpdate(services.NewBackgroundUpdater(espn, c.games, nil, nil, recordedSeason))
}

// page is the dashboard as a member sees it, or a visitor (-1).
func (c liveClub) page(t *testing.T, viewer int) string {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/?season=%d&week=%d", recordedSeason, recordedWeek), nil)
	if viewer >= 0 {
		r = r.WithContext(context.WithValue(r.Context(), middleware.UserKey, &models.User{ID: viewer, Name: "Member"}))
	}
	w := httptest.NewRecorder()
	c.dashboard.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("dashboard: status %d", w.Code)
	}
	return w.Body.String()
}

var (
	htmlTag = regexp.MustCompile(`<[^>]*>`)
	spaces  = regexp.MustCompile(`\s+`)
)

// strip is the text of the strip with this element ID.
func strip(t *testing.T, page, id string) string {
	t.Helper()
	_, rest, found := strings.Cut(page, `id="`+id+`"`)
	if !found {
		t.Fatalf("no strip %s on the page", id)
	}
	inside, _, _ := strings.Cut(rest[strings.Index(rest, ">")+1:], "</div>")
	return strings.ReplaceAll(strings.TrimSpace(spaces.ReplaceAllString(htmlTag.ReplaceAllString(inside, " "), " ")), "&amp;", "&")
}

// pickStrip is what a pick's strip says when the game's own strip says game: the
// clock comes before the quarter and the red zone before the total, and a Spread
// Pick leaves the total out.
func pickStrip(game string, overUnder bool) string {
	parts := strings.Split(game, " || ")
	if quarter, clock, ok := strings.Cut(parts[0], " "); ok && quarter != "End" {
		parts[0] = clock + " " + quarter
	}
	var total string
	kept := parts[:0]
	for _, part := range parts {
		if strings.HasPrefix(part, "trending ") {
			total = part
			continue
		}
		kept = append(kept, part)
	}
	if overUnder {
		kept = append(kept, total)
	}
	return strings.Join(kept, " || ")
}

func TestTheStripSaysWhatJustHappenedThroughRecordedPlays(t *testing.T) {
	for _, tc := range []struct{ sequence, strips string }{
		{"touchdown_extra_point_timeout", `
19:08:56 Q2 5:05 || GB 2nd & 5 at CHI 22 || trending under (17)
19:09:24 Q2 5:00 || Touchdown GB || trending under (31)
19:09:36 Q2 5:00 || Touchdown GB || trending under (31)
19:09:44 Q2 5:00 || Touchdown GB || trending under (31)
19:09:56 Q2 5:00 || Touchdown GB || trending under (34)
19:13:52 Q2 5:00 || trending under (34)
`},
		{"touchdown_described_before_its_score", `
18:28:30 Q1 3:31 || CHI 1st & Goal at GB 1 || trending under (0) || Red zone
18:28:50 Q1 3:31 || Touchdown CHI || trending under (0)
18:28:58 Q1 3:27 || Touchdown CHI || trending under (31)
18:29:10 Q1 3:27 || Touchdown CHI || trending under (31)
18:29:22 Q1 3:27 || Touchdown CHI || trending under (31)
18:31:02 Q1 3:27 || Touchdown CHI || trending under (31)
18:31:14 Q1 3:27 || Touchdown CHI || trending under (36)
18:34:38 Q1 3:27 || trending under (36)
`},
		{"touchdown_described_after_its_score", `
02:03:10 Q2 9:20 || PHI 1st & 10 at HOU 19 || trending under (20) || Red zone
02:03:38 Q2 9:20 || Touchdown PHI || trending under (38)
02:03:50 Q2 8:36 || Touchdown PHI || trending under (36)
02:03:58 Q2 8:36 || Touchdown PHI || trending under (39)
02:04:10 Q2 8:36 || Touchdown PHI || trending under (39)
02:04:22 Q2 8:36 || Touchdown PHI || trending under (39)
02:07:14 Q2 8:36 || trending under (39)
`},
		{"field_goal_never_described", `
03:13:34 Q3 5:03 || PHI 4th & 13 at HOU 23 || trending under (26)
03:13:46 Q3 5:03 || Field goal PHI || trending under (30)
03:16:50 Q3 5:03 || trending under (30)
`},
		{"touchdown_two_point_try", `
00:01:55 Q4 10:44 || DEN 1st & Goal at BUF 2 || trending under (23) || Red zone
00:02:03 Q4 10:40 || Touchdown DEN || trending under (23)
00:02:15 Q4 10:40 || Touchdown DEN || trending under (30)
00:02:45 Q4 10:40 || Touchdown DEN || trending under (33)
00:02:53 Q4 10:40 || Touchdown DEN || trending under (33)
00:03:05 Q4 10:40 || Touchdown DEN || trending under (33)
00:06:09 Q4 10:40 || trending under (33)
`},
		{"field_goal_wiped_out", `
19:55:44 Q3 7:31 || CHI 4th & 5 at GB 8 || trending under (27) || Red zone
19:55:52 Q3 7:31 || Field goal CHI || trending under (32)
19:56:04 Q3 6:55 || Field goal CHI || trending under (32)
19:56:56 Q3 6:55 || Field goal wiped out || trending under (27)
19:57:04 Q3 6:55 || Field goal wiped out || trending under (27)
19:58:36 Q3 6:54 || CHI 1st & Goal at GB 3 || trending under (27) || Red zone
`},
		{"field_goal_then_halftime_glitch", `
02:37:36 Q2 0:02 || HOU 1st & 10 at PHI 24 || trending under (28)
02:38:24 Q2 0:02 || Field goal HOU || trending under (28)
02:38:36 Q2 Halftime || Field goal HOU || trending under (34)
02:38:44 Q2 Halftime || Field goal HOU || trending under (34)
02:39:48 Q2 Halftime || Field goal HOU || trending under (34)
02:40:20 Q2 Halftime || Field goal HOU || trending under (28)
02:40:28 Q2 Halftime || Field goal HOU || trending under (34)
02:51:56 Q2 Halftime || Field goal HOU || trending under (34)
02:53:08 Q3 15:00 || trending under (34)
`},
		{"interception", `
02:10:19 Q2 8:08 || LAR 1st & 10 at LAR 45 || trending under (27)
02:10:27 Q2 8:08 || Interception SEA || 1st & 10 at SEA 41 || trending under (27)
02:10:39 Q2 8:08 || Interception SEA || 1st & 10 at SEA 41 || trending under (27)
02:13:23 Q2 8:08 || SEA 2nd & 6 at SEA 45 || trending under (27)
`},
		{"interception_reworded", `
18:46:02 Q2 14:58 || GB 2nd & 23 at CHI 33 || trending under (28)
18:46:34 Q2 14:46 || Interception CHI || 1st & 10 at CHI 22 || trending under (28)
18:46:42 Q2 14:46 || Interception CHI || 1st & 10 at CHI 21 || trending under (28)
18:47:02 Q2 14:46 || Interception CHI || 1st & 10 at CHI 21 || trending under (28)
18:47:34 Q2 14:46 || CHI 2nd & 4 at CHI 27 || trending under (28)
`},
		{"fumble_never_described", `
23:27:07 Q3 11:20 || BUF 2nd & 1 at DEN 29 || trending under (29)
23:27:19 Q3 11:20 || DEN 1st & 10 at DEN 26 || trending under (29)
23:27:27 Q3 11:20 || Fumble recovery DEN || 1st & 10 at DEN 26 || trending under (29)
23:30:51 Q3 11:20 || DEN 2nd & 7 at DEN 29 || trending under (29)
`},
		{"fumbled_punt", `
02:09:18 Q2 7:12 || HOU 4th & 9 at HOU 27 || trending under (37)
02:10:30 Q2 7:08 || Fumble recovery HOU || 1st & 10 at PHI 35 || trending under (37)
02:10:38 Q2 6:54 || Fumble recovery HOU || 1st & 10 at PHI 35 || trending under (36)
02:11:18 Q2 6:54 || HOU 2nd & 9 at PHI 34 || trending under (36)
`},
		{"missed_field_goal", `
02:13:14 Q2 4:55 || HOU 4th & 7 at PHI 32 || trending under (33)
02:13:22 Q2 4:49 || Missed field goal HOU || PHI 1st & 10 at PHI 32 || trending under (33)
02:13:34 Q2 4:49 || Missed field goal HOU || PHI 1st & 10 at PHI 40 || trending under (33)
02:16:14 Q2 4:49 || PHI 2nd & 8 at PHI 42 || trending under (33)
`},
		{"quarter_break_in_the_red_zone", `
23:48:39 Q3 0:17 || BUF 1st & 10 at DEN 13 || trending under (25) || Red zone
23:48:47 End of Q3 || BUF 1st & 10 at DEN 13 || trending under (25) || Red zone
23:52:11 Q4 15:00 || BUF 2nd & 5 at DEN 8 || trending under (25) || Red zone
`},
		{"quarter_break_never_at_zero", `
18:40:54 Q1 0:02 || GB 1st & 10 at CHI 20 || trending under (28) || Red zone
18:41:26 End of Q1 || GB 1st & 18 at CHI 28 || trending under (28)
18:44:18 Q2 15:00 || GB 1st & 23 at CHI 33 || trending under (28)
`},
	} {
		t.Run(tc.sequence, func(t *testing.T) {
			t.Parallel() // each has its own database
			responses := readSequence(t, tc.sequence)
			var first services.ESPNEvent
			if err := json.Unmarshal(responses[0].Event, &first); err != nil {
				t.Fatal(err)
			}
			club := newLiveClub(t, first)
			want := strings.Split(strings.TrimSpace(tc.strips), "\n")
			if len(want) != len(responses) {
				t.Errorf("%d strips expected for %d responses", len(want), len(responses))
			}
			for i, response := range responses {
				club.update(t, response.Event)
				pages := map[string]string{"the member": club.page(t, 1), "another member": club.page(t, 2), "a visitor": club.page(t, -1)}
				game := strip(t, pages["a visitor"], fmt.Sprintf("game-expansion-%d", club.gameID))
				if got := response.At + " " + game; i >= len(want) || got != want[i] {
					t.Errorf("got  %s\nwant %s", got, append(want, "nothing more")[min(i, len(want))])
				}
				for viewer, page := range pages {
					for id, want := range map[string]string{
						fmt.Sprintf("game-expansion-%d", club.gameID):                 game,
						fmt.Sprintf("live-expansion-1-%d-%d", club.gameID, club.home): pickStrip(game, false),
						fmt.Sprintf("live-expansion-1-%d-99", club.gameID):            pickStrip(game, true),
					} {
						if got := strip(t, page, id); got != want {
							t.Errorf("%s: %s sees %s say %q; want %q", response.At, viewer, id, got, want)
						}
					}
				}
			}
		})
	}
}

// A label belongs to a live game: the final whistle ends it.
func TestAFinalGameHasNoLabel(t *testing.T) {
	responses := readSequence(t, "touchdown_extra_point_timeout")
	var event services.ESPNEvent
	if err := json.Unmarshal(responses[1].Event, &event); err != nil {
		t.Fatal(err)
	}
	club := newLiveClub(t, event)
	club.update(t, responses[1].Event)
	if !strings.Contains(club.page(t, -1), "Touchdown GB") {
		t.Fatal("no label on the live game")
	}
	event.Status.Type.State, event.Status.Type.Name, event.Status.Type.Completed = "post", "STATUS_FINAL", true
	final, _ := json.Marshal(event)
	// Another game of the day has yet to start, so the update scores nothing.
	event.ID, event.Status.Type.State, event.Status.Type.Completed = "1", "pre", false
	later, _ := json.Marshal(event)
	club.update(t, []byte(string(final)+","+string(later)))
	if page := club.page(t, -1); strings.Contains(page, "Touchdown") || strings.Contains(page, "play-label") {
		t.Error("the final game still shows a label")
	}
}
