package mcpserver_test

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"nfl-app-go/agentauth"
	"nfl-app-go/handlers"
	"nfl-app-go/mcpserver"
	"nfl-app-go/middleware"
	"nfl-app-go/models"
	"nfl-app-go/services"
	apptemplates "nfl-app-go/templates"

	"github.com/gorilla/mux"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"
)

// These tests sit at Seam 2, the HTTP auth boundary: the real login page, the
// real sign-in routes and the real /mcp handler, over faked client,
// connection and member stores. Agents are the SDK's own OAuth client, and a
// simulated browser carries the club member through sign-in and consent.

// agentCallback is where the test agent asks to be sent back after consent.
const agentCallback = "https://agent.example/callback"

// oauthSite is the website as an agent host and a browser meet it.
type oauthSite struct {
	srv         *httptest.Server
	connections *fakeConnections
	clock       *testClock
	members     *fakeMembers
}

type siteOptions struct {
	behindProxy     bool
	devMember       *int          // turns dev access on, as this member
	refreshTokenTTL time.Duration // zero leaves the default
	store           interface {
		agentauth.ClientStore
		agentauth.ConnectionStore
	} // replaces the faked client and connection stores
}

func newOAuthSite(t *testing.T, club mcpserver.ClubData, opts ...siteOptions) *oauthSite {
	t.Helper()
	var o siteOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	site := &oauthSite{connections: &fakeConnections{}, clock: &testClock{now: time.Now()}, members: newFakeMembers(t)}

	authService := services.NewAuthService(site.members, "test-jwt-secret")
	authHandler := handlers.NewAuthHandler(parseTemplates(t), authService, services.NewEmailService(services.EmailConfig{}), handlers.AuthHandlerOptions{BehindProxy: o.behindProxy})
	var clients agentauth.ClientStore = &fakeClients{}
	var connections agentauth.ConnectionStore = site.connections
	if o.store != nil {
		clients, connections = o.store, o.store
	}
	signIn := agentauth.New(agentauth.Options{
		Clients:         clients,
		Connections:     connections,
		Templates:       parseTemplates(t),
		BehindProxy:     o.behindProxy,
		RefreshTokenTTL: o.refreshTokenTTL,
		Now:             site.clock.Now,
	})

	r := mux.NewRouter()
	r.HandleFunc("/login", authHandler.LoginPage).Methods("GET")
	r.HandleFunc("/login", authHandler.Login).Methods("POST")
	r.HandleFunc("/forgot-password", authHandler.ForgotPassword).Methods("POST")
	r.HandleFunc("/reset-password", authHandler.ResetPassword).Methods("POST")
	signIn.Register(r, middleware.NewAuthMiddleware(authService))
	r.Handle("/mcp", mcpserver.NewHandler(mcpserver.HandlerOptions{
		Club:                club,
		Season:              season,
		Now:                 func() time.Time { return pt(17, 9, 0) },
		Verify:              signIn.VerifyAccessToken,
		ResourceMetadataURL: signIn.ResourceMetadataURL,
		BehindProxy:         o.behindProxy,
		DevAccess:           o.devMember != nil,
		DevMemberID:         devMemberID(o.devMember),
	}))

	site.srv = httptest.NewServer(r)
	t.Cleanup(site.srv.Close)
	return site
}

func devMemberID(m *int) int {
	if m == nil {
		return -1
	}
	return *m
}

func parseTemplates(t *testing.T) *template.Template {
	t.Helper()
	tmpl, err := template.New("").Funcs(apptemplates.GetTemplateFuncs()).ParseGlob("../templates/*.html")
	if err == nil {
		tmpl, err = tmpl.ParseGlob("../templates/partials/*.html")
	}
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}
	return tmpl
}

// Club members who can sign in to the test site.
type clubLogin struct {
	id              int
	name, email, pw string
}

var (
	avery = clubLogin{memberID, "Avery", "avery@club.test", "avery-password"}
	blair = clubLogin{0, "Blair", "blair@club.test", "blair-password"} // member 0 is a real club member
)

// fakeMembers is the members collection behind the real AuthService.
type fakeMembers struct {
	mu   sync.Mutex
	byID map[int]*models.User
}

func newFakeMembers(t *testing.T) *fakeMembers {
	t.Helper()
	m := &fakeMembers{byID: map[int]*models.User{}}
	for _, l := range []clubLogin{avery, blair} {
		u := &models.User{ID: l.id, Name: l.name, Email: l.email}
		if err := u.HashPassword(l.pw); err != nil {
			t.Fatal(err)
		}
		m.byID[l.id] = u
	}
	return m
}

// find returns a copy, as a database does, so a change that was never saved is
// never seen.
func (m *fakeMembers) find(match func(*models.User) bool) (*models.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range m.byID {
		if match(u) {
			found := *u
			return &found, nil
		}
	}
	return nil, errors.New("user not found")
}

