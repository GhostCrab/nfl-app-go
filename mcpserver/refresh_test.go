package mcpserver_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"nfl-app-go/agentauth"

	"golang.org/x/oauth2"
)

// Seam 2 for refresh tokens: an agent connected months ago keeps working by
// swapping its refresh token for a new pair, and a refresh token works once.

func TestAnAgentSwapsItsRefreshTokenForANewPairWhenItsAccessTokenExpires(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	g := site.approvedCode(t, avery)
	_, first := site.exchange(t, g, nil)
	if first.RefreshToken == "" {
		t.Fatalf("the code exchange issued no refresh token: %+v", first)
	}

	site.clock.advance(61 * time.Minute)
	if callsMCP(t, site, first.AccessToken) {
		t.Fatal("the access token should have expired")
	}
	status, second := site.refresh(t, g.clientID, first.RefreshToken, nil)

	if status != http.StatusOK || second.AccessToken == "" || second.RefreshToken == "" || second.TokenType != "Bearer" {
		t.Fatalf("refresh: %d %+v; want a new access token and refresh token", status, second)
	}
	if second.AccessToken == first.AccessToken || second.RefreshToken == first.RefreshToken {
		t.Errorf("refresh returned the old tokens: %+v", second)
	}
	if !callsMCP(t, site, second.AccessToken) {
		t.Error("the refreshed access token should work on /mcp")
	}
}

func TestARefreshTokenWorksOnce(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	g := site.approvedCode(t, avery)
	_, first := site.exchange(t, g, nil)
	_, second := site.refresh(t, g.clientID, first.RefreshToken, nil)

	status, reused := site.refresh(t, g.clientID, first.RefreshToken, nil)

	if status != http.StatusBadRequest || reused.Error != "invalid_grant" || reused.AccessToken != "" {
		t.Errorf("reusing a rotated refresh token: %d %+v; want 400 invalid_grant", status, reused)
	}
	if callsMCP(t, site, first.AccessToken) {
		t.Error("the access token from before the refresh should stop working once it is replaced")
	}
	if status, third := site.refresh(t, g.clientID, second.RefreshToken, nil); status != http.StatusOK || third.AccessToken == "" {
		t.Errorf("the current refresh token should still work after a rejected reuse: %d %+v", status, third)
	}
}

func TestOfTwoRefreshesRacingWithOneTokenOnlyOneWins(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	g := site.approvedCode(t, avery)
	_, body := site.exchange(t, g, nil)
	var winner tokenBody
	site.connections.betweenRefreshLookupAndRotation = func() {
		_, winner = site.refresh(t, g.clientID, body.RefreshToken, nil)
	}

	status, loser := site.refresh(t, g.clientID, body.RefreshToken, nil)

	if winner.AccessToken == "" {
		t.Fatalf("the refresh that got in first: %+v; want new tokens", winner)
	}
	if status != http.StatusBadRequest || loser.Error != "invalid_grant" {
		t.Errorf("the refresh that lost the race: %d %+v; want 400 invalid_grant", status, loser)
	}
	if !callsMCP(t, site, winner.AccessToken) {
		t.Error("the winning refresh's access token should keep working")
	}
}

func TestRefreshIsRefused(t *testing.T) {
	tests := []struct {
		name      string
		spoil     func(*oauthSite)
		overrides url.Values
		wantError string
	}{
		{"once the refresh token expires", func(s *oauthSite) { s.clock.advance(91 * 24 * time.Hour) }, nil, "invalid_grant"},
		{"for a revoked connection", func(s *oauthSite) {
			s.connections.update(func(c *agentauth.Connection) { c.Revoked = true })
		}, nil, "invalid_grant"},
		{"for another agent host", nil, url.Values{"client_id": {"another-client"}}, "invalid_grant"},
		{"for another resource", nil, url.Values{"resource": {"https://elsewhere.example/mcp"}}, "invalid_target"},
		{"for an unknown refresh token", nil, url.Values{"refresh_token": {"no-such-token"}}, "invalid_grant"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			site := newOAuthSite(t, clubWithPicks())
			g := site.approvedCode(t, avery)
			_, body := site.exchange(t, g, nil)
			if tt.spoil != nil {
				tt.spoil(site)
			}

			status, out := site.refresh(t, g.clientID, body.RefreshToken, tt.overrides)

			if status != http.StatusBadRequest || out.Error != tt.wantError || out.AccessToken != "" {
				t.Errorf("%d %+v; want 400 %s", status, out, tt.wantError)
			}
		})
	}
}

