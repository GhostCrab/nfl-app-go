package mcpserver_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"nfl-app-go/agentauth"
	"nfl-app-go/database/mongotest"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Seam 3 for agent sign-in: the real Mongo store on a throwaway database.

func TestAgentSignInOverMongoStoresNoRawToken(t *testing.T) {
	db := mongotest.New(t)
	store, err := agentauth.NewMongoStore(context.Background(), db)
	if err != nil {
		t.Fatalf("NewMongoStore: %v", err)
	}
	site := newOAuthSite(t, clubWithPicks(), siteOptions{store: store})

	session, err := site.connectAgent(t, newBrowser(t, site), avery, "approve")
	if err != nil {
		t.Fatalf("connect over the Mongo store: %v", err)
	}
	if picks := todaysPicks(t, session); len(picks) != 1 || picks[0].Side != "SEA" {
		t.Errorf("want Avery's SEA pick, got %+v", picks)
	}
	_, body := site.exchange(t, site.approvedCode(t, avery), nil)
	if !callsMCP(t, site, body.AccessToken) {
		t.Fatal("a token issued over the Mongo store should work on /mcp")
	}

	cur, err := db.GetCollection("agent_connections").Find(context.Background(), bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	var docs []bson.M
	if err := cur.All(context.Background(), &docs); err != nil {
		t.Fatal(err)
	}
	if len(docs) != 2 {
		t.Fatalf("want two connections stored, got %d", len(docs))
	}
	for _, d := range docs {
		raw, _ := bson.MarshalExtJSON(d, false, false)
		if strings.Contains(string(raw), body.AccessToken) {
			t.Errorf("the raw access token is stored: %s", raw)
		}
		if d["member_id"] != int32(avery.id) {
			t.Errorf("stored connection %s; want Avery's member ID", raw)
		}
	}

	var client bson.M
	if err := db.GetCollection("oauth_clients").FindOne(context.Background(), bson.M{"name": "Test Agent"}).Decode(&client); err != nil {
		t.Fatalf("registered client not stored by name: %v", err)
	}
	if uris, _ := client["redirect_uris"].(bson.A); len(uris) != 1 || uris[0] != agentCallback {
		t.Errorf("stored redirect URIs %v; want [%s]", client["redirect_uris"], agentCallback)
	}
}

func TestRefreshRotationOverMongo(t *testing.T) {
	db := mongotest.New(t)
	store, err := agentauth.NewMongoStore(context.Background(), db)
	if err != nil {
		t.Fatalf("NewMongoStore: %v", err)
	}
	site := newOAuthSite(t, clubWithPicks(), siteOptions{store: store})
	g := site.approvedCode(t, avery)
	_, first := site.exchange(t, g, nil)

	site.clock.advance(61 * time.Minute)
	status, second := site.refresh(t, g.clientID, first.RefreshToken, nil)
	if status != http.StatusOK || !callsMCP(t, site, second.AccessToken) {
		t.Fatalf("refresh over the Mongo store: %d %+v; want a working new access token", status, second)
	}
	if status, reused := site.refresh(t, g.clientID, first.RefreshToken, nil); status != http.StatusBadRequest || reused.Error != "invalid_grant" {
		t.Errorf("reusing a rotated refresh token: %d %+v; want 400 invalid_grant", status, reused)
	}

	var doc bson.M
	if err := db.GetCollection("agent_connections").FindOne(context.Background(), bson.M{}).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	raw, _ := bson.MarshalExtJSON(doc, false, false)
	for _, token := range []string{first.RefreshToken, second.RefreshToken, second.AccessToken} {
		if strings.Contains(string(raw), token) {
			t.Errorf("a raw token is stored: %s", raw)
		}
	}
	if used, ok := doc["last_used_at"].(primitive.DateTime); !ok || !used.Time().Equal(site.clock.Now().Truncate(time.Millisecond)) {
		t.Errorf("last_used_at = %v; want the time of the last /mcp call, %v", doc["last_used_at"], site.clock.Now())
	}

	replayed := site.approvedCode(t, avery)
	_, issued := site.exchange(t, replayed, nil)
	site.exchange(t, replayed, nil) // within the code's five minutes
	if callsMCP(t, site, issued.AccessToken) {
		t.Error("after the code was replayed, its connection's access token should stop working")
	}
	if status, out := site.refresh(t, replayed.clientID, issued.RefreshToken, nil); status != http.StatusBadRequest {
		t.Errorf("after the code was replayed, refresh: %d %+v; want 400", status, out)
	}
}

func TestTheStoreOpensOverConnectionsMadeBeforeRefreshTokens(t *testing.T) {
	db := mongotest.New(t)
	// Two connections from before refresh tokens: an access token hash each, no refresh token.
	for _, id := range []string{"old-1", "old-2"} {
		if _, err := db.GetCollection("agent_connections").InsertOne(context.Background(), bson.M{"_id": id, "access_token_hash": "hash-" + id}); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := agentauth.NewMongoStore(context.Background(), db); err != nil {
		t.Errorf("NewMongoStore over connections with no refresh token: %v; the app would not start", err)
	}
}

func TestTheMongoStoreRotatesARefreshTokenOnce(t *testing.T) {
	ctx := context.Background()
	store, err := agentauth.NewMongoStore(ctx, mongotest.New(t))
	if err != nil {
		t.Fatalf("NewMongoStore: %v", err)
	}
	pair := func(n string) agentauth.Tokens {
		return agentauth.Tokens{AccessTokenHash: "access-" + n, RefreshTokenHash: "refresh-" + n}
	}
	if err := store.CreateConnection(ctx, agentauth.Connection{ID: "c1", Tokens: pair("1")}); err != nil {
		t.Fatal(err)
	}

	if ok, err := store.RotateTokens(ctx, "c1", "refresh-1", pair("2")); err != nil || !ok {
		t.Fatalf("rotating the current refresh token: %v %v; want it rotated", ok, err)
	}
	if ok, err := store.RotateTokens(ctx, "c1", "refresh-1", pair("3")); err != nil || ok {
		t.Errorf("rotating a spent refresh token: %v %v; want it refused", ok, err)
	}
	if err := store.RevokeConnection(ctx, "c1"); err != nil {
		t.Fatal(err)
	}
	if ok, err := store.RotateTokens(ctx, "c1", "refresh-2", pair("4")); err != nil || ok {
		t.Errorf("rotating a revoked connection's refresh token: %v %v; want it refused", ok, err)
	}
	if c, err := store.FindConnectionByRefreshToken(ctx, "refresh-2"); err != nil || c == nil || !c.Revoked {
		t.Errorf("the connection after the refused rotations: %+v %v; want it revoked, holding refresh-2", c, err)
	}
}