func (m *fakeMembers) GetUserByEmail(email string) (*models.User, error) {
	return m.find(func(u *models.User) bool { return strings.EqualFold(u.Email, email) })
}

func (m *fakeMembers) GetUserByID(id int) (*models.User, error) {
	return m.find(func(u *models.User) bool { return u.ID == id })
}

func (m *fakeMembers) GetUserByResetToken(token string) (*models.User, error) {
	return m.find(func(u *models.User) bool { return u.ResetToken == token })
}

func (m *fakeMembers) CreateUser(*models.User) error { return errors.New("not supported") }

func (m *fakeMembers) UpdateUser(u *models.User) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	stored := *u
	m.byID[u.ID] = &stored
	return nil
}

// fakeClients is the OAuth clients collection.
type fakeClients struct {
	mu      sync.Mutex
	clients []agentauth.Client
}

func (f *fakeClients) CreateClient(_ context.Context, c agentauth.Client) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clients = append(f.clients, c)
	return nil
}

func (f *fakeClients) FindClient(_ context.Context, id string) (*agentauth.Client, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.clients {
		if c.ID == id {
			return &c, nil
		}
	}
	return nil, nil
}

// fakeConnections is the agent connections collection.
type fakeConnections struct {
	mu          sync.Mutex
	connections []agentauth.Connection
	// betweenRefreshLookupAndRotation, when set, runs once after a refresh
	// has looked its connection up, so a test can race another request in.
	betweenRefreshLookupAndRotation func()
	// beforeCreate, when set, runs once before a connection is stored, so a
	// test can race another request in.
	beforeCreate func()
}