func TestARefreshTokenWorksForItsWholeLifetimeAndEachRefreshStartsANewOne(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	g := site.approvedCode(t, avery)
	_, body := site.exchange(t, g, nil)

	// A daily agent: each refresh token is used just before its 90 days end.
	for i := 0; i < 3; i++ {
		site.clock.advance(89 * 24 * time.Hour)
		status, next := site.refresh(t, g.clientID, body.RefreshToken, nil)
		if status != http.StatusOK {
			t.Fatalf("refresh %d, 89 days after the last: %d %+v", i+1, status, next)
		}
		body = next
	}
}

func TestARefreshTokenLivesAsLongAsConfigured(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks(), siteOptions{refreshTokenTTL: 7 * 24 * time.Hour})
	g := site.approvedCode(t, avery)
	_, body := site.exchange(t, g, nil)

	site.clock.advance(7*24*time.Hour + time.Minute)
	if status, out := site.refresh(t, g.clientID, body.RefreshToken, nil); status != http.StatusBadRequest || out.Error != "invalid_grant" {
		t.Errorf("a refresh token past its configured 7 days: %d %+v; want 400 invalid_grant", status, out)
	}
}

func TestAnExpiredAccessTokenGetsAChallengeTheHostRecoversFrom(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	_, body := site.exchange(t, site.approvedCode(t, avery), nil)

	site.clock.advance(61 * time.Minute)
	resp := postInitialize(t, site.srv.URL+"/mcp", body.AccessToken)

	challenge := resp.Header.Get("WWW-Authenticate")
	if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(challenge, `error="invalid_token"`) || !strings.Contains(challenge, "resource_metadata=") {
		t.Errorf("status %d, WWW-Authenticate %q; want 401 with an invalid_token Bearer challenge naming the metadata", resp.StatusCode, challenge)
	}
}

func TestReplayingAnAuthorizationCodeRevokesTheTokensIssuedFromIt(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	g := site.approvedCode(t, avery)
	_, body := site.exchange(t, g, nil)
	if !callsMCP(t, site, body.AccessToken) {
		t.Fatal("the fresh token should work")
	}

	if status, replay := site.exchange(t, g, nil); status != http.StatusBadRequest || replay.Error != "invalid_grant" {
		t.Fatalf("replayed code: %d %+v; want 400 invalid_grant", status, replay)
	}

	if callsMCP(t, site, body.AccessToken) {
		t.Error("the access token issued from a replayed code should stop working")
	}
	if status, out := site.refresh(t, g.clientID, body.RefreshToken, nil); status != http.StatusBadRequest || out.Error != "invalid_grant" {
		t.Errorf("the refresh token issued from a replayed code: %d %+v; want 400 invalid_grant", status, out)
	}
}

func TestACodeReplayedWhileItsFirstExchangeIsStillStoringRevokesThatConnection(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	g := site.approvedCode(t, avery)
	var replayStatus int
	site.connections.beforeCreate = func() { replayStatus, _ = site.exchange(t, g, nil) }

	status, first := site.exchange(t, g, nil)

	if replayStatus != http.StatusBadRequest {
		t.Errorf("the replay: status %d; want 400", replayStatus)
	}
	if status == http.StatusOK && callsMCP(t, site, first.AccessToken) {
		t.Error("the first exchange's access token works although its code was replayed")
	}
	if first.RefreshToken != "" {
		if status, out := site.refresh(t, g.clientID, first.RefreshToken, nil); status == http.StatusOK {
			t.Errorf("the first exchange's refresh token works although its code was replayed: %+v", out)
		}
	}
}

