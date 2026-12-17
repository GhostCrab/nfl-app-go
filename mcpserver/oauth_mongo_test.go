package mcpserver_test

import (
	"context"
	"strings"
	"testing"

	"nfl-app-go/agentauth"
	"nfl-app-go/database/mongotest"

	"go.mongodb.org/mongo-driver/bson"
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
