package handlers_test

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"nfl-app-go/handlers"
	"nfl-app-go/models"
	"nfl-app-go/services"

	"go.mongodb.org/mongo-driver/bson"
)

// Seam 3 tests for what each live update carries: every kind of viewer
// listening at once on the real /events handler while games change, picks reach
// their Reveal Time and scores move.

const monKCatDEN = 805 // a Monday game, revealed at its posted start

// mondayGame is KC @ DEN on Monday at 5:15 PM Pacific.
func mondayGame() *models.Game {
	return &models.Game{ID: monKCatDEN, Season: season, Week: week, Away: "KC", Home: "DEN", Date: sundayAt(13).Add(28*time.Hour + 15*time.Minute), State: models.GameStateScheduled, Odds: &models.Odds{Spread: -3, OU: 44.5}}
}

// newLiveClub is a club of three with NYJ @ BUF at 1 PM Sunday, revealed at 10
// AM, and the Monday game. Member One picked Sunday's game, Member Two both, and
// the admin neither.
func newLiveClub(t *testing.T, now func() time.Time) clubSite {
	t.Helper()
	club := newClubWithASundayPick(t, now)
	club.seedGames(t, mondayGame())
	club.seedPicks(t, otherMemberID, on(otherMemberID, sunNYJatBUF, "NYJ"), on(otherMemberID, monKCatDEN, "DEN"))
	return club
}

// on is a member's pending Spread Pick.
func on(id, gameID int, side string) models.Pick {
	pick := memberPick(gameID, team(side), models.PickTypeSpread, models.PickResultPending)
	pick.UserID = id
	return pick
}

// audience is every kind of viewer, two of them twice, each on their own
// dashboard with its stream open.
type audience struct {
	live    liveClub
	viewers []listener
}

type listener struct {
	who    string
	id     int
	admin  bool // asks for Admin Mode
	stream stream
}

func (l listener) page(week int) string {
	url := fmt.Sprintf("/?season=%d&week=%d", season, week)
	if l.admin {
		url += "&admin=true"
	}
	return url
}

// owns reports whether the listener sees a member's picks before their Reveal
// Time: their own, or anyone's in Admin Mode.
func (l listener) owns(member int) bool { return l.id == member || (l.admin && l.id == adminID) }

func (c clubSite) audience(t *testing.T) audience {
	t.Helper()
	a := audience{live: c.events(t), viewers: []listener{
		{who: "a visitor", id: visitor},
		{who: "a visitor asking for Admin Mode", id: visitor, admin: true},
		{who: "member 1", id: memberID},
		{who: "member 1's second tab", id: memberID},
		{who: "member 2", id: otherMemberID},
		{who: "member 2 asking for Admin Mode", id: otherMemberID, admin: true},
		{who: "the admin", id: adminID},
		{who: "the admin in Admin Mode", id: adminID, admin: true},
	}}
	for i, l := range a.viewers {
		a.viewers[i].stream = a.live.open(t, streamOf(t, dashboardPage(t, c.dashboard(t), l.page(week), l.id)), l.id)
	}
	return a
}

// each hands check what each viewer has been sent since the last time.
func (a audience) each(t *testing.T, check func(l listener, sent []message)) {
	t.Helper()
	for _, l := range a.viewers {
		var sent []message
		for _, m := range a.live.heard(t, l.stream) {
			if m.event != "marker" { // each viewer's marker goes to them all
				sent = append(sent, m)
			}
		}
		check(l, sent)
	}
}

// change stores a game as it now is and hands the SSE handler the change event
// the change stream would: an update of the fields named, or an insert when none
// is.
func (c liveClub) change(t *testing.T, game *models.Game, fields ...string) {
	t.Helper()
	c.seedGames(t, game)
	event := services.ChangeEvent{Collection: "games", Operation: "insert", Season: game.Season, Week: game.Week, GameID: strconv.Itoa(game.ID)}
	if len(fields) > 0 {
		event.Operation, event.UpdatedFields = "update", map[string]interface{}{}
		for _, field := range fields {
			event.UpdatedFields[field] = true
		}
	}
	c.sse.HandleDatabaseChange(event)
}

func data(messages []message) string {
	var all strings.Builder
	for _, m := range messages {
		all.WriteString(m.data)
	}
	return all.String()
}

// picksOn finds which members' picks on a game a page or message shows.
func picksOn(html string, gameID int) map[int]bool {
	shown := map[int]bool{}
	for _, m := range regexp.MustCompile(fmt.Sprintf(`id="(?:pick-item|live-expansion|game-time|pick-status|possession)-(\d+)-%d-\d+"`, gameID)).FindAllStringSubmatch(html, -1) {
		id, _ := strconv.Atoi(m[1])
		shown[id] = true
	}
	return shown
}

