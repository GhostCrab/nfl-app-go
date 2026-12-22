package handlers_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"nfl-app-go/handlers"
	"nfl-app-go/models"
	"nfl-app-go/services"
)

// Seam 3 tests for the club picks the Analytics page counts: the real handler,
// services and templates over a throwaway database.

// analytics is the Analytics page's handler, with season as CURRENT_SEASON.
func (c clubSite) analytics(t *testing.T) http.Handler {
	t.Helper()
	page := handlers.NewAnalyticsHandler(parseTemplates(t), c.gameService, c.wired.ClubPicks, services.NewDatabaseUserService(c.members), season, c.now)
	return http.HandlerFunc(page.ShowAnalytics)
}

// thursdayAt is a moment on week 2's Thursday, September 16, 2027.
func thursdayAt(hour int) time.Time {
	return time.Date(season, time.September, 16, hour, 0, 0, 0, models.GetPacificTimeLocation())
}

// newClubWithThursdayPicks is a club whose season is settled, so Analytics opens
// at Season Final and counts every week. Member One's two picks are on a 1 PM
// Thursday game that was called off, the one kind of pick the page would count
// before its Reveal Time (5 PM) if it read picks unfiltered.
func newClubWithThursdayPicks(t *testing.T, now func() time.Time) clubSite {
	t.Helper()
	club := newClubSite(t, now)
	club.seedMember(t, memberID, "Member One")
	club.seedGames(t, &models.Game{ID: thuLARatSEA, Season: season, Week: week, Away: "LAR", Home: "SEA", Date: thursdayAt(13),
		State: models.GameStatePostponed, Odds: &models.Odds{Spread: -3, OU: 44.5}})
	club.seedPicks(t, memberID, memberPick(thuLARatSEA, team("SEA"), models.PickTypeSpread, models.PickResultVoid))
	return club
}

const finalURL = "/analytics?season=2027&week=final"

// Everyone gets the page a Visitor gets, the pick's owner and the admin asking
// for Admin Mode included. Its member tables show only once a pick counts.
func TestAnalyticsCountsNoPickBeforeItsRevealTime(t *testing.T) {
	now := thursdayAt(14)
	page := newClubWithThursdayPicks(t, func() time.Time { return now }).analytics(t)
	for _, id := range []int{visitor, memberID, adminID} {
		for hour, shows := range map[int]bool{14: false, 17: true} {
			now = thursdayAt(hour)
			code, body := get(page, finalURL+"&admin=true", id)
			if code != http.StatusOK || strings.Contains(body, "Member One") != shows {
				t.Errorf("viewer %d at %d:00: status %d, Member One's pick counted: %t; want %t", id, hour, code, !shows, shows)
			}
		}
	}
}

func TestAnalyticsShowsNothingWhenPicksCannotBeJudged(t *testing.T) {
	club := newClubWithThursdayPicks(t, at(thursdayAt(17)))
	games, err := club.gameService.GetGamesBySeason(season)
	if err != nil {
		t.Fatal(err)
	}
	// The page can read its games, and the club picks module can't.
	club.gameService = pageGames{games: games}
	page := club.analytics(t)
	if _, err := club.db.GetCollection("games").InsertOne(context.Background(), map[string]any{"id": 999, "season": season, "week": week, "date": "not a date"}); err != nil {
		t.Fatalf("store a broken game: %v", err)
	}

	code, body := get(page, finalURL, visitor)
	if code != http.StatusInternalServerError || strings.Contains(body, "Member One") {
		t.Errorf("status %d, %d bytes; want an error page naming no member", code, len(body))
	}
}
