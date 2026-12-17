package agentauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
)

// grant is what an authorization code stands for until it is exchanged.
type grant struct {
	clientID      string
	redirectURI   string
	codeChallenge string
	resource      string
	memberID      int
	expires       time.Time
	// connectionID names the connection the code's exchange creates, so a
	// replay of the code can revoke it (OAuth 2.1 §4.1.3).
	connectionID string
	// spent is set once the code has been taken, and replayed once it has
	// been taken again.
	spent, replayed bool
}

// codeStore holds authorization codes in memory. A code lives for codeTTL and
// can be taken once; a spent code is remembered until it expires, so its
// replay is recognised. A restart drops pending codes; the agent host just
// starts its sign-in again.
type codeStore struct {
	mu    sync.Mutex
	codes map[string]grant
}

func newCodeStore() *codeStore { return &codeStore{codes: map[string]grant{}} }

func (c *codeStore) issue(g grant, now time.Time) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	for code, old := range c.codes {
		if !now.Before(old.expires) {
			delete(c.codes, code)
		}
	}
	code := rand.Text()
	g.expires = now.Add(codeTTL)
	g.connectionID = rand.Text()
	c.codes[code] = g
	return code
}

// take spends a code and returns its grant, so no code works twice. Taking a
// spent code again returns its grant with spent set, and marks it replayed.
func (c *codeStore) take(code string) (grant, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	g, ok := c.codes[code]
	if ok {
		taken := g
		taken.replayed = g.spent
		taken.spent = true
		c.codes[code] = taken
	}
	return g, ok
}

// wasReplayed reports whether a code has been taken more than once.
func (c *codeStore) wasReplayed(code string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.codes[code].replayed
}

// Error descriptions that more than one check gives.
const (
	codeUnusable    = "the code is unknown or already used"
	refreshUnusable = "the refresh token is unknown, already used, revoked or expired"
)

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
}

// token is the token endpoint.
func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	if allowCORS(w, r) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, oauthError{"invalid_request", "the body must be form-encoded"})
		return
	}
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		s.exchangeCode(w, r)
	case "refresh_token":
		s.refresh(w, r)
	default:
		writeJSON(w, http.StatusBadRequest, oauthError{"unsupported_grant_type", "only authorization_code and refresh_token are supported"})
	}
}

// exchangeCode trades an authorization code and its PKCE verifier for an
// access token, and records the agent connection.
func (s *Server) exchangeCode(w http.ResponseWriter, r *http.Request) {
	form := r.PostForm
	client, err := s.opts.Clients.FindClient(r.Context(), form.Get("client_id"))
	if err != nil {
		log.Printf("agentauth: find client: %v", err)
		writeJSON(w, http.StatusInternalServerError, oauthError{"server_error", ""})
		return
	}
	if client == nil {
		writeJSON(w, http.StatusUnauthorized, oauthError{"invalid_client", "unknown client_id"})
		return
	}
	// Taking the code spends it, even when the rest of the request fails, so
	// a stolen code can't be retried against guessed verifiers.
	g, ok := s.codes.take(form.Get("code"))
	now := s.opts.Now()
	switch {
	case !ok:
		writeJSON(w, http.StatusBadRequest, oauthError{"invalid_grant", codeUnusable})
		return
	case !now.Before(g.expires):
		writeJSON(w, http.StatusBadRequest, oauthError{"invalid_grant", "the code has expired"})
		return
	case g.spent:
		// Someone else may hold this code, so the agent its first exchange
		// connected can't be trusted either.
		s.revokeReplayed(r, g.connectionID)
		writeJSON(w, http.StatusBadRequest, oauthError{"invalid_grant", codeUnusable})
		return
	case g.clientID != client.ID:
		writeJSON(w, http.StatusBadRequest, oauthError{"invalid_grant", "the code was issued to another client"})
		return
	case form.Get("redirect_uri") != "" && form.Get("redirect_uri") != g.redirectURI:
		writeJSON(w, http.StatusBadRequest, oauthError{"invalid_grant", "redirect_uri does not match the authorization request"})
		return
	case !pkceMatches(form.Get("code_verifier"), g.codeChallenge):
		writeJSON(w, http.StatusBadRequest, oauthError{"invalid_grant", "code_verifier does not match the code_challenge"})
		return
	case form.Get("resource") != "" && form.Get("resource") != g.resource:
		writeJSON(w, http.StatusBadRequest, oauthError{"invalid_target", "resource does not match the authorization request"})
		return
	}

	tokens, response := s.newTokens(now)
	conn := Connection{
		ID:       g.connectionID,
		MemberID: g.memberID,
		ClientID: client.ID,
		Tokens:   tokens,
		Resource: g.resource,
		Scope:    Scope,
		IssuedAt: now,
	}
	if err := s.opts.Connections.CreateConnection(r.Context(), conn); err != nil {
		log.Printf("agentauth: store connection: %v", err)
		writeJSON(w, http.StatusInternalServerError, oauthError{"server_error", "could not store the connection"})
		return
	}
	// A replay that arrived before the connection was stored had nothing to
	// revoke, so this exchange revokes it now.
	if s.codes.wasReplayed(form.Get("code")) {
		s.revokeReplayed(r, conn.ID)
		writeJSON(w, http.StatusBadRequest, oauthError{"invalid_grant", codeUnusable})
		return
	}
	writeJSON(w, http.StatusOK, response)
}