// Whatever happens to a game before its Reveal Time, its picks go only to their
// owners and to Admin Mode.
func TestAGameChangeBeforeRevealTimeSendsPicksOnlyToThoseWhoMaySeeThem(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(game *models.Game)
		fields []string
	}{
		{"postponed", func(g *models.Game) { g.State = models.GameStatePostponed }, []string{"state"}},
		{"cancelled", func(g *models.Game) { g.State = models.GameStateCancelled }, []string{"state"}},
		{"back to scheduled after being reported in play", func(*models.Game) {}, []string{"state", "quarter", "status"}},
		{"a score", func(g *models.Game) { g.HomeScore = 3 }, []string{"homeScore"}},
		{"a quarter", func(g *models.Game) { g.Quarter = 1 }, []string{"quarter"}},
		{"a status", func(g *models.Game) { g.Status = &models.GameStatus{DisplayClock: "15:00"} }, []string{"status"}},
		{"moved to a later start", func(g *models.Game) { g.Date = sundayAt(17) }, []string{"date"}},
		{"deleted and reinserted", func(*models.Game) {}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newLiveClub(t, at(beforeSundayReveal)).audience(t)
			game := sundayGames(models.GameStateScheduled)[1]
			tc.change(game)
			a.live.change(t, game, tc.fields...)

			a.each(t, func(l listener, sent []message) {
				shown := picksOn(data(sent), sunNYJatBUF)
				for _, member := range []int{memberID, otherMemberID} {
					if shown[member] != l.owns(member) {
						t.Errorf("%s was sent member %d's hidden pick: %t; want %t", l.who, member, shown[member], l.owns(member))
					}
				}
			})
		})
	}
}

// targets are the elements a message swaps in: every id it carries out of band.
var oobElement = regexp.MustCompile(`id="([^"]+)"[^>]* hx-swap-oob="true"`)

func targets(html string) []string {
	var ids []string
	for _, m := range oobElement.FindAllStringSubmatch(html, -1) {
		ids = append(ids, m[1])
	}
	return ids
}

// checkMatchesPage fails unless what a viewer was sent fits the dashboard they
// would load now: every element it swaps in is on the page once, and each picks
// section and the Club Scores read exactly as the page's own.
func checkMatchesPage(t *testing.T, l listener, sent []message, page string) {
	t.Helper()
	page = handlers.CompactHTML(page)
	for _, m := range sent {
		if len(targets(m.data)) == 0 {
			t.Errorf("%s: %s swaps nothing in: %.200s", l.who, m.event, m.data)
		}
		for _, id := range targets(m.data) {
			if n := strings.Count(page, `id="`+id+`"`); n != 1 {
				t.Errorf("%s: %s targets %s, which is on their dashboard %d times; want once", l.who, m.event, id, n)
			}
		}
		if m.event != "user-section-updated" && m.event != "parlay-scores-updated" {
			continue
		}
		plain := strings.ReplaceAll(m.data, ` hx-swap-oob="true"`, "")
		const section = `<div class="user-picks-section"`
		for _, part := range strings.Split(plain, section) {
			if part != "" && !strings.Contains(page, part) {
				t.Errorf("%s: %s differs from their dashboard: %.300s", l.who, m.event, part)
			}
		}
	}
}

func events(messages []message) string {
	var names []string
	for _, m := range messages {
		names = append(names, m.event)
	}
	return strings.Join(names, " ")
}

const (
	gameRow  = "game-state-update"
	section  = "user-section-updated"
	pickRows = "pick-item-updated"
	scores   = "parlay-scores-updated"
)

var everySection = []string{"user-picks-4-2027-2", "user-picks-1-2027-2", "user-picks-2-2027-2"} // by name

// At Reveal Time every open dashboard is sent that week's sections, each viewer
// their own: what they get is what their page would show if they reloaded it.
// Member Two still sees their own hidden Monday pick, and nobody else does.
func TestAtRevealTimeEachDashboardIsSentWhatItsViewerMayNowSee(t *testing.T) {
	now := beforeSundayReveal
	club := newLiveClub(t, func() time.Time { return now })
	a := club.audience(t)
	timer := services.NewVisibilityTimerService(club.wired.ClubPicks, season, a.live.sse.BroadcastPickSections, func() time.Time { return now })

	now = sundayAt(10).Add(-time.Second)
	timer.Check(context.Background())
	a.each(t, func(l listener, sent []message) {
		if len(sent) != 0 {
			t.Errorf("a second before Reveal Time %s was sent %s; want nothing", l.who, events(sent))
		}
	})

	now = sundayAt(10).Add(30 * time.Second)
	timer.Check(context.Background())
	a.each(t, func(l listener, sent []message) {
		if events(sent) != section || fmt.Sprint(targets(data(sent))) != fmt.Sprint(everySection) {
			t.Fatalf("%s was sent %s for %v; want every member's section once", l.who, events(sent), targets(data(sent)))
		}
		if got := picksOn(data(sent), sunNYJatBUF); !got[memberID] || !got[otherMemberID] {
			t.Errorf("%s was sent Sunday's picks of members %v; want both", l.who, got)
		}
		if got := picksOn(data(sent), monKCatDEN)[otherMemberID]; got != l.owns(otherMemberID) {
			t.Errorf("%s was sent member 2's hidden Monday pick: %t; want %t", l.who, got, l.owns(otherMemberID))
		}
		checkMatchesPage(t, l, sent, dashboardPage(t, club.dashboard(t), l.page(week), l.id))
	})

	now = now.Add(time.Minute)
	timer.Check(context.Background())
	a.each(t, func(l listener, sent []message) {
		if len(sent) != 0 {
			t.Errorf("a minute later %s was sent %s again", l.who, events(sent))
		}
	})
}

