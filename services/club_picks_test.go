package services_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"nfl-app-go/models"
	"nfl-app-go/services"
)

// Seam 3 tests for the club picks module at its interface: a week's picks as
// each kind of viewer may see them, over a throwaway database with "now" fixed.

const (
	otherMember = 1
	adminID     = models.AdminMemberID
	revealGame  = 901
)

// pacific is a moment in the 2027 season, Pacific time. Week 2 runs from
// Wednesday, September 15 to Tuesday, September 21; Thanksgiving is November 25.
func pacific(month time.Month, day, hour, minute int) time.Time {
	return time.Date(newSeason, month, day, hour, minute, 0, 0, models.GetPacificTimeLocation())
}

func (c clubStore) seedMembers(t *testing.T, names map[int]string) {
	t.Helper()
	for id, name := range names {
		if err := c.members.CreateUser(&models.User{ID: id, Name: name, Email: fmt.Sprintf("member%d@example.test", id)}); err != nil {
			t.Fatalf("seed member %d: %v", id, err)
		}
	}
}

func (c clubStore) seedGames(t *testing.T, games ...*models.Game) {
	t.Helper()
	if err := c.games.BulkUpsertGames(games); err != nil {
		t.Fatalf("seed games: %v", err)
	}
}

func (c clubStore) seedPicks(t *testing.T, memberID, week int, picks ...models.Pick) {
	t.Helper()
	if err := c.weeklyPicks.Upsert(context.Background(), &models.WeeklyPicks{UserID: memberID, Season: newSeason, Week: week, Picks: picks}); err != nil {
		t.Fatalf("seed picks for member %d: %v", memberID, err)
	}
}

// clubPicksAt is the club picks module with "now" fixed.
func (c clubStore) clubPicksAt(now time.Time) *services.ClubPicks {
	return c.newPickServices(func() time.Time { return now }).ClubPicks
}

func readWeek(t *testing.T, club *services.ClubPicks, viewer services.Viewer, week int) *services.ClubWeek {
	t.Helper()
	got, err := club.Week(context.Background(), viewer, newSeason, week)
	if err != nil {
		t.Fatalf("Week for %v: %v", viewer, err)
	}
	return got
}

// entry is a member's entry in a week.
func entry(t *testing.T, week *services.ClubWeek, memberID int) *models.UserPicks {
	t.Helper()
	for _, up := range week.Members {
		if up.UserID == memberID {
			return up
		}
	}
	t.Fatalf("member %d has no entry in the week", memberID)
	return nil
}

func game(id, week int, at time.Time, state models.GameState) *models.Game {
	return &models.Game{ID: id, Season: newSeason, Week: week, Away: "NYJ", Home: "BUF", Date: at, State: state, Odds: &models.Odds{Spread: -3, OU: 44.5}}
}

func signedIn(id int) *models.User { return &models.User{ID: id} }

