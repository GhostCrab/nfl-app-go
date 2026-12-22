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

// Calling off a hidden game, and putting it back, sends every viewer the same
// messages whoever picked it and however many picks they made. A message more
// for a pick would tell the club who made it. The owners still see their picks
// turn Void, and back, without a reload.
func TestCallingOffAHiddenGameDoesNotShowWhoPickedIt(t *testing.T) {
	want := fmt.Sprintf("%s[game-804 game-expansion-804]\n%s[club-scores-2027-2]\n%s%v", gameRow, scores, section, everySection)
	for _, tc := range []struct {
		name  string
		picks map[int][]models.Pick
	}{
		{"nobody picked it", nil},
		{"member 1 made one pick", map[int][]models.Pick{memberID: {on(memberID, sunNYJatBUF, "BUF")}}},
		{"member 1 made both", map[int][]models.Pick{memberID: {on(memberID, sunNYJatBUF, "BUF"), under(memberID)}}},
		{"member 2 made both, and one on another game", map[int][]models.Pick{otherMemberID: {on(otherMemberID, sunNYJatBUF, "NYJ"), under(otherMemberID), on(otherMemberID, monKCatDEN, "DEN")}}},
		{"both made picks", map[int][]models.Pick{memberID: {under(memberID)}, otherMemberID: {on(otherMemberID, sunNYJatBUF, "NYJ"), under(otherMemberID)}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			club := newClubSite(t, at(beforeSundayReveal))
			club.seedMember(t, memberID, "Member One")
			club.seedMember(t, otherMemberID, "Member Two")
			club.seedMember(t, adminID, "Admin")
			club.seedGames(t, sundayGames(models.GameStateScheduled)[1], mondayGame())
			for id, picks := range tc.picks {
				club.seedPicks(t, id, picks...)
			}
			a := club.audience(t)
			settle := a.watch(t)

			for _, state := range []models.GameState{models.GameStatePostponed, models.GameStateCancelled, models.GameStateScheduled} {
				club.seedGames(t, sundayGames(state)[1])
				settle()
				a.each(t, func(l listener, sent []message) {
					if got := transcript(sent); got != want {
						t.Errorf("%s: %s was sent\n%s\nwant, whoever picked the game\n%s", state, l.who, got, want)
					}
					voids := 0
					for id, picks := range tc.picks {
						if l.owns(id) != picksOn(data(sent), sunNYJatBUF)[id] {
							t.Errorf("%s: %s was sent member %d's picks on it: %t", state, l.who, id, !l.owns(id))
						}
						for _, pick := range picks {
							if l.owns(id) && pick.GameID == sunNYJatBUF && state != models.GameStateScheduled {
								voids++
							}
						}
					}
					if got := strings.Count(data(sent), ">Void</span>"); got != voids {
						t.Errorf("%s: %s was sent %d Void picks; want %d", state, l.who, got, voids)
					}
				})
			}
		})
	}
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
