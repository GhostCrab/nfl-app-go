package mcpserver_test

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"nfl-app-go/agentauth"
	"nfl-app-go/database/mongotest"

	"go.mongodb.org/mongo-driver/bson"
)

// Seam 3 for "Connected agents": the real Mongo store on a throwaway database.

func TestRevokingAnAgentOverMongo(t *testing.T) {
	store, err := agentauth.NewMongoStore(context.Background(), mongotest.New(t))
	if err != nil {
		t.Fatalf("NewMongoStore: %v", err)
	}
	site := newOAuthSite(t, clubWithPicks(), siteOptions{store: store})
	phone, phoneTokens := site.connectNamed(t, avery, "Claude on my phone")
	site.clock.advance(time.Minute)
	_, cursorTokens := site.connectNamed(t, avery, "Cursor")
	_, blairTokens := site.connectNamed(t, blair, "Blair's Agent")
	averyBrowser, blairBrowser := newBrowser(t, site), newBrowser(t, site)
	averyBrowser.signIn(avery)
	blairBrowser.signIn(blair)
	rows := averyBrowser.accountPage().connectedAgents()
	if len(rows) != 2 || rows[0].name != "Cursor" || rows[1].name != "Claude on my phone" {
		t.Fatalf("Avery's connected agents over Mongo = %+v; want Cursor, then the phone", rows)
	}

	if resp := blairBrowser.revoke(rows[1].id, "same-origin"); resp.StatusCode != http.StatusNotFound {
		t.Errorf("Blair revoking Avery's agent: %d; want 404", resp.StatusCode)
	}
	if !callsMCP(t, site, phoneTokens.AccessToken) {
		t.Fatal("another member's revoke should leave Avery's agent connected")
	}
	if resp := averyBrowser.revoke(rows[1].id, "same-origin"); resp.StatusCode != http.StatusOK {
		t.Fatalf("Avery revoking her agent: %d; want 200", resp.StatusCode)
	}

	if callsMCP(t, site, phoneTokens.AccessToken) {
		t.Error("the revoked agent's access token should stop working")
	}
	if status, _ := site.refresh(t, phone, phoneTokens.RefreshToken, nil); status != http.StatusBadRequest {
		t.Errorf("the revoked agent's refresh: %d; want 400", status)
	}
	if !callsMCP(t, site, cursorTokens.AccessToken) || !callsMCP(t, site, blairTokens.AccessToken) {
		t.Error("every other agent should stay connected")
	}
	if got := averyBrowser.accountPage().connectedAgents(); len(got) != 1 || got[0].name != "Cursor" {
		t.Errorf("after the revoke, Avery's connected agents = %+v; want only Cursor", got)
	}
	if resp := averyBrowser.revoke(rows[1].id, "same-origin"); resp.StatusCode != http.StatusOK {
		t.Errorf("revoking the same agent again, from a page loaded before the first revoke: %d; want 200, so its row goes too", resp.StatusCode)
	}
	if resp := blairBrowser.revoke(rows[1].id, "same-origin"); resp.StatusCode != http.StatusNotFound {
		t.Errorf("Blair revoking Avery's revoked agent: %d; want 404", resp.StatusCode)
	}
}

func TestAgentHostsThatNeverConnectedAreDeletedAfterADay(t *testing.T) {
	ctx := context.Background()
	db := mongotest.New(t)
	store, err := agentauth.NewMongoStore(ctx, db)
	if err != nil {
		t.Fatalf("NewMongoStore: %v", err)
	}
	now := pt(17, 9, 0)
	clients := []struct {
		id            string
		registered    time.Time
		hasConnection bool
	}{
		{"unused-25h", now.Add(-25 * time.Hour), false},
		{"unused-23h", now.Add(-23 * time.Hour), false},
		{"connected-25h", now.Add(-25 * time.Hour), true},
		{"revoked-25h", now.Add(-25 * time.Hour), true},
	}
	for _, c := range clients {
		if err := store.CreateClient(ctx, agentauth.Client{ID: c.id, Name: c.id, CreatedAt: c.registered}); err != nil {
			t.Fatal(err)
		}
		if c.hasConnection {
			conn := agentauth.Connection{ID: "conn-" + c.id, ClientID: c.id, Tokens: agentauth.Tokens{AccessTokenHash: "a-" + c.id, RefreshTokenHash: "r-" + c.id}}
			if err := store.CreateConnection(ctx, conn); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := store.RevokeConnection(ctx, "conn-revoked-25h"); err != nil {
		t.Fatal(err)
	}

	deleted, err := store.PruneUnusedClients(ctx, now)

	if err != nil {
		t.Fatalf("PruneUnusedClients: %v", err)
	}
	ids, err := db.GetCollection("oauth_clients").Distinct(ctx, "_id", bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, id := range ids {
		left = append(left, id.(string))
	}
	slices.Sort(left)
	if want := []string{"connected-25h", "revoked-25h", "unused-23h"}; deleted != 1 || !slices.Equal(left, want) {
		t.Errorf("deleted %d, left %v; want 1 deleted and %v left", deleted, left, want)
	}
}
