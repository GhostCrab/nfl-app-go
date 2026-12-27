package handlers_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"nfl-app-go/models"
	"nfl-app-go/services"
)

// Seam 3 tests for live updates driven through the real change stream watcher:
// a test writes to the database, as the app does, and never makes up the event.
// Grading writes picks too, so only here do its own changes come back.

// watch feeds the audience the database's changes through the watcher main runs.
// The settle it returns waits until every change made so far, and every change
// those led to, has been handled.
func (a audience) watch(t *testing.T) (settle func()) {
	t.Helper()
	const markerSeason = 1 // no viewer's page shows it, and its changes stop here
	seen := map[string]chan int{"games": make(chan int, 1000), "weekly_picks": make(chan int, 1000)}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	services.NewChangeStreamWatcher(a.live.db, func(event services.ChangeEvent) {
		if event.Season == markerSeason {
			seen[event.Collection] <- event.Week
			return
		}
		a.live.sse.HandleDatabaseChange(event)
	}).StartWatching(ctx)

	number := 0
	mark := func(collection string) int {
		number++
		if collection == "games" {
			a.live.seedGames(t, &models.Game{ID: 9000 + number, Season: markerSeason, Week: number, Date: sundayAt(13)})
		} else {
			a.live.seedPicks(t, 99, models.Pick{Season: markerSeason, Week: number})
		}
		return number
	}
	reaches := func(collection string, want int, wait time.Duration) bool {
		timeout := time.After(wait)
		for {
			select {
			case got := <-seen[collection]:
				if got == want {
					return true
				}
			case <-timeout:
				return false
			}
		}
	}
	// A stream reports only what is written after it opens.
	for _, collection := range []string{"games", "weekly_picks"} {
		for tries := 0; !reaches(collection, mark(collection), 500*time.Millisecond); tries++ {
			if tries == 20 {
				t.Fatalf("the watcher never reported a change to %s", collection)
			}
		}
	}
	return func() {
		t.Helper()
		// Games first: handling a game's change is what writes picks.
		for _, collection := range []string{"games", "weekly_picks"} {
			if !reaches(collection, mark(collection), 10*time.Second) {
				t.Fatalf("the watcher stopped reporting changes to %s", collection)
			}
		}
	}
}

// transcript is what a viewer can count: each message, and what it swaps in.
func transcript(messages []message) string {
	var lines []string
	for _, m := range messages {
		lines = append(lines, fmt.Sprint(m.event, targets(m.data)))
	}
	return strings.Join(lines, "\n")
}

// under is a member's pending Under on NYJ @ BUF.
func under(id int) models.Pick {
	pick := memberPick(sunNYJatBUF, 98, models.PickTypeOverUnder, models.PickResultPending)
	pick.UserID = id
	return pick
}

// Calling off a hidden game sends every viewer the same messages. Grading writes
// each pick on it, and a message for each would tell the club who made them. The
// owners still see their picks turn Void without a reload.
func TestCallingOffAHiddenGameDoesNotShowWhoPickedIt(t *testing.T) {
	club := newLiveClub(t, at(beforeSundayReveal))
	a := club.audience(t)
	settle := a.watch(t)

	club.seedGames(t, sundayGames(models.GameStatePostponed)[1])
	settle()
	want := fmt.Sprintf("%s[game-804 game-expansion-804]\n%s[club-scores-2027-2]\n%s%v", gameRow, scores, section, everySection)
	a.each(t, func(l listener, sent []message) {
		if got := transcript(sent); got != want {
			t.Errorf("%s was sent\n%s\nwant, whoever picked the game\n%s", l.who, got, want)
		}
		voids := 0
		for _, member := range []int{memberID, otherMemberID} {
			if l.owns(member) {
				voids++
			}
		}
		if got := strings.Count(data(sent), ">Void</span>"); got != voids {
			t.Errorf("%s was sent %d Void picks; want %d", l.who, got, voids)
		}
	})
}