// A pick shows to a Visitor, another member and the admin outside Admin Mode
// only from its Reveal Time. Its owner and Admin Mode always see it. Until
// then the others are told how many picks are hidden, and on which day.
func TestPicksShowFromTheirRevealTime(t *testing.T) {
	const sep, nov = time.September, time.November
	cases := []struct {
		name     string
		posted   time.Time
		state    models.GameState
		revealed time.Time
		day      string
	}{
		{"Wednesday at the posted start", pacific(sep, 15, 17, 20), models.GameStateScheduled, pacific(sep, 15, 17, 20), "Wednesday"},
		{"Thursday at 5 PM", pacific(sep, 16, 17, 15), models.GameStateScheduled, pacific(sep, 16, 17, 0), "Thursday"},
		{"Thanksgiving at 10 AM", pacific(nov, 25, 13, 30), models.GameStateScheduled, pacific(nov, 25, 10, 0), "Thursday"},
		{"the Thursday before Thanksgiving at 5 PM", pacific(nov, 18, 17, 15), models.GameStateScheduled, pacific(nov, 18, 17, 0), "Thursday"},
		{"Friday at 10 AM Saturday", pacific(sep, 17, 17, 0), models.GameStateScheduled, pacific(sep, 18, 10, 0), "Friday"},
		{"Saturday at 10 AM", pacific(sep, 18, 13, 30), models.GameStateScheduled, pacific(sep, 18, 10, 0), "Saturday"},
		{"Sunday at 10 AM", pacific(sep, 19, 17, 20), models.GameStateScheduled, pacific(sep, 19, 10, 0), "Sunday"},
		{"Monday at the posted start", pacific(sep, 20, 17, 15), models.GameStateScheduled, pacific(sep, 20, 17, 15), "Monday"},
		{"Tuesday at the posted start", pacific(sep, 21, 17, 0), models.GameStateScheduled, pacific(sep, 21, 17, 0), "Tuesday"},
		{"postponed Sunday game still at 10 AM", pacific(sep, 19, 13, 0), models.GameStatePostponed, pacific(sep, 19, 10, 0), "Sunday"},
		{"cancelled Monday game still at the posted start", pacific(sep, 20, 17, 15), models.GameStateCancelled, pacific(sep, 20, 17, 15), "Monday"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := newClubStore(t)
			store.seedMembers(t, map[int]string{member: "Owner", otherMember: "Other", adminID: "Admin"})
			store.seedGames(t, game(revealGame, 2, tc.posted, tc.state))
			store.seedPicks(t, member, 2, spreadPick(revealGame, "BUF", models.PickResultPending))

			for _, at := range []struct {
				moment   time.Time
				revealed bool
			}{{tc.revealed.Add(-time.Second), false}, {tc.revealed, true}} {
				club := store.clubPicksAt(at.moment)
				for _, v := range []struct {
					name   string
					viewer services.Viewer
					always bool
				}{
					{"a Visitor", services.ViewerFor(nil, false), false},
					{"a forgotten viewer", services.Viewer{}, false},
					{"another member", services.ViewerFor(signedIn(otherMember), false), false},
					{"another member's agent", services.MemberViewer(otherMember), false},
					{"another member asking for Admin Mode", services.ViewerFor(signedIn(otherMember), true), false},
					{"a Visitor asking for Admin Mode", services.ViewerFor(nil, true), false},
					{"the admin outside Admin Mode", services.ViewerFor(signedIn(adminID), false), false},
					{"the admin's agent", services.MemberViewer(adminID), false},
					{"the owner", services.ViewerFor(signedIn(member), false), true},
					{"the admin in Admin Mode", services.ViewerFor(signedIn(adminID), true), true},
				} {
					owner := entry(t, readWeek(t, club, v.viewer, 2), member)
					sees := at.revealed || v.always
					if (len(owner.Picks) == 1) != sees {
						t.Errorf("at %s %s sees %d picks; want to see it: %t", at.moment.Format("Mon 15:04:05"), v.name, len(owner.Picks), sees)
					}
					if sees != (len(owner.HiddenPickCounts) == 0) || (!sees && owner.HiddenPickCounts[tc.day] != 1) {
						t.Errorf("at %s %s is told of hidden picks %v; want one on %s only while it is hidden", at.moment.Format("Mon 15:04:05"), v.name, owner.HiddenPickCounts, tc.day)
					}
				}
			}
		})
	}
}

// Kickoff reveals a game's picks even before its Reveal Time: a London game
// starts at 6:30 AM PT, hours before 10 AM. A delayed game is not under way, so
// it still follows its Reveal Time, and so does one with no posted start.
func TestKickoffRevealsPicksBeforeTheirRevealTime(t *testing.T) {
	for _, tc := range []struct {
		name   string
		posted time.Time
		state  models.GameState
		sees   bool
	}{
		{"under way", pacific(time.September, 19, 6, 30), models.GameStateInPlay, true},
		{"final", pacific(time.September, 19, 6, 30), models.GameStateCompleted, true},
		{"delayed past its posted start", pacific(time.September, 19, 6, 30), models.GameStateScheduled, false},
		{"postponed before its Reveal Time", pacific(time.September, 19, 6, 30), models.GameStatePostponed, false},
		{"no posted start", time.Time{}, models.GameStateScheduled, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newClubStore(t)
			store.seedMembers(t, map[int]string{member: "Owner"})
			store.seedGames(t, game(revealGame, 2, tc.posted, tc.state))
			store.seedPicks(t, member, 2, spreadPick(revealGame, "BUF", models.PickResultPending))

			week := readWeek(t, store.clubPicksAt(pacific(time.September, 19, 7, 0)), services.Viewer{}, 2)
			if got := len(entry(t, week, member).Picks) == 1; got != tc.sees {
				t.Errorf("a Visitor at 7 AM Sunday sees the pick: %t; want %t", got, tc.sees)
			}
		})
	}
}

