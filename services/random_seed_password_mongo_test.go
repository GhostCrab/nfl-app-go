package services_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"nfl-app-go/database"
	"nfl-app-go/database/mongotest"
	"nfl-app-go/models"
	"nfl-app-go/services"

	"go.mongodb.org/mongo-driver/bson"
)

// The live site seeds with no options set: each new member gets a password of
// their own that nobody is told.
func TestOutsideDevelopmentSeededMembersGetTheirOwnUnknownPassword(t *testing.T) {
	db := mongotest.New(t)
	members := database.NewMongoUserRepository(db)
	logged := captureLog(t)

	seeder := services.NewUserSeeder(members, services.UserSeederOptions{})
	recorded := services.RecordSeedPasswords(seeder)
	if err := seeder.SeedUsers(); err != nil {
		t.Fatal(err)
	}

	all, err := members.GetAllUsers()
	if err != nil {
		t.Fatal(err)
	}
	if names := services.MembersWithDefaultPassword(all); len(all) != 7 || len(names) != 0 {
		t.Fatalf("seeded %d members, of whom %q have the default password; want 7 and none", len(all), names)
	}
	passwords := slices.Clone(*recorded)
	slices.Sort(passwords)
	if distinct := slices.Compact(passwords); len(distinct) != 7 {
		t.Fatalf("7 members were given %d different passwords; want one each", len(distinct))
	}

	var stored []bson.M
	cursor, err := db.GetCollection("users").Find(context.Background(), bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	if err := cursor.All(context.Background(), &stored); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logged.String(), "Created user") {
		t.Fatalf("the seeder's log wasn't captured: %q", logged.String())
	}
	for _, password := range passwords {
		if len(password) < 20 {
			t.Errorf("a password of %d characters could be guessed", len(password))
		}
		if strings.Contains(logged.String(), password) {
			t.Error("seeding logged a member's password")
		}
		if strings.Contains(fmt.Sprint(stored), password) {
			t.Error("a member's password is stored in the clear")
		}
	}
}

func TestAMemberSeededWithAnUnknownPasswordGetsInThroughForgotPassword(t *testing.T) {
	members := database.NewMongoUserRepository(mongotest.New(t))
	if err := services.NewUserSeeder(members, services.UserSeederOptions{}).SeedUsers(); err != nil {
		t.Fatal(err)
	}
	auth := services.NewAuthService(members, "test-jwt-secret")
	andrew, err := members.GetUserByID(0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.Login(andrew.Email, services.DefaultPassword); err == nil {
		t.Error("the default password signs in a member seeded outside development")
	}

	asked, err := auth.RequestPasswordReset(andrew.Email)
	if err != nil {
		t.Fatalf("ask for a reset link: %v", err)
	}
	if err := auth.ResetPassword(asked.ResetToken, "their own"); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if _, err := auth.Login(andrew.Email, "their own"); err != nil {
		t.Errorf("sign in with the new password: %v", err)
	}
}

// Every start runs the seeder, so a restart must leave members as they are,
// however the site is run.
func TestSeedingLeavesExistingMembersAlone(t *testing.T) {
	for _, opts := range []services.UserSeederOptions{{}, {SeedDefaultPassword: true}} {
		t.Run(fmt.Sprintf("%+v", opts), func(t *testing.T) {
			members := database.NewMongoUserRepository(mongotest.New(t))
			seed := func() []models.User {
				t.Helper()
				if err := services.NewUserSeeder(members, opts).SeedUsers(); err != nil {
					t.Fatal(err)
				}
				all, err := members.GetAllUsers()
				if err != nil {
					t.Fatal(err)
				}
				return all
			}

			before := seed()
			after := seed()

			if len(before) != 7 || !slices.Equal(before, after) {
				t.Errorf("a second start changed the members:\nbefore %+v\nafter  %+v", before, after)
			}
		})
	}
}
