package mcpserver_test

import (
	"context"
	"fmt"
	"sort"
	"testing"

	"nfl-app-go/database"
	"nfl-app-go/database/mongotest"
	"nfl-app-go/mcpserver"
	"nfl-app-go/models"
	"nfl-app-go/services"
)

// These tests sit at Seam 3: the real ClubData adapter, over the real game
// service and repositories, against a throwaway database from the test harness.
// Each test seeds its own hand-built games and picks.

// ESPN team IDs for Spread Picks, and the stored ID of an Over pick.
const (
	detTeamID  = 8
	gbTeamID   = 9
	phiTeamID  = 21
	larTeamID  = 14
	kcTeamID   = 12
	overTeamID = 99
)

// mongoClub is a ClubData adapter over a fresh throwaway database, plus the
// repositories used to seed it and the parlay scorer it reads scores from.
type mongoClub struct {
	club        *mcpserver.ServiceClubData
	games       *database.MongoGameRepository
	weeklyPicks *database.MongoWeeklyPicksRepository
	members     *database.MongoUserRepository
	scorer      *services.MemoryParlayScorer
	visibility  *services.PickVisibilityService
}

// newMongoClub wires the adapter over real services the way main does,
// including the two-phase scorer wiring, but starts nothing in the background.
func newMongoClub(t *testing.T) mongoClub {
	t.Helper()
	db := mongotest.New(t)
	games := database.NewMongoGameRepository(db)
	weeklyPicks := database.NewMongoWeeklyPicksRepository(db)
	members := database.NewMongoUserRepository(db)
	gameService := services.NewDatabaseGameService(games, season)
	pickService := services.NewPickService(weeklyPicks, games, members)
	parlayService := services.NewParlayService(weeklyPicks, games)
	pickService.SetSpecializedServices(parlayService,
		services.NewResultCalculationService(weeklyPicks, games, pickService),
		services.NewAnalyticsService(weeklyPicks, games, members))
	scorer := services.NewMemoryParlayScorer(parlayService, pickService)
	parlayService.SetMemoryScorer(scorer)
	pickService.SetMemoryScorer(scorer)
	visibility := services.NewPickVisibilityService(gameService)
	return mongoClub{
		club: mcpserver.NewServiceClubData(mcpserver.ClubServices{
			Games:       gameService,
			WeeklyPicks: weeklyPicks,
			Members:     members,
			Visibility:  visibility,
			Scores:      scorer,
		}),
		games:       games,
		weeklyPicks: weeklyPicks,
		members:     members,
		scorer:      scorer,
		visibility:  visibility,
	}
}

func (m mongoClub) seedMember(t *testing.T, id int, name string) {
	t.Helper()
	if err := m.members.CreateUser(&models.User{ID: id, Name: name, Email: fmt.Sprintf("member%d@example.test", id)}); err != nil {
		t.Fatalf("seed member: %v", err)
	}
}

func (m mongoClub) seedGames(t *testing.T, games []models.Game) {
	t.Helper()
	ptrs := make([]*models.Game, len(games))
	for i := range games {
		ptrs[i] = &games[i]
	}
	if err := m.games.BulkUpsertGames(ptrs); err != nil {
		t.Fatalf("seed games: %v", err)
	}
}

func (m mongoClub) seedPicks(t *testing.T, member, week int, picks ...models.Pick) {
	t.Helper()
	weekly := &models.WeeklyPicks{UserID: member, Season: season, Week: week, Picks: picks}
	if err := m.weeklyPicks.Upsert(context.Background(), weekly); err != nil {
		t.Fatalf("seed picks: %v", err)
	}
}

// pick builds a stored pick, its type decoded from the team ID as the app does.
func pick(gameID, teamID int, result models.PickResult) models.Pick {
	return models.Pick{GameID: gameID, TeamID: teamID, PickType: models.DeterminePickTypeFromLegacyTeamID(teamID), Result: result}
}

func TestServiceClubDataReturnsTheSeasonsGamesFromMongo(t *testing.T) {
	m := newMongoClub(t)
	lastSeason := models.Game{ID: 401, Season: season - 1, Week: 16, Away: "KC", Home: "DEN", Date: pt(19, 13, 30).AddDate(-1, 0, 0), State: models.GameStateCompleted}
	m.seedGames(t, append(week16Games(), lastSeason))

	got, err := m.club.SeasonGames(context.Background(), season)
	if err != nil {
		t.Fatalf("SeasonGames: %v", err)
	}

	want := week16Games()
	if len(got) != len(want) {
		t.Fatalf("SeasonGames(%d) returned %d games; want %d (only this season's)", season, len(got), len(want))
	}
	byID := map[int]models.Game{}
	for _, g := range got {
		byID[g.ID] = g
	}
	for _, w := range want {
		g, ok := byID[w.ID]
		if !ok {
			t.Fatalf("game %d (%s @ %s) missing from SeasonGames", w.ID, w.Away, w.Home)
		}
		if g.Away != w.Away || g.Home != w.Home || g.Week != w.Week || g.State != w.State {
			t.Errorf("game %d = %s @ %s week %d %s; want %s @ %s week %d %s", w.ID, g.Away, g.Home, g.Week, g.State, w.Away, w.Home, w.Week, w.State)
		}
		if !g.Date.Equal(w.Date) {
			t.Errorf("game %d kicks off %v; want %v", w.ID, g.Date, w.Date)
		}
		if (g.Odds == nil) != (w.Odds == nil) || (w.Odds != nil && *g.Odds != *w.Odds) {
			t.Errorf("game %d odds = %+v; want %+v", w.ID, g.Odds, w.Odds)
		}
	}
}