// A pick on a game the week doesn't have can't be judged, so nobody gets it.
func TestAPickOnAnUnknownGameIsWithheld(t *testing.T) {
	store := newClubStore(t)
	store.seedMembers(t, map[int]string{member: "Owner", adminID: "Admin"})
	store.seedGames(t, game(revealGame, 3, pacific(time.September, 19, 13, 0), models.GameStateCompleted))
	store.seedPicks(t, member, 2, spreadPick(revealGame, "BUF", models.PickResultPending), spreadPick(999, "NE", models.PickResultPending))

	club := store.clubPicksAt(pacific(time.December, 1, 12, 0))
	for _, viewer := range []services.Viewer{{}, services.MemberViewer(member), services.ViewerFor(signedIn(adminID), true)} {
		if got := entry(t, readWeek(t, club, viewer, 2), member).Picks; len(got) != 0 {
			t.Errorf("%v gets %d picks on games week 2 doesn't have; want none", viewer, len(got))
		}
	}
	picks, err := club.Season(context.Background(), services.Viewer{}, newSeason)
	if err != nil || len(picks) != 1 || picks[0].GameID != revealGame {
		t.Errorf("the season's picks = %+v, %v; want only the one on a game the season has", picks, err)
	}
}

// Game reads fail on a game document that can't be decoded.
func (c clubStore) breakGames(t *testing.T, week int) {
	t.Helper()
	if _, err := c.db.GetCollection("games").InsertOne(context.Background(), map[string]any{"id": 999, "season": newSeason, "week": week, "date": "not a date"}); err != nil {
		t.Fatalf("store a broken game: %v", err)
	}
}

func TestPicksThatCannotBeJudgedAreAnErrorWithNoPicks(t *testing.T) {
	store := newClubStore(t)
	store.seedMembers(t, map[int]string{member: "Owner"})
	store.seedGames(t, game(revealGame, 2, pacific(time.September, 19, 13, 0), models.GameStateCompleted))
	store.seedPicks(t, member, 2, spreadPick(revealGame, "BUF", models.PickResultWin))
	store.breakGames(t, 2)
	club := store.clubPicksAt(pacific(time.December, 1, 12, 0))

	if week, err := club.Week(context.Background(), services.Viewer{}, newSeason, 2); err == nil || week != nil {
		t.Errorf("Week = %+v, %v; want an error and no picks", week, err)
	}
	if picks, err := club.Season(context.Background(), services.Viewer{}, newSeason); err == nil || picks != nil {
		t.Errorf("Season = %+v, %v; want an error and no picks", picks, err)
	}
	if weeks, err := club.RevealedBetween(context.Background(), newSeason, time.Time{}, pacific(time.December, 1, 12, 0)); err == nil || weeks != nil {
		t.Errorf("RevealedBetween = %v, %v; want an error", weeks, err)
	}
}

// Every club member has an entry with their Club Score points, picks or not.
// The points come from the scorer, through the week shown.
func TestEveryMemberHasAnEntryWithTheirPoints(t *testing.T) {
	store := newClubStore(t)
	store.seedMembers(t, map[int]string{member: "Zoe", otherMember: "Abe", 2: "Max"})
	store.seedGames(t,
		game(910, 1, pacific(time.September, 12, 10, 0), models.GameStateCompleted),
		game(911, 1, pacific(time.September, 12, 13, 0), models.GameStateCompleted),
		game(920, 2, pacific(time.September, 19, 10, 0), models.GameStateCompleted),
		game(921, 2, pacific(time.September, 19, 13, 0), models.GameStateCompleted))
	store.seedPicks(t, member, 1, spreadPick(910, "BUF", models.PickResultWin), spreadPick(911, "BUF", models.PickResultWin), overPick(911, models.PickResultWin))
	store.seedPicks(t, member, 2, spreadPick(920, "BUF", models.PickResultWin), spreadPick(921, "BUF", models.PickResultWin))
	store.seedPicks(t, otherMember, 1, spreadPick(910, "BUF", models.PickResultWin), spreadPick(911, "BUF", models.PickResultWin))

	wired := store.newPickServices(func() time.Time { return pacific(time.September, 20, 12, 0) })
	for week := 1; week <= 2; week++ {
		if err := wired.Scorer.CalculateAndStoreWeekScores(context.Background(), newSeason, week); err != nil {
			t.Fatalf("score week %d: %v", week, err)
		}
	}

	type row struct {
		name          string
		picks         int
		total, weekly int
	}
	var got []row
	for _, up := range readWeek(t, wired.ClubPicks, services.Viewer{}, 2).Members {
		got = append(got, row{up.UserName, len(up.Picks), up.Record.ParlayPoints, up.Record.WeeklyPoints})
	}
	want := []row{{"Abe", 0, 2, 0}, {"Max", 0, 0, 0}, {"Zoe", 2, 5, 2}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("week 2 entries (name, picks, season points, week points) = %v; want %v", got, want)
	}
}