// A game's change can reveal its picks or hide them again without its Reveal
// Time passing. The members' sections follow, so open dashboards show what a
// reload would. A change to the score alone sends only the rows on that game. A
// game the watcher reports as new may have been there before under its ID.
func TestOpenDashboardsFollowAGameThroughItsChanges(t *testing.T) {
	now := beforeSundayReveal
	club := newLiveClub(t, func() time.Time { return now })
	a := club.audience(t)
	game := sundayGames(models.GameStateScheduled)[1]
	for _, step := range []struct {
		name     string
		change   func()
		fields   []string
		revealed bool
		sends    string
	}{
		{"Kickoff before the Reveal Time", func() { game.State = models.GameStateInPlay; game.Quarter = 1 }, []string{"state", "quarter"}, true, gameRow + " " + scores + " " + section},
		{"a score", func() { game.HomeScore = 7 }, []string{"homeScore"}, true, gameRow + " " + pickRows},
		{"added again", func() {}, nil, true, gameRow + " " + section},
		{"back to scheduled", func() { game.State = models.GameStateScheduled; game.HomeScore = 0; game.Quarter = 0 }, []string{"state", "homeScore", "quarter"}, false, gameRow + " " + scores + " " + section},
		{"moved to Wednesday, whose Reveal Time is past", func() { game.Date = sundayAt(13).AddDate(0, 0, -4) }, []string{"date"}, true, gameRow + " " + section},
		{"moved to Tuesday", func() { game.Date = sundayAt(17).AddDate(0, 0, 2) }, []string{"date"}, false, gameRow + " " + section},
		{"played on Tuesday", func() {
			now = game.Date.Add(3 * time.Hour)
			game.State = models.GameStateCompleted
			game.HomeScore = 20
		}, []string{"state", "homeScore"}, true, gameRow + " " + scores + " " + section},
	} {
		step.change()
		a.live.change(t, game, step.fields...)
		a.each(t, func(l listener, sent []message) {
			if events(sent) != step.sends {
				t.Errorf("%s: %s was sent %s; want %s", step.name, l.who, events(sent), step.sends)
			}
			if strings.Contains(step.sends, pickRows) && len(picksOn(data(sent), monKCatDEN)) != 0 {
				t.Errorf("%s: %s was sent rows on the Monday game too", step.name, l.who)
			}
			shown := picksOn(data(sent), sunNYJatBUF)
			for _, member := range []int{memberID, otherMemberID} {
				if want := step.revealed || l.owns(member); shown[member] != want {
					t.Errorf("%s: %s was sent member %d's pick: %t; want %t", step.name, l.who, member, shown[member], want)
				}
			}
			checkMatchesPage(t, l, sent, dashboardPage(t, club.dashboard(t), l.page(week), l.id))
		})
	}
}

// Nothing sent for one week lands on a dashboard showing another, the Club
// Scores included.
func TestADashboardOnAnotherWeekIsUnchangedByLiveUpdates(t *testing.T) {
	now := beforeSundayReveal
	club := newLiveClub(t, func() time.Time { return now })
	a := club.audience(t)
	timer := services.NewVisibilityTimerService(club.wired.ClubPicks, season, a.live.sse.BroadcastPickSections, func() time.Time { return now })

	now = afterSundayReveal
	timer.Check(context.Background())
	game := sundayGames(models.GameStateInPlay)[1]
	a.live.change(t, game, "state")
	game.HomeScore = 7
	a.live.change(t, game, "homeScore")
	game.State = models.GameStateCompleted
	a.live.change(t, game, "state")
	a.live.save(t, memberID, on(memberID, sunNYJatBUF, "BUF"))

	a.each(t, func(l listener, sent []message) {
		if want := strings.Join([]string{section, gameRow, scores, section, gameRow, pickRows, gameRow, scores, section, section}, " "); events(sent) != want {
			t.Fatalf("%s was sent %s; want %s", l.who, events(sent), want)
		}
		otherWeek := dashboardPage(t, club.dashboard(t), l.page(week+1), l.id)
		for _, id := range targets(data(sent)) {
			if strings.Contains(otherWeek, `id="`+id+`"`) {
				t.Errorf("%s: a live update for week 2 changes %s on their week 3 dashboard", l.who, id)
			}
		}
	})
}