func (f *fakeConnections) CreateConnection(_ context.Context, c agentauth.Connection) error {
	f.mu.Lock()
	race := f.beforeCreate
	f.beforeCreate = nil
	f.mu.Unlock()
	if race != nil {
		race()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.connections = append(f.connections, c)
	return nil
}

func (f *fakeConnections) FindConnectionByAccessToken(_ context.Context, hash string) (*agentauth.Connection, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.connections {
		if c.AccessTokenHash == hash {
			return &c, nil
		}
	}
	return nil, nil
}

func (f *fakeConnections) FindConnectionByRefreshToken(_ context.Context, hash string) (*agentauth.Connection, error) {
	f.mu.Lock()
	var found *agentauth.Connection
	for _, c := range f.connections {
		if c.RefreshTokenHash == hash {
			found = &c
			break
		}
	}
	race := f.betweenRefreshLookupAndRotation
	f.betweenRefreshLookupAndRotation = nil
	f.mu.Unlock()
	if race != nil {
		race()
	}
	return found, nil
}

func (f *fakeConnections) RotateTokens(_ context.Context, id, oldRefreshHash string, t agentauth.Tokens) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, c := range f.connections {
		if c.ID == id && c.RefreshTokenHash == oldRefreshHash && !c.Revoked {
			f.connections[i].Tokens = t
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeConnections) RevokeConnection(_ context.Context, id string) error {
	f.update(func(c *agentauth.Connection) {
		if c.ID == id {
			c.Revoked = true
		}
	})
	return nil
}

func (f *fakeConnections) ListMemberConnections(_ context.Context, memberID int) ([]agentauth.Connection, error) {
	var out []agentauth.Connection
	for _, c := range f.all() {
		if c.MemberID == memberID && !c.Revoked {
			out = append(out, c)
		}
	}
	return out, nil
}

func (f *fakeConnections) RevokeMemberConnection(_ context.Context, memberID int, id string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, c := range f.connections {
		if c.ID == id && c.MemberID == memberID {
			f.connections[i].Revoked = true
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeConnections) MarkConnectionUsed(_ context.Context, id string, at time.Time) error {
	f.update(func(c *agentauth.Connection) {
		if c.ID == id {
			c.LastUsedAt = &at
		}
	})
	return nil
}

// all returns a copy of every stored connection.
func (f *fakeConnections) all() []agentauth.Connection {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]agentauth.Connection(nil), f.connections...)
}

// update changes every stored connection, as another process writing to the
// collection would.
func (f *fakeConnections) update(change func(*agentauth.Connection)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.connections {
		change(&f.connections[i])
	}
}

// testClock is the sign-in server's clock. It starts at the real time, since
// the SDK checks token expiry against the real clock too, and moves forward on
// demand.
//
// A fixed past time (pt(...)) still works for /register, /authorize, /token
// and the account page, but /mcp then refuses the token: the SDK compares its
// expiry with time.Now. To show a past "last used", set LastUsedAt through
// connections.update instead of calling /mcp.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// page is where one browser navigation ended: a page on the site, or a
// redirect that leaves it (the agent's callback).
type page struct {
	status  int
	body    string
	leftTo  *url.URL // set when the navigation left the site
	visited []string // every URL the navigation passed through, in order
}

func (p page) isLoginPage() bool   { return strings.Contains(p.body, `action="/login"`) }
func (p page) isConsentPage() bool { return strings.Contains(p.body, `name="decision"`) }

var hiddenInput = regexp.MustCompile(`<input type="hidden" name="([^"]+)" value="([^"]*)">`)

// hiddenFields reads a page's hidden form fields, as a browser submits them.
func (p page) hiddenFields() url.Values {
	v := url.Values{}
	for _, m := range hiddenInput.FindAllStringSubmatch(p.body, -1) {
		v.Add(m[1], html.UnescapeString(m[2]))
	}
	return v
}

// browser is a club member's browser. The site's session cookie is
// SameSite=Strict, so the browser withholds it on a navigation that starts on
// another site, through every redirect of that navigation. A Refresh header
// starts a new navigation from the site's own page, which is same-site.
type browser struct {
	t       *testing.T
	site    *oauthSite
	cookies map[string]*http.Cookie
	pages   []page // every page the member saw, in order
}

func newBrowser(t *testing.T, site *oauthSite) *browser {
	return &browser{t: t, site: site, cookies: map[string]*http.Cookie{}}
}

func (b *browser) navigate(method, target string, form url.Values, crossSite bool) page {
	b.t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	site, _ := url.Parse(b.site.srv.URL)
	var visited []string
	for hop := 0; hop < 10; hop++ {
		u, err := url.Parse(target)
		if err != nil {
			b.t.Fatalf("navigate to %q: %v", target, err)
		}
		u = site.ResolveReference(u)
		if u.Host != site.Host {
			return page{leftTo: u, visited: visited}
		}
		visited = append(visited, u.String())

		var body io.Reader
		if method == http.MethodPost {
			body = strings.NewReader(form.Encode())
		}
		req, _ := http.NewRequest(method, u.String(), body)
		if method == http.MethodPost {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		req.Header.Set("Accept", "text/html")
		if !crossSite {
			for _, c := range b.cookies {
				req.AddCookie(c)
			}
		}
		resp, err := client.Do(req)
		if err != nil {
			b.t.Fatalf("%s %s: %v", method, u, err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		for _, c := range resp.Cookies() {
			if c.MaxAge < 0 || (!c.Expires.IsZero() && c.Expires.Before(time.Now())) {
				delete(b.cookies, c.Name)
			} else {
				b.cookies[c.Name] = c
			}
		}

		switch {
		case resp.StatusCode >= 300 && resp.StatusCode < 400:
			target, method, form = resp.Header.Get("Location"), http.MethodGet, nil
		case resp.Header.Get("Refresh") != "":
			_, refreshTo, ok := strings.Cut(resp.Header.Get("Refresh"), "url=")
			if !ok {
				b.t.Fatalf("Refresh header without a url: %q", resp.Header.Get("Refresh"))
			}
			target, method, form, crossSite = refreshTo, http.MethodGet, nil, false
		default:
			p := page{status: resp.StatusCode, body: string(raw), visited: visited}
			b.pages = append(b.pages, p)
			return p
		}
	}
	b.t.Fatalf("navigation from %s did not settle", target)
	return page{}
}

// signIn signs the member in on the site's own login page.
func (b *browser) signIn(who clubLogin) {
	b.t.Helper()
	b.submitLogin(b.navigate(http.MethodGet, "/login", nil, false), who)
}

// submitLogin fills in and submits a login page, as the member would.
func (b *browser) submitLogin(login page, who clubLogin) page {
	b.t.Helper()
	if !login.isLoginPage() {
		b.t.Fatalf("expected the login page, got %d: %s", login.status, login.body)
	}
	form := login.hiddenFields()
	form.Set("email", who.email)
	form.Set("password", who.pw)
	return b.navigate(http.MethodPost, "/login", form, false)
}

// authorize is the member's side of an agent's sign-in: the agent host opens
// authURL, the member signs in as who if asked, and answers the consent screen
// with decision ("approve" or "deny"). It returns where the site sent the
// browser back to the agent.
func (b *browser) authorize(authURL string, who clubLogin, decision string) *url.URL {
	b.t.Helper()
	p := b.navigate(http.MethodGet, authURL, nil, true) // the agent host is another site
	if p.isLoginPage() {
		p = b.submitLogin(p, who)
	}
	if !p.isConsentPage() {
		b.t.Fatalf("expected the consent screen, got %d (left to %v): %s", p.status, p.leftTo, p.body)
	}
	form := p.hiddenFields()
	form.Set("decision", decision)
	p = b.navigate(http.MethodPost, "/authorize", form, false)
	if p.leftTo == nil {
		b.t.Fatalf("consent did not send the browser back to the agent: %d %s", p.status, p.body)
	}
	return p.leftTo
}

func (b *browser) sawLoginPage() bool {
	for _, p := range b.pages {
		if p.isLoginPage() {
			return true
		}
	}
	return false
}

func (b *browser) consentPage() page {
	for _, p := range b.pages {
		if p.isConsentPage() {
			return p
		}
	}
	b.t.Fatal("the member never saw a consent screen")
	return page{}
}

// connectAgent connects an MCP agent to the site's /mcp the way an agent
// host does: discovery, dynamic registration, authorization with PKCE
// through the member's browser, and the token exchange.
func (s *oauthSite) connectAgent(t *testing.T, b *browser, who clubLogin, decision string) (*mcp.ClientSession, error) {
	t.Helper()
	handler, err := auth.NewAuthorizationCodeHandler(&auth.AuthorizationCodeHandlerConfig{
		DynamicClientRegistrationConfig: &auth.DynamicClientRegistrationConfig{
			Metadata: &oauthex.ClientRegistrationMetadata{ClientName: "Test Agent", RedirectURIs: []string{agentCallback}},
		},
		AuthorizationCodeFetcher: func(_ context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
			back := b.authorize(args.URL, who, decision)
			q := back.Query()
			if e := q.Get("error"); e != "" {
				return nil, errors.New("authorization refused: " + e)
			}
			return &auth.AuthorizationResult{Code: q.Get("code"), State: q.Get("state"), Iss: q.Get("iss")}, nil
		},
	})
	if err != nil {
		t.Fatalf("OAuth handler: %v", err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test-agent", Version: "v0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: s.srv.URL + "/mcp", OAuthHandler: handler}, nil)
	if err == nil {
		t.Cleanup(func() { _ = session.Close() })
	}
	return session, err
}

// clubWithPicks is week 16 with one Thursday pick each for Avery (SEA) and
// Blair (LAR), so get_today shows whose picks an agent sees.
func clubWithPicks() *fakeClub {
	club := newFakeClub(week16Games())
	club.addPick(avery.id, 16, thuLARatSEA, team("SEA"), models.PickResultPending)
	club.addPick(blair.id, 16, thuLARatSEA, team("LAR"), models.PickResultPending)
	return club
}

func TestAgentSignsInThroughTheLoginPageAndActsAsThatMember(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	b := newBrowser(t, site)

	session, err := site.connectAgent(t, b, avery, "approve")
	if err != nil {
		t.Fatalf("connect: %v", err)
	}

	if !b.sawLoginPage() {
		t.Error("a signed-out member should be sent through the login page")
	}
	if consent := b.consentPage(); !strings.Contains(consent.body, "Test Agent") {
		t.Errorf("the consent screen should name the agent:\n%s", consent.body)
	}
	if picks := todaysPicks(t, session); len(picks) != 1 || picks[0].Side != "SEA" {
		t.Errorf("want only Avery's SEA pick, got %+v", picks)
	}
}

func TestSignedInMemberGoesStraightToConsent(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	b := newBrowser(t, site)
	b.signIn(blair)
	b.pages = nil

	session, err := site.connectAgent(t, b, blair, "approve")
	if err != nil {
		t.Fatalf("connect: %v", err)
	}

	if b.sawLoginPage() {
		t.Error("a member already signed in to the site should skip the login page, even arriving from the agent's site")
	}
	if picks := todaysPicks(t, session); len(picks) != 1 || picks[0].Side != "LAR" {
		t.Errorf("want only Blair's LAR pick, got %+v", picks)
	}
}

func TestEachAgentActsOnlyAsTheMemberWhoApprovedIt(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	averyAgent, err := site.connectAgent(t, newBrowser(t, site), avery, "approve")
	if err != nil {
		t.Fatalf("connect Avery's agent: %v", err)
	}
	blairAgent, err := site.connectAgent(t, newBrowser(t, site), blair, "approve")
	if err != nil {
		t.Fatalf("connect Blair's agent: %v", err)
	}

	if picks := todaysPicks(t, averyAgent); len(picks) != 1 || picks[0].Side != "SEA" {
		t.Errorf("Avery's agent: want only the SEA pick, got %+v", picks)
	}
	if picks := todaysPicks(t, blairAgent); len(picks) != 1 || picks[0].Side != "LAR" {
		t.Errorf("Blair's agent: want only the LAR pick, got %+v", picks)
	}
}

func TestDecliningConsentGrantsNothing(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	b := newBrowser(t, site)
	b.signIn(avery)

	client := site.register(t, agentCallback)
	back := b.authorize(site.authorizeURL(client, newPKCE(), nil), avery, "deny")

	if q := back.Query(); q.Get("error") != "access_denied" || q.Get("state") != "s-123" || q.Get("code") != "" {
		t.Errorf("decline sent the agent %s; want error=access_denied with its state and no code", back)
	}
	if got := site.connections.all(); len(got) != 0 {
		t.Errorf("declining stored connections: %+v", got)
	}
	if _, err := site.connectAgent(t, b, avery, "deny"); err == nil {
		t.Error("an agent whose member declined should not connect")
	}
}

func TestUnauthenticatedMCPGets401PointingAtSignIn(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())

	resp := postInitialize(t, site.srv.URL+"/mcp", "")

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d; want 401", resp.StatusCode)
	}
	challenge := resp.Header.Get("WWW-Authenticate")
	wantMeta := site.srv.URL + "/.well-known/oauth-protected-resource/mcp"
	if !strings.HasPrefix(challenge, "Bearer ") || !strings.Contains(challenge, `resource_metadata="`+wantMeta+`"`) {
		t.Errorf("WWW-Authenticate = %q; want a Bearer challenge naming %s", challenge, wantMeta)
	}
}

func TestSignInMetadataIsServedAtTheWellKnownLocations(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	base := site.srv.URL

	var prm struct {
		Resource             string   `json:"resource"`
		AuthorizationServers []string `json:"authorization_servers"`
	}
	getJSON(t, base+"/.well-known/oauth-protected-resource/mcp", &prm)
	if prm.Resource != base+"/mcp" || len(prm.AuthorizationServers) != 1 || prm.AuthorizationServers[0] != base {
		t.Errorf("protected-resource metadata = %+v; want resource %s/mcp served by %s", prm, base, base)
	}

	var asm map[string]any
	getJSON(t, base+"/.well-known/oauth-authorization-server", &asm)
	want := map[string]any{
		"issuer":                 base,
		"authorization_endpoint": base + "/authorize",
		"token_endpoint":         base + "/token",
		"registration_endpoint":  base + "/register",
	}
	for k, v := range want {
		if asm[k] != v {
			t.Errorf("authorization server metadata %s = %v; want %v", k, asm[k], v)
		}
	}
	if methods, _ := asm["code_challenge_methods_supported"].([]any); len(methods) != 1 || methods[0] != "S256" {
		t.Errorf("code_challenge_methods_supported = %v; want only S256", asm["code_challenge_methods_supported"])
	}
}

func TestRegistrationRefusesRedirectURIsThatAreNotSafeToReturnTo(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	tests := []struct {
		uri    string
		accept bool
	}{
		{"https://claude.ai/api/mcp/auth_callback", true},
		{"http://localhost:33418/callback", true},
		{"http://127.0.0.1:9/callback", true},
		{"cursor://anysphere.cursor-retrieval/oauth/callback", true},
		{"http://agent.example/callback", false}, // plain http off loopback
		{"javascript:alert(1)", false},
		{"data:text/html,hi", false},
		{"https://agent.example/callback#frag", false},
		{"/callback", false},
	}
	for _, tt := range tests {
		status, body := site.registerRaw(t, `{"client_name":"X","redirect_uris":["`+tt.uri+`"]}`)
		if tt.accept && status != http.StatusCreated {
			t.Errorf("%s: status %d (%s); want 201", tt.uri, status, body)
		}
		if !tt.accept && (status != http.StatusBadRequest || !strings.Contains(body, "invalid_redirect_uri")) {
			t.Errorf("%s: status %d (%s); want 400 invalid_redirect_uri", tt.uri, status, body)
		}
	}
}

func TestAuthorizeRefusesARedirectURIThatWasNotRegistered(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	b := newBrowser(t, site)
	b.signIn(avery)
	client := site.register(t, agentCallback)

	p := b.navigate(http.MethodGet, site.authorizeURL(client, newPKCE(), url.Values{"redirect_uri": {"https://evil.example/callback"}}), nil, false)

	if p.leftTo != nil || p.status != http.StatusBadRequest {
		t.Errorf("unregistered redirect URI: status %d, left to %v; want a 400 page on the site", p.status, p.leftTo)
	}
}

func TestAuthorizeRefusesAnUnknownClient(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	b := newBrowser(t, site)
	b.signIn(avery)

	p := b.navigate(http.MethodGet, site.authorizeURL("no-such-client", newPKCE(), nil), nil, false)

	if p.leftTo != nil || p.status != http.StatusBadRequest {
		t.Errorf("unknown client: status %d, left to %v; want a 400 page on the site", p.status, p.leftTo)
	}
}

func TestAuthorizeSendsFaultsBackToTheAgent(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	b := newBrowser(t, site)
	b.signIn(avery)
	client := site.register(t, agentCallback)

	tests := []struct {
		name      string
		overrides url.Values
		wantError string
	}{
		{"no PKCE", url.Values{"code_challenge": {""}, "code_challenge_method": {""}}, "invalid_request"},
		{"plain PKCE", url.Values{"code_challenge_method": {"plain"}}, "invalid_request"},
		{"another resource", url.Values{"resource": {"https://elsewhere.example/mcp"}}, "invalid_target"},
		{"implicit flow", url.Values{"response_type": {"token"}}, "unsupported_response_type"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := b.navigate(http.MethodGet, site.authorizeURL(client, newPKCE(), tt.overrides), nil, false)
			if p.leftTo == nil {
				t.Fatalf("stayed on the site (%d): %s", p.status, p.body)
			}
			if got := p.leftTo.Query().Get("error"); got != tt.wantError || p.leftTo.Query().Get("code") != "" {
				t.Errorf("sent the agent %s; want error=%s and no code", p.leftTo, tt.wantError)
			}
		})
	}
}

func TestTokenExchangeNeedsTheMatchingPKCEVerifier(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	g := site.approvedCode(t, avery)

	status, body := site.exchange(t, g, url.Values{"code_verifier": {newPKCE().verifier}})

	if status != http.StatusBadRequest || body.Error != "invalid_grant" || body.AccessToken != "" {
		t.Errorf("wrong verifier: %d %+v; want 400 invalid_grant", status, body)
	}
	if status, body := site.exchange(t, g, nil); status != http.StatusBadRequest || body.Error != "invalid_grant" {
		t.Errorf("right verifier after a wrong one: %d %+v; want the code already spent", status, body)
	}
}

func TestAnAuthorizationCodeWorksOnce(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	g := site.approvedCode(t, avery)

	status, body := site.exchange(t, g, nil)
	if status != http.StatusOK || body.AccessToken == "" || body.TokenType != "Bearer" {
		t.Fatalf("first exchange: %d %+v; want an access token", status, body)
	}
	if body.ExpiresIn <= 0 || body.ExpiresIn > 3600 {
		t.Errorf("expires_in = %d; want a short-lived token, at most an hour", body.ExpiresIn)
	}

	if status, body := site.exchange(t, g, nil); status != http.StatusBadRequest || body.Error != "invalid_grant" || body.AccessToken != "" {
		t.Errorf("reused code: %d %+v; want 400 invalid_grant", status, body)
	}
}

func TestAnExpiredAuthorizationCodeIsRejected(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	g := site.approvedCode(t, avery)

	site.clock.advance(10 * time.Minute)
	status, body := site.exchange(t, g, nil)

	if status != http.StatusBadRequest || body.Error != "invalid_grant" {
		t.Errorf("expired code: %d %+v; want 400 invalid_grant", status, body)
	}
}

func TestTokenExchangeRefusesACodeUsedOutOfItsContext(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	otherClient := site.register(t, agentCallback)
	tests := []struct {
		name      string
		overrides url.Values
		wantError string
	}{
		{"another client", url.Values{"client_id": {otherClient}}, "invalid_grant"},
		{"another redirect URI", url.Values{"redirect_uri": {"https://agent.example/other"}}, "invalid_grant"},
		{"another resource", url.Values{"resource": {"https://elsewhere.example/mcp"}}, "invalid_target"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := site.exchange(t, site.approvedCode(t, avery), tt.overrides)
			if status != http.StatusBadRequest || body.Error != tt.wantError || body.AccessToken != "" {
				t.Errorf("%d %+v; want 400 %s", status, body, tt.wantError)
			}
		})
	}
}

func TestALoopbackRedirectMatchesOnAnyPort(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	b := newBrowser(t, site)
	b.signIn(avery)
	client := site.register(t, "http://127.0.0.1:9/callback")

	samePath := b.navigate(http.MethodGet, site.authorizeURL(client, newPKCE(), url.Values{"redirect_uri": {"http://127.0.0.1:53682/callback"}}), nil, false)
	if !samePath.isConsentPage() {
		t.Errorf("a native app's loopback redirect on a new port should reach consent; got %d %s", samePath.status, samePath.body)
	}
	otherPath := b.navigate(http.MethodGet, site.authorizeURL(client, newPKCE(), url.Values{"redirect_uri": {"http://127.0.0.1:53682/elsewhere"}}), nil, false)
	if otherPath.status != http.StatusBadRequest || otherPath.leftTo != nil {
		t.Errorf("a loopback redirect on another path: %d, left to %v; want a 400 page", otherPath.status, otherPath.leftTo)
	}
}

func TestAccessTokensAreOpaqueAndStoredOnlyAsHashes(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	_, body := site.exchange(t, site.approvedCode(t, avery), nil)

	if strings.Count(body.AccessToken, ".") == 2 {
		t.Errorf("access token %q looks like a JWT; want an opaque token", body.AccessToken)
	}
	stored := site.connections.all()
	if len(stored) != 1 {
		t.Fatalf("want one connection stored, got %+v", stored)
	}
	if c := stored[0]; c.MemberID != avery.id || c.AccessTokenHash == "" || strings.Contains(c.AccessTokenHash, body.AccessToken) {
		t.Errorf("stored connection %+v; want Avery's, holding a hash and not the token %q", c, body.AccessToken)
	}
	if !callsMCP(t, site, body.AccessToken) {
		t.Error("the issued token should work on /mcp")
	}
}

func TestMCPRefusesExpiredRevokedAndForeignTokens(t *testing.T) {
	tests := []struct {
		name  string
		spoil func(*oauthSite)
	}{
		{"expired", func(s *oauthSite) { s.clock.advance(61 * time.Minute) }},
		{"revoked", func(s *oauthSite) { s.connections.update(func(c *agentauth.Connection) { c.Revoked = true }) }},
		{"for another resource", func(s *oauthSite) {
			s.connections.update(func(c *agentauth.Connection) { c.Resource = "https://elsewhere.example/mcp" })
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			site := newOAuthSite(t, clubWithPicks())
			_, body := site.exchange(t, site.approvedCode(t, avery), nil)
			if !callsMCP(t, site, body.AccessToken) {
				t.Fatal("the fresh token should work")
			}

			tt.spoil(site)

			resp := postInitialize(t, site.srv.URL+"/mcp", body.AccessToken)
			if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(resp.Header.Get("WWW-Authenticate"), "resource_metadata=") {
				t.Errorf("status %d, WWW-Authenticate %q; want 401 pointing at sign-in", resp.StatusCode, resp.Header.Get("WWW-Authenticate"))
			}
		})
	}
}

func TestConsentRefusesACrossSitePost(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	b := newBrowser(t, site)
	b.signIn(avery)
	client := site.register(t, agentCallback)
	consent := b.navigate(http.MethodGet, site.authorizeURL(client, newPKCE(), nil), nil, false)
	form := consent.hiddenFields()
	form.Set("decision", "approve")

	req, _ := http.NewRequest(http.MethodPost, site.srv.URL+"/authorize", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	for _, c := range b.cookies {
		req.AddCookie(c)
	}
	resp, err := noRedirects().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site approval: status %d (Location %q); want 403", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestLoginReturnsOnlyToPathsOnThisSite(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks())
	tests := []struct{ next, want string }{
		{"/authorize?client_id=abc", "/authorize?client_id=abc"},
		{"//evil.example/x", "/"},
		{"https://evil.example/x", "/"},
		{`/\evil.example`, "/"},
		{"", "/"},
	}
	for _, tt := range tests {
		form := url.Values{"email": {avery.email}, "password": {avery.pw}, "next": {tt.next}}
		resp, err := noRedirects().PostForm(site.srv.URL+"/login", form)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if got := resp.Header.Get("Location"); got != tt.want {
			t.Errorf("next=%q: signed in and sent to %q; want %q", tt.next, got, tt.want)
		}
	}
}

// publicRequest is a request as cloudflared forwards it: to the app on
// loopback, with the public Host header and https in X-Forwarded-Proto.
func publicRequest(t *testing.T, site *oauthSite, token string) *http.Response {
	t.Helper()
	req := initializeRequest(t, site.srv.URL+"/mcp", token)
	req.Host = "nfl-parlay.example"
	req.Header.Set("X-Forwarded-Proto", "https")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

func TestBehindTheProxyMCPServesThePublicHostOverLoopback(t *testing.T) {
	site := newOAuthSite(t, clubWithPicks(), siteOptions{behindProxy: true})
	_, body := site.exchange(t, site.approvedCode(t, avery), nil)
	// As if the agent had signed in through the tunnel's public URL.
	site.connections.update(func(c *agentauth.Connection) { c.Resource = "https://nfl-parlay.example/mcp" })

	if resp := publicRequest(t, site, ""); !strings.Contains(resp.Header.Get("WWW-Authenticate"), `"https://nfl-parlay.example/.well-known/oauth-protected-resource/mcp"`) {
		t.Errorf("the challenge should name the public https URL, got %q", resp.Header.Get("WWW-Authenticate"))
	}
	if resp := publicRequest(t, site, body.AccessToken); resp.StatusCode != http.StatusOK {
		t.Errorf("an agent's request through the tunnel: status %d; want 200, not refused as DNS rebinding", resp.StatusCode)
	}
}

func TestLocallyMCPStillRefusesAForeignHostOverLoopback(t *testing.T) {
	member := avery.id
	site := newOAuthSite(t, clubWithPicks(), siteOptions{devMember: &member})

	if resp := publicRequest(t, site, ""); resp.StatusCode != http.StatusForbidden {
		t.Errorf("dev access with a foreign Host: status %d; want 403 from the SDK's DNS-rebinding protection", resp.StatusCode)
	}
}

func TestDevAccessStillWorksBesideOAuth(t *testing.T) {
	member := avery.id
	site := newOAuthSite(t, clubWithPicks(), siteOptions{devMember: &member})

	if picks := todaysPicksOverHTTP(t, site.srv.URL+"/mcp"); len(picks) != 1 || picks[0].Side != "SEA" {
		t.Errorf("dev access: want Avery's SEA pick, got %+v", picks)
	}
	_, body := site.exchange(t, site.approvedCode(t, blair), nil)
	if !callsMCP(t, site, body.AccessToken) {
		t.Error("with dev access on, an OAuth token should still work")
	}
}

// pkce is a PKCE verifier and its S256 challenge.
type pkce struct{ verifier, challenge string }

func newPKCE() pkce {
	v := oauth2.GenerateVerifier()
	return pkce{v, oauth2.S256ChallengeFromVerifier(v)}
}

// register registers an agent host and returns its client ID.
func (s *oauthSite) register(t *testing.T, redirectURI string) string {
	t.Helper()
	status, body := s.registerRaw(t, `{"client_name":"Test Agent","redirect_uris":["`+redirectURI+`"]}`)
	var out struct {
		ClientID string `json:"client_id"`
	}
	if status != http.StatusCreated || json.Unmarshal([]byte(body), &out) != nil || out.ClientID == "" {
		t.Fatalf("register: %d %s", status, body)
	}
	return out.ClientID
}

func (s *oauthSite) registerRaw(t *testing.T, body string) (int, string) {
	t.Helper()
	resp, err := http.Post(s.srv.URL+"/register", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

// authorizeURL builds an authorization request for the client, with state
// "s-123"; overrides replace or (when empty) drop parameters.
func (s *oauthSite) authorizeURL(clientID string, p pkce, overrides url.Values) string {
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {agentCallback},
		"state":                 {"s-123"},
		"code_challenge":        {p.challenge},
		"code_challenge_method": {"S256"},
		"resource":              {s.srv.URL + "/mcp"},
	}
	for k, v := range overrides {
		if len(v) == 1 && v[0] == "" {
			q.Del(k)
		} else {
			q[k] = v
		}
	}
	return s.srv.URL + "/authorize?" + q.Encode()
}

// codeGrant is an authorization code the member approved, with what the
// agent needs to exchange it.
type codeGrant struct {
	clientID, code string
	pkce           pkce
}

// approvedCode registers an agent and has the member approve it, returning the code.
func (s *oauthSite) approvedCode(t *testing.T, who clubLogin) codeGrant {
	t.Helper()
	client := s.register(t, agentCallback)
	p := newPKCE()
	back := newBrowser(t, s).authorize(s.authorizeURL(client, p, nil), who, "approve")
	code := back.Query().Get("code")
	if code == "" {
		t.Fatalf("no code in %s", back)
	}
	if iss := back.Query().Get("iss"); iss != s.srv.URL {
		t.Errorf("iss = %q; want the issuer %s", iss, s.srv.URL)
	}
	return codeGrant{clientID: client, code: code, pkce: p}
}

type tokenBody struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Error        string `json:"error"`
}

// exchange posts the code to the token endpoint; overrides replace parameters.
func (s *oauthSite) exchange(t *testing.T, g codeGrant, overrides url.Values) (int, tokenBody) {
	t.Helper()
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {g.code},
		"client_id":     {g.clientID},
		"redirect_uri":  {agentCallback},
		"code_verifier": {g.pkce.verifier},
		"resource":      {s.srv.URL + "/mcp"},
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

// callsMCP reports whether /mcp accepts the access token.
func callsMCP(t *testing.T, s *oauthSite, token string) bool {
	t.Helper()
	resp := postInitialize(t, s.srv.URL+"/mcp", token)
	return resp.StatusCode == http.StatusOK
}

func initializeRequest(t *testing.T, endpoint, token string) *http.Request {
	t.Helper()
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"probe","version":"0"}}}`
	req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return req
}

func postInitialize(t *testing.T, endpoint, token string) *http.Response {
	t.Helper()
	resp, err := http.DefaultClient.Do(initializeRequest(t, endpoint, token))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

func getJSON(t *testing.T, u string, out any) {
	t.Helper()
	resp, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %d", u, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		t.Fatalf("GET %s: %v", u, err)
	}
}

func noRedirects() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