// Visible picks come ready to display: described, in game order, and grouped by
// Pacific-time Game Day. Hidden ones are only counted, by day.
func TestAWeeksPicksAreReadyToDisplay(t *testing.T) {
	const thu, sunLate, mon, tue = 930, 931, 932, 933
	store := newClubStore(t)
	store.seedMembers(t, map[int]string{member: "Owner"})
	store.seedGames(t,
		game(thu, 2, pacific(time.September, 16, 17, 15), models.GameStateCompleted),
		game(sunLate, 2, pacific(time.September, 19, 17, 20), models.GameStateScheduled),
		game(mon, 2, pacific(time.September, 20, 17, 15), models.GameStateScheduled),
		game(tue, 2, pacific(time.September, 21, 17, 0), models.GameStateScheduled))
	store.seedPicks(t, member, 2,
		spreadPick(tue, "BUF", models.PickResultPending), overPick(tue, models.PickResultPending),
		spreadPick(mon, "NYJ", models.PickResultPending),
		overPick(sunLate, models.PickResultPending), spreadPick(thu, "NYJ", models.PickResultWin))

	got := entry(t, readWeek(t, store.clubPicksAt(pacific(time.September, 19, 12, 0)), services.Viewer{}, 2), member)

	if len(got.Picks) != 2 || got.Picks[0].TeamName != "NYJ +3.0" || got.Picks[1].TeamName != "Over 44.5" {
		t.Errorf("visible picks = %+v; want Thursday's NYJ +3.0, then Sunday's Over 44.5", got.Picks)
	}
	if len(got.DailyPickGroups) != 2 || len(got.DailyPickGroups["2027-09-16"]) != 1 || len(got.DailyPickGroups["2027-09-19"]) != 1 {
		t.Errorf("Game Days = %+v; want one pick on 2027-09-16 and one on 2027-09-19", got.DailyPickGroups)
	}
	if fmt.Sprint(got.HiddenPickCounts) != "map[Monday:1 Tuesday:2]" {
		t.Errorf("hidden counts = %v; want 1 on Monday and 2 on Tuesday", got.HiddenPickCounts)
	}
}

// A game moved to a new day takes that day's Reveal Time.
func TestAGameMovedToANewDayTakesThatDaysRevealTime(t *testing.T) {
	store := newClubStore(t)
	store.seedMembers(t, map[int]string{member: "Owner"})
	store.seedPicks(t, member, 2, spreadPick(revealGame, "BUF", models.PickResultPending))
	club := store.clubPicksAt(pacific(time.September, 19, 11, 0))

	store.seedGames(t, game(revealGame, 2, pacific(time.September, 19, 13, 0), models.GameStateScheduled))
	if got := entry(t, readWeek(t, club, services.Viewer{}, 2), member); len(got.Picks) != 1 {
		t.Fatalf("Sunday's pick is hidden at 11 AM Sunday; want it shown")
	}
	store.seedGames(t, game(revealGame, 2, pacific(time.September, 21, 17, 0), models.GameStateScheduled))
	if got := entry(t, readWeek(t, club, services.Viewer{}, 2), member); len(got.Picks) != 0 || got.HiddenPickCounts["Tuesday"] != 1 {
		t.Errorf("after the move to Tuesday: %d picks shown, hidden %v; want it hidden until Tuesday", len(got.Picks), got.HiddenPickCounts)
	}
}

