package mcpserver_test

import (
	"encoding/json"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"nfl-app-go/agentauth"
)

// Seam 2 for "Connected agents": the account page lists a club member's agent
// connections, and revoking one cuts its agent off at once while the member's
// browser stays signed in.

// connectedAgent is one row of the account page's "Connected agents" list.
type connectedAgent struct {
	id, name, connected, lastUsed string
}

var agentRow = regexp.MustCompile(`(?s)<li class="agent-row" id="agent-([^"]+)">.*?class="agent-name">([^<]*)<.*?>Connected ([^<]*)<.*?>Last used ([^<]*)<`)

// connectedAgents is the list on an account page, top to bottom.
func (p page) connectedAgents() []connectedAgent {
	var rows []connectedAgent
	for _, m := range agentRow.FindAllStringSubmatch(p.body, -1) {
		rows = append(rows, connectedAgent{m[1], html.UnescapeString(m[2]), m[3], m[4]})
	}
	return rows
}

// connectNamed connects an agent host called name for the member, without the
// SDK, and returns its tokens.
func (s *oauthSite) connectNamed(t *testing.T, who clubLogin, name string) (clientID string, tokens tokenBody) {
	t.Helper()
	status, body := s.registerRaw(t, `{"client_name":"`+name+`","redirect_uris":["`+agentCallback+`"]}`)
	var reg struct {
		ClientID string `json:"client_id"`
	}
	if status != http.StatusCreated || json.Unmarshal([]byte(body), &reg) != nil {
		t.Fatalf("register %s: %d %s", name, status, body)
	}
	p := newPKCE()
	back := newBrowser(t, s).authorize(s.authorizeURL(reg.ClientID, p, nil), who, "approve")
	status, tokens = s.exchange(t, codeGrant{clientID: reg.ClientID, code: back.Query().Get("code"), pkce: p}, nil)
	if status != http.StatusOK {
		t.Fatalf("exchange for %s: %d %+v", name, status, tokens)
	}
	return reg.ClientID, tokens
}

// accountPage is the member's account page, as their browser loads it.
func (b *browser) accountPage() page {
	b.t.Helper()
	return b.navigate(http.MethodGet, "/account", nil, false)
}

func TestTheAccountPageListsTheMembersConnectedAgents(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	site.clock.now = pt(16, 8, 30)
	phone, _ := site.connectNamed(t, avery, "Claude on my phone")
	// The phone's agent last called /mcp at 9:15. (The MCP SDK checks token
	// expiry against the real clock, so a fixed past time can't call it.)
	site.connections.update(func(c *agentauth.Connection) {
		if c.ClientID == phone {
			used := pt(16, 9, 15)
			c.LastUsedAt = &used
		}
	})
	site.clock.now = pt(17, 7, 5)
	site.connectNamed(t, avery, "Cursor")
	site.connectNamed(t, blair, "Blair's Agent")
	site.clock.now = pt(17, 9, 45)

	b := newBrowser(t, site)
	b.signIn(avery)
	got := b.accountPage().connectedAgents()

	want := []connectedAgent{
		{name: "Cursor", connected: "Dec 17, 2026, 7:05 AM PT", lastUsed: "never"},
		{name: "Claude on my phone", connected: "Dec 16, 2026, 8:30 AM PT", lastUsed: "Dec 16, 2026, 9:15 AM PT"},
	}
	if len(got) != len(want) {
		t.Fatalf("Avery's connected agents = %+v; want %+v", got, want)
	}
	for i := range want {
		got[i].id = ""
		if got[i] != want[i] {
			t.Errorf("row %d = %+v; want %+v", i, got[i], want[i])
		}
	}
}

