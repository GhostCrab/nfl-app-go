package services_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"nfl-app-go/database"
	"nfl-app-go/database/mongotest"
	"nfl-app-go/logging"
	"nfl-app-go/services"
)

// captureLog collects what the app logs until the test ends.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logged bytes.Buffer
	logging.Configure(logging.Config{Level: "debug", Output: &logged})
	t.Cleanup(func() { logging.Configure(logging.DefaultConfig()) })
	return &logged
}

// The seeder runs at every start, so what it logs reaches the live site's log.
func TestSeededMembersAreListedUntilTheyChangeTheDefaultPassword(t *testing.T) {
	members := database.NewMongoUserRepository(mongotest.New(t))
	logged := captureLog(t)

	if err := services.NewUserSeeder(members, services.UserSeederOptions{SeedDefaultPassword: true}).SeedUsers(); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(logged.String(), "Created user") {
		t.Fatalf("the seeder's log wasn't captured: %q", logged.String())
	}
	if strings.Contains(logged.String(), services.DefaultPassword) {
		t.Errorf("seeding logged the default password:\n%s", logged.String())
	}
	listed := func() []string {
		t.Helper()
		all, err := members.GetAllUsers()
		if err != nil {
			t.Fatal(err)
		}
		names := services.MembersWithDefaultPassword(all)
		slices.Sort(names)
		return names
	}
	if got, want := listed(), []string{"ANDREW", "BARDIA", "BRAD", "COOPER", "MICAH", "RYAN", "TJ"}; !slices.Equal(got, want) {
		t.Errorf("after seeding, listed %q; want %q", got, want)
	}

	// Member 0 is a real member, so change theirs and another's.
	for _, id := range []int{0, 5} {
		member, err := members.GetUserByID(id)
		if err != nil {
			t.Fatal(err)
		}
		if err := member.HashPassword("their own"); err != nil {
			t.Fatal(err)
		}
		if err := members.UpdateUser(member); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := listed(), []string{"BARDIA", "BRAD", "COOPER", "MICAH", "RYAN"}; !slices.Equal(got, want) {
		t.Errorf("after two members changed theirs, listed %q; want %q", got, want)
	}
}