// Seasons before 2025 group picks into Thanksgiving's bonus days, not Game Days.
func TestASeasonBefore2025GroupsPicksByBonusDay(t *testing.T) {
	const thanksgivingGame, sundayGame = 940, 941
	at := func(day, hour int) time.Time {
		return time.Date(2024, time.November, day, hour, 0, 0, 0, models.GetPacificTimeLocation())
	}
	thanksgivingWeek := models.GetThanksgivingWeek(2024)
	thursday, sunday := game(thanksgivingGame, thanksgivingWeek, at(28, 13), models.GameStateCompleted), game(sundayGame, thanksgivingWeek, at(30, 13), models.GameStateCompleted)
	thursday.Season, sunday.Season = 2024, 2024
	store := newClubStore(t)
	store.seedMembers(t, map[int]string{member: "Owner"})
	store.seedGames(t, thursday, sunday)
	if err := store.weeklyPicks.Upsert(context.Background(), &models.WeeklyPicks{UserID: member, Season: 2024, Week: thanksgivingWeek, Picks: []models.Pick{
		spreadPick(sundayGame, "BUF", models.PickResultWin), spreadPick(thanksgivingGame, "BUF", models.PickResultWin)}}); err != nil {
		t.Fatalf("seed picks: %v", err)
	}

	week, err := store.clubPicksAt(pacific(time.September, 1, 12, 0)).Week(context.Background(), services.Viewer{}, 2024, thanksgivingWeek)
	if err != nil {
		t.Fatalf("Week: %v", err)
	}
	got := entry(t, week, member)
	if len(got.Picks) != 2 || len(got.BonusThursdayPicks) != 1 || got.BonusThursdayPicks[0].TeamName != "BUF -3.0" || len(got.DailyPickGroups) != 0 {
		t.Errorf("entry = %+v; want both picks, one of them a described Thursday bonus pick, and no Game Days", got)
	}
}

// The season read, for analytics, judges each pick by its own game.
func TestASeasonHoldsOnlyPicksTheViewerMaySee(t *testing.T) {
	store := newClubStore(t)
	store.seedMembers(t, map[int]string{member: "Owner", adminID: "Admin"})
	store.seedGames(t,
		game(950, 1, pacific(time.September, 12, 10, 0), models.GameStateCompleted),
		game(951, 2, pacific(time.September, 19, 10, 0), models.GameStateScheduled))
	store.seedPicks(t, member, 1, spreadPick(950, "BUF", models.PickResultWin))
	store.seedPicks(t, member, 2, spreadPick(951, "BUF", models.PickResultPending))
	store.seedPicks(t, otherMember, 2, spreadPick(951, "NYJ", models.PickResultPending))
	club := store.clubPicksAt(pacific(time.September, 18, 12, 0))

	for _, tc := range []struct {
		viewer services.Viewer
		want   string
	}{
		{services.Viewer{}, "map[0:[950]]"},
		{services.MemberViewer(member), "map[0:[950 951]]"},
		{services.ViewerFor(signedIn(adminID), true), "map[0:[950 951] 1:[951]]"},
	} {
		picks, err := club.Season(context.Background(), tc.viewer, newSeason)
		if err != nil {
			t.Fatalf("Season for %v: %v", tc.viewer, err)
		}
		got := map[int][]int{}
		for _, p := range picks {
			got[p.UserID] = append(got[p.UserID], p.GameID)
		}
		if fmt.Sprint(got) != tc.want {
			t.Errorf("%v sees games by member %v; want %s", tc.viewer, got, tc.want)
		}
	}
}

// Back-to-back checks report each week's Reveal Time once, including one that
// falls exactly on a check.
func TestRevealedBetweenNamesEachWeekOnce(t *testing.T) {
	store := newClubStore(t)
	kickedOff := game(960, 1, pacific(time.September, 13, 17, 15), models.GameStateInPlay)
	store.seedGames(t, kickedOff,
		game(961, 2, pacific(time.September, 19, 10, 0), models.GameStateScheduled),
		game(962, 2, pacific(time.September, 19, 13, 0), models.GameStateScheduled),
		game(963, 3, pacific(time.September, 23, 17, 15), models.GameStateScheduled),
		game(964, 4, time.Time{}, models.GameStateScheduled))
	club := store.clubPicksAt(time.Now())

	sunday := pacific(time.September, 19, 10, 0)
	for _, tc := range []struct {
		name     string
		from, to time.Time
		want     string
	}{
		{"the minute before 10 AM Sunday", sunday.Add(-2 * time.Minute), sunday.Add(-time.Minute), "[]"},
		{"a check at 10 AM exactly", sunday.Add(-time.Minute), sunday, "[2]"},
		{"the check after it", sunday, sunday.Add(time.Minute), "[]"},
		{"a game under way by the time of the check", pacific(time.September, 13, 17, 14), pacific(time.September, 13, 17, 16), "[1]"},
		{"a gap over several weeks", time.Time{}, pacific(time.September, 23, 17, 0), "[1 2 3]"},
	} {
		weeks, err := club.RevealedBetween(context.Background(), newSeason, tc.from, tc.to)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if fmt.Sprint(weeks) != tc.want {
			t.Errorf("%s: weeks %v; want %s", tc.name, weeks, tc.want)
		}
	}
}
