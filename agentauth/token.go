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
}

// codeStore holds authorization codes in memory. A code lives for codeTTL and
// can be taken once. A restart drops pending codes; the agent host just starts
// its sign-in again.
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
	c.codes[code] = g
	return code
}

// take removes a code and returns its grant, so no code works twice.
func (c *codeStore) take(code string) (grant, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	g, ok := c.codes[code]
	delete(c.codes, code)
	return g, ok
}

type tokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
	Scope       string `json:"scope"`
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
	default:
		writeJSON(w, http.StatusBadRequest, oauthError{"unsupported_grant_type", "only authorization_code is supported"})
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
		writeJSON(w, http.StatusBadRequest, oauthError{"invalid_grant", "the code is unknown or already used"})
		return
	case g.clientID != client.ID:
		writeJSON(w, http.StatusBadRequest, oauthError{"invalid_grant", "the code was issued to another client"})
		return
	case !now.Before(g.expires):
		writeJSON(w, http.StatusBadRequest, oauthError{"invalid_grant", "the code has expired"})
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

	accessToken := rand.Text() + rand.Text()
	conn := Connection{
		ID:              rand.Text(),
		MemberID:        g.memberID,
		ClientID:        client.ID,
		AccessTokenHash: hashToken(accessToken),
		Resource:        g.resource,
		Scope:           Scope,
		IssuedAt:        now,
		ExpiresAt:       now.Add(accessTokenTTL),
	}
	if err := s.opts.Connections.CreateConnection(r.Context(), conn); err != nil {
		log.Printf("agentauth: store connection: %v", err)
		writeJSON(w, http.StatusInternalServerError, oauthError{"server_error", "could not store the connection"})
		return
	}
	writeJSON(w, http.StatusOK, tokenResponse{
		AccessToken: accessToken,
		TokenType:   "Bearer",
		ExpiresIn:   int(accessTokenTTL.Seconds()),
		Scope:       Scope,
	})
}

// VerifyAccessToken checks an access token on every /mcp request against the
// stored connections, and names the club member it acts for. It rejects a
// token that is unknown, revoked, expired, or bound to another resource.
func (s *Server) VerifyAccessToken(ctx context.Context, token string, r *http.Request) (*auth.TokenInfo, error) {
	conn, err := s.opts.Connections.FindConnectionByAccessToken(ctx, hashToken(token))
	if err != nil {
		return nil, err
	}
	if conn == nil || conn.Revoked || !s.opts.Now().Before(conn.ExpiresAt) || conn.Resource != s.resource(r) {
		return nil, auth.ErrInvalidToken
	}
	return &auth.TokenInfo{
		UserID:     strconv.Itoa(conn.MemberID),
		Expiration: conn.ExpiresAt,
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
