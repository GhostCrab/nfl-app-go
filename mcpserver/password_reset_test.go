package mcpserver_test

import (
	"net/http"
	"net/url"
	"testing"
)

// A password reset ends the member's browser sessions and leaves their agents
// connected (owner's decision, 2026-12-27).
func TestAnAgentStaysConnectedThroughAPasswordReset(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	grant := site.approvedCode(t, avery)
	_, connected := site.exchange(t, grant, nil)
	b := newBrowser(t, site)
	b.signIn(avery)
	if p := b.navigate(http.MethodGet, site.authorizeURL(site.register(t, agentCallback), newPKCE(), nil), nil, false); !p.isConsentPage() {
		t.Fatalf("before the reset the browser should be signed in, got %d", p.status)
	}

	stranger := newBrowser(t, site)
	stranger.navigate(http.MethodPost, "/forgot-password", url.Values{"email": {avery.email}}, false)
	member, err := site.members.GetUserByID(avery.id)
	if err != nil || member.ResetToken == "" {
		t.Fatalf("no reset link was made: %v", err)
	}
	stranger.navigate(http.MethodPost, "/reset-password", url.Values{
		"token": {member.ResetToken}, "newPassword": {"new-password"}, "confirmPassword": {"new-password"},
	}, false)

	if p := b.navigate(http.MethodGet, site.authorizeURL(site.register(t, agentCallback), newPKCE(), nil), nil, false); !p.isLoginPage() {
		t.Fatalf("the reset should have signed the member's browser out, got %d", p.status)
	}
	if !callsMCP(t, site, connected.AccessToken) {
		t.Error("the agent's access token stopped working")
	}
	status, renewed := site.refresh(t, grant.clientID, connected.RefreshToken, nil)
	if status != http.StatusOK || !callsMCP(t, site, renewed.AccessToken) {
		t.Errorf("the agent couldn't renew its access after the reset: status %d", status)
	}
}
