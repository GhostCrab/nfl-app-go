package mcpserver

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// HandlerOptions configures the /mcp HTTP handler.
type HandlerOptions struct {
	Club   ClubData
	Season int
	Now    func() time.Time // defaults to time.Now

	// Verify checks an OAuth access token and names the club member it acts
	// for (agentauth.Server.VerifyAccessToken). Nil rejects every token.
	Verify auth.TokenVerifier
	// ResourceMetadataURL names /mcp's protected-resource metadata in the
	// WWW-Authenticate challenge of a 401, so an agent host can find sign-in.
	ResourceMetadataURL func(r *http.Request) string

	// BehindProxy turns off the SDK's DNS-rebinding protection. cloudflared
	// reaches the app on localhost with the public Host header, which the
	// protection would refuse with 403. Locally it stays on, guarding dev
	// access.
	BehindProxy bool

	// DevAccess makes requests that carry no Authorization header act as the
	// club member DevMemberID, without OAuth. For local development only;
	// config refuses it behind the proxy or with TLS on.
	DevAccess   bool
	DevMemberID int
}

// devAccessToken stands in for a bearer token under dev access, so the
// request takes the same identity path a real token will.
const devAccessToken = "dev-access"

// NewHandler serves MCP over Streamable HTTP. Each request must carry an
// identity: a session's server is built for the club member that identity
// names, and the SDK refuses requests on that session from anyone else.
func NewHandler(opts HandlerOptions) http.Handler {
	streamable := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		info := auth.TokenInfoFromContext(r.Context())
		if info == nil {
			return nil
		}
		member, err := strconv.Atoi(info.UserID)
		if err != nil {
			return nil
		}
		return NewServer(Options{Club: opts.Club, Season: opts.Season, MemberID: member, Now: opts.Now})
	}, &mcp.StreamableHTTPOptions{DisableLocalhostProtection: opts.BehindProxy})

	verify := func(ctx context.Context, token string, r *http.Request) (*auth.TokenInfo, error) {
		if opts.DevAccess && token == devAccessToken {
			return &auth.TokenInfo{
				UserID:     strconv.Itoa(opts.DevMemberID),
				Expiration: time.Now().Add(time.Hour),
			}, nil
		}
		if opts.Verify == nil {
			return nil, auth.ErrInvalidToken
		}
		return opts.Verify(ctx, token, r)
	}
	// Built per request, because the challenge names the metadata at the
	// public URL this request reached.
	var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var challenge *auth.RequireBearerTokenOptions
		if opts.ResourceMetadataURL != nil {
			challenge = &auth.RequireBearerTokenOptions{ResourceMetadataURL: opts.ResourceMetadataURL(r)}
		}
		auth.RequireBearerToken(verify, challenge)(streamable).ServeHTTP(w, r)
	})

	if opts.DevAccess {
		handler = withDevAccessToken(handler)
	}
	// Agents are not browsers; this refuses cross-site browser requests so a
	// web page can't drive a local dev-access server.
	return http.NewCrossOriginProtection().Handler(handler)
}

// withDevAccessToken supplies the dev-access token to requests that carry no
// Authorization header, so a local MCP client needs no configuration.
func withDevAccessToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			r = r.Clone(r.Context())
			r.Header.Set("Authorization", "Bearer "+devAccessToken)
		}
		next.ServeHTTP(w, r)
	})
}
