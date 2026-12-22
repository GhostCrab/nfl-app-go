package services_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"nfl-app-go/models"
	"nfl-app-go/services"

	"go.mongodb.org/mongo-driver/bson"
)

// Member 0 is a real member, so a change to picks that names no member, such as
// a deleted document's, must not come through as theirs.
func TestAPickChangeNamesItsMemberOrNobody(t *testing.T) {
	stored := func(memberID int) bson.M {
		raw, err := bson.Marshal(models.WeeklyPicks{UserID: memberID, Season: 2027, Week: 2})
		if err != nil {
			t.Fatal(err)
		}
		var doc bson.M
		if err := bson.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		return bson.M{"fullDocument": doc}
	}
	for _, tc := range []struct {
		name      string
		change    bson.M
		operation string
		member    int
	}{
		{"member 0 saves", stored(0), "replace", 0},
		{"member 3 saves", stored(3), "insert", 3},
		{"a document is deleted", bson.M{"documentKey": bson.M{"_id": "a"}}, "delete", -1},
		{"the updated document is already gone", bson.M{}, "update", -1},
	} {
		if got := services.ChangeInfo(tc.change, "weekly_picks", tc.operation).UserID; got != tc.member {
			t.Errorf("%s: the change names member %d; want %d", tc.name, got, tc.member)
		}
	}
}

// The watcher passes on the game changes that open dashboards must follow: a new
// game, a new state, score, quarter or status, and a new start time, which moves
// the game's Reveal Time. A new line is not one of them.
func TestTheWatcherPassesOnGameChangesDashboardsMustFollow(t *testing.T) {
	store := newClubStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	stream, err := store.db.GetCollection("games").Watch(ctx, services.WatchedGameChanges())
	if err != nil {
		t.Fatalf("watch games: %v", err)
	}
	defer stream.Close(ctx)

	g := game(980, 2, pacific(time.September, 19, 13, 0), models.GameStateScheduled)
	store.seedGames(t, g)
	for _, change := range []func(){
		func() { g.Odds = &models.Odds{Spread: -7, OU: 50} },
		func() { g.Date = pacific(time.September, 21, 17, 0) },
		func() { g.State = models.GameStateInPlay },
		func() { g.HomeScore = 7 },
		func() { g.AwayScore = 3 },
		func() { g.Quarter = 2 },
		func() { g.Status = &models.GameStatus{DisplayClock: "2:00"} },
	} {
		change()
		store.seedGames(t, g)
	}

	var got []string
	for len(got) < 7 && stream.Next(ctx) {
		var change struct {
			Operation   string `bson:"operationType"`
			Description struct {
				Updated bson.M `bson:"updatedFields"`
			} `bson:"updateDescription"`
		}
		if err := stream.Decode(&change); err != nil {
			t.Fatal(err)
		}
		name := change.Operation
		for field := range change.Description.Updated {
			name = field
		}
		got = append(got, name)
	}
	if want := "[insert date state homeScore awayScore quarter status]"; fmt.Sprint(got) != want {
		t.Errorf("the watcher passed on %v (%v); want %s", got, stream.Err(), want)
	}
}