// A final game re-scores the week. The Club Scores sent list every member, the
// admin with no picks included, with the new points.
func TestAScoreUpdateListsEveryMember(t *testing.T) {
	club := newLiveClub(t, at(afterSundayReveal))
	detroit := sundayGames(models.GameStateScheduled)[0] // final, DET won
	club.seedGames(t, detroit)
	club.seedPicks(t, memberID, memberPick(sunDETatGB, team("DET"), models.PickTypeSpread, models.PickResultWin), on(memberID, sunNYJatBUF, "BUF"))
	a := club.audience(t)
	final := sundayGames(models.GameStateCompleted)[1]
	final.HomeScore = 31
	a.live.change(t, final, "state", "homeScore")

	a.each(t, func(l listener, sent []message) {
		var got string
		for _, m := range sent {
			if m.event == scores {
				got += m.data
			}
		}
		for _, want := range []string{
			`Member One</span><span class="weekly-gain">+2</span>`,
			`Member Two</span><span class="weekly-gain weekly-gain-placeholder"></span>`,
			`Admin</span><span class="weekly-gain weekly-gain-placeholder"></span>`,
		} {
			if strings.Count(got, want) != 1 {
				t.Errorf("%s: the Club Scores sent lack %s: %s", l.who, want, got)
			}
		}
	})
}

// If a week's picks can't be judged, no live update sends any, to anyone. A
// reveal is sent once they can be, and the week's scores survive.
func TestNoLiveUpdateSendsPicksThatCannotBeJudged(t *testing.T) {
	now := beforeSundayReveal
	club := newLiveClub(t, func() time.Time { return now })
	if _, err := club.wired.Scorer.RecalculateUserScore(context.Background(), season, week, memberID); err != nil {
		t.Fatal(err)
	}
	a := club.audience(t)
	timer := services.NewVisibilityTimerService(club.wired.ClubPicks, season, a.live.sse.BroadcastPickSections, func() time.Time { return now })
	// A game document that can't be decoded fails every read of its week's games.
	broken := bson.M{"id": 999, "season": season, "week": week, "date": "not a date"}
	if _, err := club.db.GetCollection("games").InsertOne(context.Background(), broken); err != nil {
		t.Fatalf("store a broken game: %v", err)
	}
	game := sundayGames(models.GameStateScheduled)[1]

	for _, path := range []struct {
		name string
		send func(t *testing.T)
		want string
	}{
		{"a saved pick", func(t *testing.T) { a.live.save(t, memberID, on(memberID, sunNYJatBUF, "BUF")) }, ""},
		{"a score", func(t *testing.T) { a.live.change(t, game, "homeScore") }, gameRow},
		{"a new state", func(t *testing.T) { a.live.change(t, game, "state") }, gameRow},
		{"a new start", func(t *testing.T) { a.live.change(t, game, "date") }, gameRow},
		{"Club Scores", func(*testing.T) { a.live.sse.BroadcastParlayScoreUpdate(season, week) }, ""},
		{"a refresh at Reveal Time", func(t *testing.T) {
			if err := a.live.sse.BroadcastPickSections(season, week); err == nil {
				t.Error("the refresh reports no error")
			}
		}, ""},
		{"the timer's check at Reveal Time", func(*testing.T) { now = afterSundayReveal; timer.Check(context.Background()) }, ""},
	} {
		t.Run(path.name, func(t *testing.T) {
			path.send(t)
			a.each(t, func(l listener, sent []message) {
				if events(sent) != path.want || strings.Contains(data(sent), anyPickRow) {
					t.Errorf("%s was sent %q; want %q and no picks", l.who, events(sent), path.want)
				}
			})
		})
	}
	if _, kept := club.wired.Scorer.GetUserScore(season, week, memberID); !kept {
		t.Error("the re-score that failed lost member 1's score")
	}

	if _, err := club.db.GetCollection("games").DeleteOne(context.Background(), bson.M{"id": 999}); err != nil {
		t.Fatal(err)
	}
	timer.Check(context.Background())
	a.each(t, func(l listener, sent []message) {
		if events(sent) != section || !picksOn(data(sent), sunNYJatBUF)[memberID] {
			t.Errorf("once picks could be judged again %s was sent %q; want the reveal", l.who, events(sent))
		}
	})
}