// Every change to a member's picks sends their section, once, also when it
// changes results in the same write. Saving the same picks again changes
// nothing, and sends nothing.
func TestEveryChangeToAMembersPicksSendsTheirSection(t *testing.T) {
	club := newLiveClub(t, at(beforeSundayReveal))
	club.seedGames(t, sundayGames(models.GameStateScheduled)[0]) // DET @ GB, final
	a := club.audience(t)
	settle := a.watch(t)
	ctx := context.Background()
	save := func(id int, picks ...models.Pick) error {
		_, err := club.wired.Picks.UpdateUserPicksForScheduledGames(ctx, id, season, week, pointers(picks))
		return err
	}
	correct := func(id int, picks ...models.Pick) error {
		return club.wired.Picks.CorrectUserPicks(ctx, id, season, week, pointers(picks))
	}
	bills, jets := on(memberID, sunNYJatBUF, "BUF"), on(memberID, sunNYJatBUF, "NYJ")
	lions, packers := on(memberID, sunDETatGB, "DET"), on(memberID, sunDETatGB, "GB")

	for _, step := range []struct {
		name   string
		member int
		write  func() error
		sent   bool
	}{
		{"a first save", adminID, func() error { return save(adminID, on(adminID, sunNYJatBUF, "BUF")) }, true},
		{"a pick added", memberID, func() error { return save(memberID, bills, under(memberID)) }, true},
		{"the same picks again", memberID, func() error { return save(memberID, bills, under(memberID)) }, false},
		{"a pick changed", memberID, func() error { return save(memberID, jets, under(memberID)) }, true},
		{"a pick removed", memberID, func() error { return save(memberID, jets) }, true},
		{"every pick removed", memberID, func() error { return save(memberID) }, true},
		{"an Admin Correction on a final game", memberID, func() error { return correct(memberID, bills, lions) }, true},
		{"an Admin Correction that turns a win into a loss", memberID, func() error { return correct(memberID, bills, packers) }, true},
		{"an Admin Correction that removes it", memberID, func() error { return correct(memberID, bills) }, true},
	} {
		if err := step.write(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		settle()
		want := ""
		if step.sent {
			want = fmt.Sprintf("%s[user-picks-%d-2027-2]", section, step.member)
		}
		a.each(t, func(l listener, sent []message) {
			if got := transcript(sent); got != want {
				t.Errorf("%s: %s was sent %q; want %q", step.name, l.who, got, want)
			}
			checkMatchesPage(t, l, sent, dashboardPage(t, club.dashboard(t), l.page(week), l.id))
		})
	}
}

func pointers(picks []models.Pick) []*models.Pick {
	out := make([]*models.Pick, len(picks))
	for i := range picks {
		out[i] = &picks[i]
	}
	return out
}

// A Play Label that appears or goes reaches every open dashboard by itself, with
// the score and the clock unchanged: in the game's strip, and in the strip of
// each pick on it. Everyone is sent what their page would show, and nobody is
// sent a row on the hidden Monday game.
func TestALabelReachesOpenDashboardsByItself(t *testing.T) {
	club := newLiveClub(t, at(afterSundayReveal))
	club.seedPicks(t, memberID, on(memberID, sunNYJatBUF, "BUF"), under(memberID))
	game := sundayGames(models.GameStateInPlay)[1]
	game.Quarter = 2
	game.Status = &models.GameStatus{DisplayClock: "8:08", Possession: "BUF", ShortDownDistanceText: "1st & 10", PossessionText: "NYJ 12", Down: 1, IsRedZone: true}
	club.seedGames(t, game)
	a := club.audience(t)
	settle := a.watch(t)

	const pickStrips = 3 // member 1's Spread and Over/Under Picks, and member 2's Spread Pick
	for _, step := range []struct {
		name   string
		change func(*models.GameStatus)
		label  string // in every strip sent
		down   string // beside it
		red    bool
	}{
		{"a turnover", func(s *models.GameStatus) { s.Label = &models.PlayLabel{Kind: models.PlayInterception, Team: "BUF"} }, "Interception BUF", ">1st &amp; 10 at NYJ 12<", true},
		{"the next play", func(s *models.GameStatus) { s.Label = nil }, "", ">BUF 1st &amp; 10 at NYJ 12<", true},
		{"a score", func(s *models.GameStatus) { s.Label = &models.PlayLabel{Kind: models.PlayTouchdown, Team: "BUF"} }, "Touchdown BUF", "", false},
		{"the score taken back", func(s *models.GameStatus) {
			s.Label = &models.PlayLabel{Kind: models.PlayTouchdown, WipedOut: true}
		}, "Touchdown wiped out", "", false},
	} {
		step.change(game.Status)
		club.seedGames(t, game)
		settle()
		a.each(t, func(l listener, sent []message) {
			if want := gameRow + " " + pickRows; events(sent) != want {
				t.Fatalf("%s: %s was sent %q; want %q", step.name, l.who, events(sent), want)
			}
			// A row and its strip are swapped in separately.
			if game, picks := len(targets(sent[0].data)), len(targets(sent[1].data)); game != 2 || picks != 2*pickStrips {
				t.Errorf("%s: %s was sent %d elements of the game and %d of its picks; want 2 and %d", step.name, l.who, game, picks, 2*pickStrips)
			}
			all, strips := data(sent), 1+pickStrips
			if got := strings.Count(all, `play-label">`+step.label+`<`); step.label != "" && got != strips || step.label == "" && strings.Contains(all, "play-label") {
				t.Errorf("%s: %s was sent %q %d times; want it in %d strips", step.name, l.who, step.label, got, strips)
			}
			if step.down != "" && strings.Count(all, step.down) != strips || step.down == "" && strings.Contains(all, "1st &amp; 10") {
				t.Errorf("%s: %s was sent the down wrong; want %q in %d strips", step.name, l.who, step.down, strips)
			}
			if got := strings.Contains(all, "Red zone"); got != step.red {
				t.Errorf("%s: %s was sent a red zone: %t; want %t", step.name, l.who, got, step.red)
			}
			if len(picksOn(all, monKCatDEN)) != 0 {
				t.Errorf("%s: %s was sent rows on the Monday game", step.name, l.who)
			}
			checkMatchesPage(t, l, sent, dashboardPage(t, club.dashboard(t), l.page(week), l.id))
		})
	}
}
