// Package agentauth is the app's own OAuth 2.1 sign-in server for club
// members' agents (ADR 0001). An agent host discovers it from /mcp's 401,
// registers itself, sends the club member through the site's login page and a
// consent screen, and exchanges the code (PKCE S256) for an access token that
// /mcp accepts as that club member.
//
// Access tokens are opaque, short-lived, stored only as hashes and checked on
// every request. They are separate from the site's auth_token cookie, so
// connecting or dropping an agent never touches a browser session.
package agentauth

import (
	"context"
	"html/template"
	"net/http"
	"time"

	"nfl-app-go/middleware"

	"github.com/gorilla/mux"
)

// Scope is the single grant a club member gives an agent: view their picks
// and make picks for them.
const Scope = "picks"

const (
	// mcpPath is the protected resource tokens are bound to.
	mcpPath = "/mcp"
	// accessTokenTTL is how long an access token works.
	accessTokenTTL = time.Hour
	// codeTTL is how long an authorization code waits for its exchange.
	codeTTL = 5 * time.Minute
)

// Client is an agent host that registered itself (dynamic client registration).
type Client struct {
	ID           string    `bson:"_id"`
	Name         string    `bson:"name"`
	RedirectURIs []string  `bson:"redirect_uris"`
	CreatedAt    time.Time `bson:"created_at"`
}

// Connection is one agent a club member connected: the grant behind its
// access token. Only the token's hash is stored.
type Connection struct {
	ID              string    `bson:"_id"`
	MemberID        int       `bson:"member_id"`
	ClientID        string    `bson:"client_id"`
	AccessTokenHash string    `bson:"access_token_hash"`
	Resource        string    `bson:"resource"`
	Scope           string    `bson:"scope"`
	IssuedAt        time.Time `bson:"issued_at"`
	ExpiresAt       time.Time `bson:"expires_at"`
	Revoked         bool      `bson:"revoked"`
}

// ClientStore holds registered agent hosts.
type ClientStore interface {
	CreateClient(ctx context.Context, c Client) error
	// FindClient returns nil and no error for an unknown client ID.
	FindClient(ctx context.Context, id string) (*Client, error)
}

// ConnectionStore holds club members' agent connections.
type ConnectionStore interface {
	CreateConnection(ctx context.Context, c Connection) error
	// FindConnectionByAccessToken looks a connection up by its access token's
	// hash. It returns nil and no error when none matches.
	FindConnectionByAccessToken(ctx context.Context, accessTokenHash string) (*Connection, error)
}

// Options configures the sign-in server.
type Options struct {
	Clients     ClientStore
	Connections ConnectionStore
	// Templates holds the "agent-consent" and "agent-continue" pages.
	Templates *template.Template
	// BehindProxy trusts X-Forwarded-Proto, so URLs say https behind the tunnel.
	BehindProxy bool
	Now         func() time.Time // defaults to time.Now
}

// Server is the sign-in server. Its routes go on the site's router with
// Register, and /mcp checks tokens with VerifyAccessToken.
type Server struct {
	opts  Options
	codes *codeStore
}

// New builds the sign-in server.
func New(opts Options) *Server {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Server{opts: opts, codes: newCodeStore()}
}

// Register adds the sign-in routes to the site's router. siteAuth is the
// site's own cookie authentication, so a club member signed in to the site is
// recognised on /authorize.
func (s *Server) Register(r *mux.Router, siteAuth *middleware.AuthMiddleware) {
	r.HandleFunc("/.well-known/oauth-protected-resource"+mcpPath, s.protectedResourceMetadata).Methods(http.MethodGet, http.MethodOptions)
	r.HandleFunc("/.well-known/oauth-authorization-server", s.authServerMetadata).Methods(http.MethodGet, http.MethodOptions)
	r.HandleFunc("/register", s.register).Methods(http.MethodPost, http.MethodOptions)
	r.Handle("/authorize", siteAuth.OptionalAuth(http.HandlerFunc(s.authorizePage))).Methods(http.MethodGet)
	// The consent form posts back here. Refusing cross-site posts means no
	// other site can approve an agent on a member's behalf.
	r.Handle("/authorize", http.NewCrossOriginProtection().Handler(siteAuth.OptionalAuth(http.HandlerFunc(s.consent)))).Methods(http.MethodPost)
	r.HandleFunc("/token", s.token).Methods(http.MethodPost, http.MethodOptions)
}

// issuer is the site's public origin as this request reached it, which is
// also the authorization server's issuer identifier.
func (s *Server) issuer(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || (s.opts.BehindProxy && r.Header.Get("X-Forwarded-Proto") == "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// resource is /mcp's resource identifier, the audience every token is bound to.
func (s *Server) resource(r *http.Request) string {
	return s.issuer(r) + mcpPath
}

// ResourceMetadataURL is where /mcp's protected-resource metadata lives, for
// the WWW-Authenticate challenge on an unauthenticated request.
func (s *Server) ResourceMetadataURL(r *http.Request) string {
	return s.issuer(r) + "/.well-known/oauth-protected-resource" + mcpPath
}