// revokeReplayed revokes the connection a replayed code made.
func (s *Server) revokeReplayed(r *http.Request, connectionID string) {
	if err := s.opts.Connections.RevokeConnection(r.Context(), connectionID); err != nil {
		log.Printf("agentauth: revoke connection %s after a code replay: %v", connectionID, err)
		return
	}
	log.Printf("agentauth: authorization code replayed; revoked connection %s", connectionID)
}

// refresh swaps a connection's refresh token for a new token pair. The old
// refresh token stops working, so each one works once.
func (s *Server) refresh(w http.ResponseWriter, r *http.Request) {
	form := r.PostForm
	ctx := r.Context()
	conn, err := s.opts.Connections.FindConnectionByRefreshToken(ctx, hashToken(form.Get("refresh_token")))
	if err != nil {
		log.Printf("agentauth: find connection by refresh token: %v", err)
		writeJSON(w, http.StatusInternalServerError, oauthError{"server_error", ""})
		return
	}
	now := s.opts.Now()
	switch {
	case conn == nil || !now.Before(conn.RefreshExpiresAt):
		writeJSON(w, http.StatusBadRequest, oauthError{"invalid_grant", refreshUnusable})
		return
	case form.Get("client_id") != conn.ClientID:
		writeJSON(w, http.StatusBadRequest, oauthError{"invalid_grant", "the refresh token was issued to another client"})
		return
	case form.Get("resource") != "" && form.Get("resource") != conn.Resource:
		writeJSON(w, http.StatusBadRequest, oauthError{"invalid_target", "resource does not match the connection"})
		return
	}

	tokens, response := s.newTokens(now)
	rotated, err := s.opts.Connections.RotateTokens(ctx, conn.ID, conn.RefreshTokenHash, tokens)
	if err != nil {
		log.Printf("agentauth: rotate tokens: %v", err)
		writeJSON(w, http.StatusInternalServerError, oauthError{"server_error", "could not store the new tokens"})
		return
	}
	if !rotated {
		// The connection is revoked, or another request spent this refresh
		// token first.
		writeJSON(w, http.StatusBadRequest, oauthError{"invalid_grant", refreshUnusable})
		return
	}
	writeJSON(w, http.StatusOK, response)
}

// newTokens makes a fresh token pair: what the connection stores, and what
// the agent host is sent.
func (s *Server) newTokens(now time.Time) (Tokens, tokenResponse) {
	accessToken := rand.Text() + rand.Text()
	refreshToken := rand.Text() + rand.Text()
	return Tokens{
			AccessTokenHash:  hashToken(accessToken),
			AccessExpiresAt:  now.Add(accessTokenTTL),
			RefreshTokenHash: hashToken(refreshToken),
			RefreshExpiresAt: now.Add(s.opts.RefreshTokenTTL),
		}, tokenResponse{
			AccessToken:  accessToken,
			RefreshToken: refreshToken,
			TokenType:    "Bearer",
			ExpiresIn:    int(accessTokenTTL.Seconds()),
			Scope:        Scope,
		}
}

// VerifyAccessToken checks an access token on every /mcp request against the
// stored connections, and names the club member it acts for. It rejects a
// token that is unknown, revoked, expired, or bound to another resource, and
// records each accepted request as the connection's latest use.
func (s *Server) VerifyAccessToken(ctx context.Context, token string, r *http.Request) (*auth.TokenInfo, error) {
	conn, err := s.opts.Connections.FindConnectionByAccessToken(ctx, hashToken(token))
	if err != nil {
		return nil, err
	}
	now := s.opts.Now()
	if conn == nil || conn.Revoked || !now.Before(conn.AccessExpiresAt) || conn.Resource != s.resource(r) {
		return nil, auth.ErrInvalidToken
	}
	// A failed write leaves "last used" stale; the agent still gets its answer.
	if err := s.opts.Connections.MarkConnectionUsed(ctx, conn.ID, now); err != nil {
		log.Printf("agentauth: mark connection %s used: %v", conn.ID, err)
	}
	return &auth.TokenInfo{
		UserID:     strconv.Itoa(conn.MemberID),
		Expiration: conn.AccessExpiresAt,
		Scopes:     strings.Fields(conn.Scope),
	}, nil
}

// hashToken is how a token is stored: never the token itself.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// pkceMatches checks a PKCE S256 verifier against its challenge (RFC 7636).
func pkceMatches(verifier, challenge string) bool {
	if !validPKCEValue(verifier) {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	return subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(challenge)) == 1
}

// validPKCEValue reports whether s is 43 to 128 unreserved characters, the
// shape of a PKCE verifier and of an S256 challenge.
func validPKCEValue(s string) bool {
	if len(s) < 43 || len(s) > 128 {
		return false
	}
	for _, c := range s {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.ContainsRune("-._~", c)) {
			return false
		}
	}
	return true
}