func TestReplayingACodeLeavesTheMembersOtherAgentsConnected(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	replayed := site.approvedCode(t, avery)
	site.exchange(t, replayed, nil)
	_, other := site.exchange(t, site.approvedCode(t, avery), nil)

	site.exchange(t, replayed, nil)

	if !callsMCP(t, site, other.AccessToken) {
		t.Error("a replayed code should revoke only the connection it produced")
	}
}

func TestEachAcceptedMCPCallRecordsWhenTheConnectionWasLastUsed(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	g := site.approvedCode(t, avery)
	_, body := site.exchange(t, g, nil)
	if got := site.connections.all()[0].LastUsedAt; got != nil {
		t.Fatalf("a connection no agent has used yet has last used %v; want never", got)
	}

	site.clock.advance(10 * time.Minute)
	callsMCP(t, site, body.AccessToken)
	if got, want := site.connections.all()[0].LastUsedAt, site.clock.Now(); got == nil || !got.Equal(want) {
		t.Errorf("after a call, last used = %v; want %v", got, want)
	}

	// After a refresh, the new access token's calls count too.
	site.clock.advance(2 * time.Hour)
	_, next := site.refresh(t, g.clientID, body.RefreshToken, nil)
	callsMCP(t, site, next.AccessToken)
	if got, want := site.connections.all()[0].LastUsedAt, site.clock.Now(); got == nil || !got.Equal(want) {
		t.Fatalf("after a refreshed call, last used = %v; want %v", got, want)
	}

	// A refused call is not a use.
	used := *site.connections.all()[0].LastUsedAt
	site.clock.advance(2 * time.Hour)
	callsMCP(t, site, next.AccessToken)
	if got := site.connections.all()[0].LastUsedAt; got == nil || !got.Equal(used) {
		t.Errorf("an expired token's refused call moved last used to %v; want it left at %v", got, used)
	}
}

func TestAnAgentHostsOAuthLibraryRefreshesSilently(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	var asm struct {
		GrantTypes []string `json:"grant_types_supported"`
	}
	getJSON(t, site.srv.URL+"/.well-known/oauth-authorization-server", &asm)
	if !slices.Contains(asm.GrantTypes, "refresh_token") {
		t.Errorf("authorization server metadata grant_types_supported = %v; want refresh_token advertised", asm.GrantTypes)
	}
	_, reg := site.registerRaw(t, `{"client_name":"Test Agent","redirect_uris":["`+agentCallback+`"],"grant_types":["authorization_code","refresh_token"]}`)
	if !strings.Contains(reg, `"refresh_token"`) {
		t.Errorf("registration %s; want the refresh_token grant granted", reg)
	}

	g := site.approvedCode(t, avery)
	_, body := site.exchange(t, g, nil)
	// The MCP SDK's agent host keeps its tokens in an oauth2 token source,
	// which refreshes on its own once the access token runs out. A token with
	// only its refresh token makes it refresh now.
	host := &oauth2.Config{
		ClientID: g.clientID,
		Endpoint: oauth2.Endpoint{TokenURL: site.srv.URL + "/token", AuthStyle: oauth2.AuthStyleInParams},
	}
	site.clock.advance(61 * time.Minute)
	refreshed, err := host.TokenSource(context.Background(), &oauth2.Token{RefreshToken: body.RefreshToken}).Token()
	if err != nil {
		t.Fatalf("the agent host's refresh: %v", err)
	}

	if !callsMCP(t, site, refreshed.AccessToken) {
		t.Error("the access token the host refreshed should work on /mcp")
	}
	if refreshed.RefreshToken == body.RefreshToken || refreshed.RefreshToken == "" {
		t.Errorf("the host kept refresh token %q; want the rotated one", refreshed.RefreshToken)
	}
}

// refresh posts a refresh grant to the token endpoint, as an agent host does;
// overrides replace parameters.
func (s *oauthSite) refresh(t *testing.T, clientID, refreshToken string, overrides url.Values) (int, tokenBody) {
	t.Helper()
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
		"client_id":     {clientID},
	}
	for k, v := range overrides {
		form[k] = v
	}
	resp, err := http.PostForm(s.srv.URL+"/token", form)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out tokenBody
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("token response: %v", err)
	}
	return resp.StatusCode, out
}
