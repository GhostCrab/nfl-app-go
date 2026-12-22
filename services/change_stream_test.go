package services_test

import (
	"testing"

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
