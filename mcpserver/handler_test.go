package mcpserver_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nfl-app-go/mcpserver"
	"nfl-app-go/models"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// These tests sit at Seam 2, the HTTP boundary: a real Streamable HTTP client
// against the /mcp handler.

// serveMCP serves /mcp; a nil devMember leaves dev access off.
func serveMCP(t *testing.T, club mcpserver.ClubData, devMember *int) *httptest.Server {
	t.Helper()
	opts := mcpserver.HandlerOptions{
		Club:   club,
		Season: season,
		Now:    func() time.Time { return pt(17, 9, 0) },
	}
	if devMember != nil {
		opts.DevAccess, opts.DevMemberID = true, *devMember
	}
	srv := httptest.NewServer(mcpserver.NewHandler(opts))
	t.Cleanup(srv.Close)
	return srv
}

func TestMCPRejectsRequestsWhenDevAccessIsOff(t *testing.T) {
	srv := serveMCP(t, newFakeClub(week16Games()), nil)

	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"probe","version":"0"}}}`
	req, _ := http.NewRequest(http.MethodPost, srv.URL, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401 Unauthorized", resp.StatusCode)
	}
}

func TestMCPWithDevAccessActsAsTheConfiguredClubMember(t *testing.T) {
	for _, member := range []int{memberID, 0} { // member 0 is a real club member
		club := newFakeClub(week16Games())
		club.addPick(member, 16, thuLARatSEA, team("SEA"), models.PickResultPending)   // SEA, the dev member's pick
		club.addPick(member+1, 16, thuLARatSEA, team("LAR"), models.PickResultPending) // LAR, someone else's
		srv := serveMCP(t, club, &member)

		if picks := todaysPicksOverHTTP(t, srv.URL); len(picks) != 1 || picks[0].Side != "SEA" {
			t.Errorf("member %d: want only their SEA pick, got %+v", member, picks)
		}
	}
}

func todaysPicksOverHTTP(t *testing.T, endpoint string) []pickOut {
	t.Helper()

	client := mcp.NewClient(&mcp.Implementation{Name: "test-agent", Version: "v0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: endpoint}, nil)
	if err != nil {
		t.Fatalf("connect over HTTP: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return todaysPicks(t, session)
}

// todaysPicks calls get_today and returns the acting member's picks today.
func todaysPicks(t *testing.T, session *mcp.ClientSession) []pickOut {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_today"})
	if err != nil || res.IsError {
		t.Fatalf("get_today: err %v, result %v", err, res)
	}
	raw, _ := json.Marshal(res.StructuredContent)
	var out todayOut
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	if out.GameDay == nil {
		t.Fatalf("want today's Game Day, got %s", raw)
	}
	return out.GameDay.MyPicks
}