func TestServiceClubDataReturnsNoGamesForAnEmptySeason(t *testing.T) {
	m := newMongoClub(t)

	got, err := m.club.SeasonGames(context.Background(), season)
	if err != nil {
		t.Fatalf("SeasonGames: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("SeasonGames on an empty database returned %d games", len(got))
	}
}

func TestServiceClubDataReturnsOnlyTheMembersPicksForTheWeek(t *testing.T) {
	m := newMongoClub(t)
	m.seedGames(t, week16Games())
	// Member 0 is a real club member, so the week's picks must not be
	// confused with "no member".
	m.seedPicks(t, 0, 16, pick(satDETatGB, detTeamID, models.PickResultPending), pick(satDETatGB, overTeamID, models.PickResultPending), pick(thuLARatSEA, larTeamID, models.PickResultWin))
	m.seedPicks(t, 0, 17, pick(friDALatPHI, phiTeamID, models.PickResultPending))
	m.seedPicks(t, 1, 16, pick(satDETatGB, gbTeamID, models.PickResultPending))

	got, err := m.club.MemberPicks(context.Background(), 0, season, 16)
	if err != nil {
		t.Fatalf("MemberPicks: %v", err)
	}

	type stored struct {
		gameID, teamID int
		pickType       models.PickType
		result         models.PickResult
	}
	var gotPicks []stored
	for _, p := range got {
		gotPicks = append(gotPicks, stored{p.GameID, p.TeamID, p.PickType, p.Result})
	}
	sort.Slice(gotPicks, func(i, j int) bool {
		if gotPicks[i].gameID != gotPicks[j].gameID {
			return gotPicks[i].gameID < gotPicks[j].gameID
		}
		return gotPicks[i].teamID < gotPicks[j].teamID
	})
	want := []stored{
		{thuLARatSEA, larTeamID, models.PickTypeSpread, models.PickResultWin},
		{satDETatGB, detTeamID, models.PickTypeSpread, models.PickResultPending},
		{satDETatGB, overTeamID, models.PickTypeOverUnder, models.PickResultPending},
	}
	if len(gotPicks) != len(want) {
		t.Fatalf("member 0's week 16 picks = %+v; want %+v", gotPicks, want)
	}
	for i := range want {
		if gotPicks[i] != want[i] {
			t.Fatalf("member 0's week 16 picks = %+v; want %+v", gotPicks, want)
		}
	}
}

func TestServiceClubDataReturnsAnEmptyWeekWhenTheMemberHasNoPicks(t *testing.T) {
	m := newMongoClub(t)
	m.seedGames(t, week16Games())
	m.seedPicks(t, 1, 16, pick(satDETatGB, gbTeamID, models.PickResultPending))

	got, err := m.club.MemberPicks(context.Background(), 0, season, 16)
	if err != nil {
		t.Fatalf("MemberPicks: %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("MemberPicks for a week with no picks = %#v; want an empty, non-nil slice", got)
	}
}

func TestGetTodayOverTheMongoAdapterSeesStoredPicks(t *testing.T) {
	m := newMongoClub(t)
	m.seedGames(t, week16Games())
	m.seedPicks(t, memberID, 16, pick(satDETatGB, detTeamID, models.PickResultPending), pick(satBUFatNE, overTeamID, models.PickResultPending))

	out, _ := callToday(t, connect(t, m.club, pt(19, 9, 0)))

	if out.GameDay == nil {
		t.Fatalf("get_today on Saturday Dec 19 has no Game Day")
	}
	if len(out.GameDay.MyPicks) != 2 {
		t.Fatalf("get_today shows %d of the member's picks; want the 2 stored for Saturday", len(out.GameDay.MyPicks))
	}
	if out.GameDay.PickAlert.Active {
		t.Errorf("Pick Alert raised with two stored picks on today's Game Day")
	}
}

func TestServiceClubDataWithholdsPicksTheSiteWouldHide(t *testing.T) {
	m := newMongoClub(t)
	m.seedMember(t, 0, "Alice")
	m.seedMember(t, memberID, "Me")
	// Friday Dec 18, 9 AM PT: Thursday's game is final, so its picks are
	// revealed; Saturday's picks stay hidden until 10 AM Saturday.
	m.visibility.SetDebugDateTime(pt(18, 9, 0))
	games := week16Games()
	games[0].State, games[0].AwayScore, games[0].HomeScore = models.GameStateCompleted, 27, 20 // LAR @ SEA
	m.seedGames(t, games)
	m.seedPicks(t, 0, 16, pick(thuLARatSEA, larTeamID, models.PickResultWin), pick(satDETatGB, detTeamID, models.PickResultPending), pick(satBUFatNE, overTeamID, models.PickResultPending))
	m.seedPicks(t, 0, 17, pick(friDALatPHI, phiTeamID, models.PickResultPending))
	m.seedPicks(t, memberID, 16, pick(satDETatGB, gbTeamID, models.PickResultPending))

	got, err := m.club.VisiblePicks(context.Background(), season, 16, memberID)
	if err != nil {
		t.Fatalf("VisiblePicks: %v", err)
	}

	byMember := map[int]mcpserver.MemberPicks{}
	for _, mp := range got {
		byMember[mp.MemberID] = mp
	}
	if len(byMember) != 2 {
		t.Fatalf("VisiblePicks returned members %+v; want Alice and the viewer", got)
	}
	alice := byMember[0]
	if alice.Name != "Alice" || alice.Hidden != 2 || len(alice.Picks) != 1 || alice.Picks[0].GameID != thuLARatSEA {
		t.Errorf("Alice = %+v; want only her pick on Thursday's final game, with 2 hidden", alice)
	}
	for _, p := range alice.Picks {
		if p.GameID != thuLARatSEA {
			t.Errorf("Alice's pick on game %d leaked to member %d", p.GameID, memberID)
		}
	}
	// The site always shows a member their own picks.
	me := byMember[memberID]
	if me.Name != "Me" || me.Hidden != 0 || len(me.Picks) != 1 || me.Picks[0].GameID != satDETatGB {
		t.Errorf("viewer = %+v; want their own pick on Saturday's hidden game, unfiltered", me)
	}
}

func TestServiceClubDataReadsSeasonScoresFromTheParlayScorer(t *testing.T) {
	m := newMongoClub(t)
	m.seedMember(t, 0, "Alice")
	m.seedMember(t, 1, "Bob")
	games := week16Games()
	games[0].State, games[0].AwayScore, games[0].HomeScore = models.GameStateCompleted, 27, 20 // LAR @ SEA
	lastSeason := models.Game{ID: 401, Season: season - 1, Week: 16, Away: "KC", Home: "DEN", Date: pt(19, 13, 30).AddDate(-1, 0, 0), State: models.GameStateCompleted}
	m.seedGames(t, append(games, lastSeason))
	// Alice wins Thursday's Daily Parlay with two picks; Bob's lone pick isn't eligible.
	m.seedPicks(t, 0, 16, pick(thuLARatSEA, larTeamID, models.PickResultWin), pick(thuLARatSEA, overTeamID, models.PickResultWin))
	m.seedPicks(t, 1, 16, pick(thuLARatSEA, larTeamID, models.PickResultWin))
	lastYear := &models.WeeklyPicks{UserID: 1, Season: season - 1, Week: 16, Picks: []models.Pick{pick(401, kcTeamID, models.PickResultWin), pick(401, overTeamID, models.PickResultWin)}}
	if err := m.weeklyPicks.Upsert(context.Background(), lastYear); err != nil {
		t.Fatalf("seed last season's picks: %v", err)
	}
	// main warms the scorer at boot; here only the seeded weeks are scored.
	for _, s := range []int{season, season - 1} {
		if err := m.scorer.CalculateAndStoreWeekScores(context.Background(), s, 16); err != nil {
			t.Fatalf("score season %d week 16: %v", s, err)
		}
	}

	got, err := m.club.SeasonScores(context.Background(), season)
	if err != nil {
		t.Fatalf("SeasonScores: %v", err)
	}

	byMember := map[int]mcpserver.MemberScores{}
	for _, s := range got {
		byMember[s.MemberID] = s
	}
	if len(byMember) != 2 {
		t.Fatalf("SeasonScores returned %+v; want Alice and Bob", got)
	}
	if a := byMember[0]; a.Name != "Alice" || a.WeekPoints[16] != 2 {
		t.Errorf("Alice = %+v; want 2 points in week 16", a)
	}
	if b := byMember[1]; b.Name != "Bob" || b.WeekPoints[16] != 0 {
		t.Errorf("Bob = %+v; want 0 points in week 16 (last season's points don't count)", b)
	}
	for _, s := range got {
		for week, points := range s.WeekPoints {
			if week != 16 && points != 0 {
				t.Errorf("%s has %d points in unscored week %d", s.Name, points, week)
			}
		}
	}
}