// revoke presses a row's Revoke button: HTMX sends a DELETE from the account
// page, with the member's cookies. It returns the response.
func (b *browser) revoke(id string, fetchSite string) *http.Response {
	b.t.Helper()
	req, err := http.NewRequest(http.MethodDelete, b.site.srv.URL+"/account/agents/"+id, nil)
	if err != nil {
		b.t.Fatal(err)
	}
	req.Header.Set("HX-Request", "true")
	req.Header.Set("Sec-Fetch-Site", fetchSite)
	for _, c := range b.cookies {
		req.AddCookie(c)
	}
	resp, err := noRedirects().Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	b.t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func TestRevokingAnAgentCutsItOffAtOnceAndKeepsTheMemberSignedIn(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	phone, phoneTokens := site.connectNamed(t, avery, "Claude on my phone")
	site.clock.advance(time.Minute)
	_, cursorTokens := site.connectNamed(t, avery, "Cursor")
	b := newBrowser(t, site)
	b.signIn(avery)
	rows := b.accountPage().connectedAgents()
	if len(rows) != 2 || rows[1].name != "Claude on my phone" {
		t.Fatalf("Avery's connected agents = %+v; want Cursor and the phone", rows)
	}

	resp := b.revoke(rows[1].id, "same-origin")

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != "" {
		t.Errorf("revoke: %d %q; want 200 with an empty body, which swaps the row out", resp.StatusCode, body)
	}
	if resp := postInitialize(t, site.srv.URL+"/mcp", phoneTokens.AccessToken); resp.StatusCode != http.StatusUnauthorized ||
		!strings.Contains(resp.Header.Get("WWW-Authenticate"), `error="invalid_token"`) {
		t.Errorf("the revoked agent's next /mcp call: %d, WWW-Authenticate %q; want 401 invalid_token, so its host knows to reconnect",
			resp.StatusCode, resp.Header.Get("WWW-Authenticate"))
	}
	if status, out := site.refresh(t, phone, phoneTokens.RefreshToken, nil); status != http.StatusBadRequest || out.Error != "invalid_grant" {
		t.Errorf("the revoked agent's refresh: %d %+v; want 400 invalid_grant", status, out)
	}
	if !callsMCP(t, site, cursorTokens.AccessToken) {
		t.Error("the member's other agent should stay connected")
	}
	if len(resp.Cookies()) != 0 {
		t.Errorf("revoke set cookies %v; it should leave the browser session alone", resp.Cookies())
	}
	after := b.accountPage()
	if strings.Contains(after.body, `action="/login"`) {
		t.Fatal("after revoking an agent, the member should still be signed in to the site")
	}
	if got := after.connectedAgents(); len(got) != 1 || got[0].name != "Cursor" {
		t.Errorf("after the revoke, Avery's connected agents = %+v; want only Cursor", got)
	}
}

func TestAMemberCannotRevokeAnotherMembersAgent(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	_, blairTokens := site.connectNamed(t, blair, "Blair's Agent")
	blairBrowser := newBrowser(t, site)
	blairBrowser.signIn(blair)
	blairsAgent := blairBrowser.accountPage().connectedAgents()[0]
	averyBrowser := newBrowser(t, site)
	averyBrowser.signIn(avery)

	resp := averyBrowser.revoke(blairsAgent.id, "same-origin")

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("Avery revoking Blair's agent: %d; want 404", resp.StatusCode)
	}
	if !callsMCP(t, site, blairTokens.AccessToken) {
		t.Error("Blair's agent should stay connected")
	}
	if got := averyBrowser.accountPage().connectedAgents(); len(got) != 0 {
		t.Errorf("Avery's account page lists %+v; want none of Blair's agents", got)
	}
}

func TestRevokeIsRefused(t *testing.T) {
	tests := []struct {
		name       string
		signedIn   bool
		fetchSite  string
		wantStatus int
	}{
		{"when signed out", false, "same-origin", http.StatusUnauthorized},
		{"from another site", true, "cross-site", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			site := newOAuthSite(t, clubWithPicks())
			_, tokens := site.connectNamed(t, avery, "Cursor")
			owner := newBrowser(t, site)
			owner.signIn(avery)
			id := owner.accountPage().connectedAgents()[0].id
			b := newBrowser(t, site)
			if tt.signedIn {
				b = owner
			}

			resp := b.revoke(id, tt.fetchSite)

			if resp.StatusCode != tt.wantStatus {
				t.Errorf("revoke: %d; want %d", resp.StatusCode, tt.wantStatus)
			}
			if !callsMCP(t, site, tokens.AccessToken) {
				t.Error("a refused revoke should leave the agent connected")
			}
		})
	}
}

func TestASignedOutMemberSignsInAndLandsOnTheAccountPage(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	site.connectNamed(t, avery, "Cursor")
	b := newBrowser(t, site)

	p := b.submitLogin(b.accountPage(), avery)

	if got := p.connectedAgents(); len(got) != 1 || got[0].name != "Cursor" {
		t.Errorf("after signing in from the account page, got %d %+v; want the account page listing Cursor", p.status, got)
	}
}

func TestTheListLeavesOutConnectionsThatCanNoLongerBeUsed(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks(), siteOptions{refreshTokenTTL: 7 * 24 * time.Hour})
	site.clock.now = pt(1, 9, 0)
	site.connectNamed(t, avery, "Idle Agent") // its refresh token ends Dec 8
	site.clock.now = pt(10, 9, 0)
	site.connectNamed(t, avery, "Cursor")
	b := newBrowser(t, site)
	b.signIn(avery)

	if got := b.accountPage().connectedAgents(); len(got) != 1 || got[0].name != "Cursor" {
		t.Errorf("Avery's connected agents = %+v; want only Cursor, since the idle agent's refresh token expired", got)
	}
}
