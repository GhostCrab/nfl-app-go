package services_test

import (
	"context"
	"testing"

	"nfl-app-go/database"
	"nfl-app-go/database/mongotest"
	"nfl-app-go/models"
	"nfl-app-go/services"

	"go.mongodb.org/mongo-driver/bson"
)

// What a password reset stores is checked against the real members collection:
// the write leaves out empty fields it isn't told to keep.
func TestAPasswordResetAsTheDatabaseStoresIt(t *testing.T) {
	db := mongotest.New(t)
	members := database.NewMongoUserRepository(db)
	avery := &models.User{ID: 0, Name: "Avery", Email: "avery@club.test"}
	if err := avery.HashPassword("old-password"); err != nil {
		t.Fatal(err)
	}
	if err := members.CreateUser(avery); err != nil {
		t.Fatal(err)
	}
	// A member stored before the field existed, as on the live site.
	if _, err := db.GetCollection("users").UpdateByID(context.Background(), 0, bson.M{"$unset": bson.M{"sessionVersion": ""}}); err != nil {
		t.Fatal(err)
	}
	auth := services.NewAuthService(members, "test-jwt-secret")
	signIn := func(password string) string {
		t.Helper()
		signedIn, err := auth.Login(avery.Email, password)
		if err != nil {
			t.Fatalf("sign in with %s: %v", password, err)
		}
		return signedIn.Token
	}

	before := signIn("old-password")
	if _, err := auth.GetUserFromToken(before); err != nil {
		t.Fatalf("before any reset the session should work: %v", err)
	}
	asked, err := auth.RequestPasswordReset(avery.Email)
	if err != nil || asked == nil {
		t.Fatalf("ask for a reset link: %v, %v", asked, err)
	}
	if err := auth.ResetPassword(asked.ResetToken, "new-password"); err != nil {
		t.Fatalf("reset: %v", err)
	}

	if _, err := auth.GetUserFromToken(before); err == nil {
		t.Error("the session from before the reset still works")
	}
	if _, err := auth.GetUserFromToken(signIn("new-password")); err != nil {
		t.Errorf("the session from after the reset should work: %v", err)
	}
	if err := auth.ResetPassword(asked.ResetToken, "someone-elses"); err == nil {
		t.Error("the reset link worked a second time")
	}
	if err := auth.ResetPassword("", "someone-elses"); err == nil {
		t.Error("a reset with no token was accepted")
	}
}
