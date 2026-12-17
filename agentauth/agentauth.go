// Package agentauth is the app's own OAuth 2.1 sign-in server for club
// members' agents (ADR 0001). An agent host discovers it from /mcp's 401,
// registers itself, sends the club member through the site's login page and a
// consent screen, and exchanges the code (PKCE S256) for an access token that
// /mcp accepts as that club member.
//
// Access tokens are opaque, short-lived, stored only as hashes and checked on
// every request. A refresh token, also stored only as a hash, swaps for a new
// pair and then stops working, so an unattended agent stays connected for as
// long as it keeps refreshing. Neither touches the site's auth_token cookie,
// so connecting or dropping an agent never touches a browser session.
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
	// DefaultRefreshTokenTTL is how long a refresh token works when Options
	// doesn't say. Each refresh starts a new one.
	DefaultRefreshTokenTTL = 90 * 24 * time.Hour
	// unusedClientTTL is how long a registered agent host that never got a
	// connection is kept.
	unusedClientTTL = 24 * time.Hour
)

// grantTypes are the grants the token endpoint takes.
var grantTypes = []string{"authorization_code", "refresh_token"}

// Client is an agent host that registered itself (dynamic client registration).
type Client struct {
	ID           string    `bson:"_id"`
	Name         string    `bson:"name"`
	RedirectURIs []string  `bson:"redirect_uris"`
	CreatedAt    time.Time `bson:"created_at"`
}

// Connection is one agent a club member connected: the grant behind its
// tokens. Only the tokens' hashes are stored.
type Connection struct {
	ID       string `bson:"_id"`
	MemberID int    `bson:"member_id"`
	ClientID string `bson:"client_id"`
	Tokens   `bson:",inline"`
	Resource string    `bson:"resource"`
	Scope    string    `bson:"scope"`
	IssuedAt time.Time `bson:"issued_at"`
	// LastUsedAt is the connection's latest accepted /mcp request; nil until
	// the agent first uses it.
	LastUsedAt *time.Time `bson:"last_used_at,omitempty"`
	Revoked    bool       `bson:"revoked"`
}

// Tokens is a connection's current token pair, as hashes. A refresh replaces
// the whole pair.
type Tokens struct {
	AccessTokenHash  string    `bson:"access_token_hash"`
	AccessExpiresAt  time.Time `bson:"expires_at"`
	RefreshTokenHash string    `bson:"refresh_token_hash,omitempty"`
	RefreshExpiresAt time.Time `bson:"refresh_expires_at"`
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
	// FindConnectionByRefreshToken looks a connection up by its current
	// refresh token's hash. It returns nil and no error when none matches.
	FindConnectionByRefreshToken(ctx context.Context, refreshTokenHash string) (*Connection, error)
	// RotateTokens gives an unrevoked connection a new token pair, but only
	// while its refresh token is still oldRefreshTokenHash, so a refresh token
	// rotates once however many requests race with it. It reports whether it
	// did.
	RotateTokens(ctx context.Context, id, oldRefreshTokenHash string, t Tokens) (bool, error)
	// ListMemberConnections returns a club member's unrevoked connections.
	ListMemberConnections(ctx context.Context, memberID int) ([]Connection, error)
	// RevokeConnection ends a connection: neither of its tokens works again.
	// Revoking an unknown ID does nothing. It checks no member, because a code
	// replay has none to check; a member's own revoke is RevokeMemberConnection.
	RevokeConnection(ctx context.Context, id string) error
	// RevokeMemberConnection ends a connection only if it belongs to the club
	// member, and reports whether it does. Revoking one already revoked
	// reports true, so a second Revoke from a stale page still clears its row.
	RevokeMemberConnection(ctx context.Context, memberID int, id string) (bool, error)
	// MarkConnectionUsed records when the connection's agent last used /mcp.
	MarkConnectionUsed(ctx context.Context, id string, at time.Time) error
}

// Options configures the sign-in server.
type Options struct {
	Clients     ClientStore
	Connections ConnectionStore
	// Templates holds the "agent-consent" and "agent-continue" pages.
	Templates *template.Template
	// BehindProxy trusts X-Forwarded-Proto, so URLs say https behind the tunnel.
	BehindProxy bool
	// RefreshTokenTTL is how long a refresh token works; zero means
	// DefaultRefreshTokenTTL.
	RefreshTokenTTL time.Duration
	Now             func() time.Time // defaults to time.Now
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
	if opts.RefreshTokenTTL <= 0 {
		opts.RefreshTokenTTL = DefaultRefreshTokenTTL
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
	// The member's account page lists their agent connections, and each row's
	// Revoke button sends a DELETE. Like consent, no other site may send it.
	r.Handle(accountPath, siteAuth.OptionalAuth(http.HandlerFunc(s.account))).Methods(http.MethodGet)
	r.Handle(accountPath+"/agents/{id}", http.NewCrossOriginProtection().Handler(siteAuth.OptionalAuth(http.HandlerFunc(s.revokeAgent)))).Methods(http.MethodDelete)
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
