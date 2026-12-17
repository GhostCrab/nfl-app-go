package mongotest

import (
	"context"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/bson"
)

func TestCheckDatabaseNameRefusesAnythingButAPrefixedThrowawayName(t *testing.T) {
	cases := []struct {
		name   string
		db     string
		appDB  string
		refuse bool
	}{
		{"prefixed throwaway name", "nfltest_3f9a1c", "nfl_app", false},
		{"the app's database", "nfl_app", "nfl_app", true},
		{"missing the prefix", "scratch_3f9a1c", "nfl_app", true},
		{"prefix alone", "nfltest_", "nfl_app", true},
		{"prefixed but equal to the app's configured name", "nfltest_shared", "nfltest_shared", true},
		{"prefix in the middle", "ops_nfltest_1", "nfl_app", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkDatabaseName(tc.db, tc.appDB)
			if tc.refuse && err == nil {
				t.Fatalf("checkDatabaseName(%q, app %q) allowed it; want refusal", tc.db, tc.appDB)
			}
			if !tc.refuse && err != nil {
				t.Fatalf("checkDatabaseName(%q, app %q) refused: %v", tc.db, tc.appDB, err)
			}
		})
	}
}

func TestNewGivesEachTestItsOwnPrefixedDatabaseAndDropsIt(t *testing.T) {
	var first, second string
	t.Run("first", func(t *testing.T) {
		db := New(t)
		first = db.GetCollection("probe").Database().Name()
		if _, err := db.GetCollection("probe").InsertOne(context.Background(), bson.M{"n": 1}); err != nil {
			t.Fatalf("insert into throwaway database: %v", err)
		}
	})
	t.Run("second", func(t *testing.T) {
		second = New(t).GetCollection("probe").Database().Name()
	})
	if first == "" {
		t.Skip("no test Mongo; the subtests skipped")
	}

	if !strings.HasPrefix(first, prefix) || !strings.HasPrefix(second, prefix) {
		t.Fatalf("database names %q, %q; want both prefixed %q", first, second, prefix)
	}
	if first == second {
		t.Fatalf("two tests shared database %q", first)
	}

	client, err := sharedClient()
	if err != nil {
		t.Fatalf("shared client: %v", err)
	}
	names, err := client.ListDatabaseNames(context.Background(), bson.M{"name": first})
	if err != nil {
		t.Fatalf("list databases: %v", err)
	}
	if len(names) != 0 {
		t.Fatalf("database %q still exists after its test finished", first)
	}
}
