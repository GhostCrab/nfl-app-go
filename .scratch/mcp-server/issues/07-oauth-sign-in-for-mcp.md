# 07: OAuth sign-in for `/mcp`

**What to build:** A club member adds the app's `/mcp` URL as a custom connector in claude.ai (or any MCP host). The host discovers the sign-in metadata, registers itself, and sends the member to the existing club login page. Signing in leads to a server-rendered consent screen that names the agent and grants viewing picks and making picks. After the member approves, the host exchanges the code using PKCE and gets an access token. `/mcp` then acts as that member. A member who declines grants nothing, and an unauthenticated call to `/mcp` gets a 401 pointing at the sign-in metadata.

Access tokens are opaque, last about an hour, are stored only as hashes, are checked on every request, and are separate from the browser `auth_token` cookie. Refresh tokens come in ticket 08, and the connected-agents page in ticket 09.

See [spec.md](../spec.md): Auth, Schema changes (OAuth clients, agent connections), Testing Decisions → Seam 2 and Seam 3. Architecture: [ADR 0001](../../../docs/adr/0001-mcp-served-from-the-app-with-its-own-oauth.md).

**Blocked by:** 02 (Tracer bullet), 05 (Mongo test harness)

**Status:** ready-for-agent

- [ ] Protected-resource metadata and authorization-server metadata are served at the standard well-known locations
- [ ] Unauthenticated `/mcp` requests get 401 with a `WWW-Authenticate` header referencing the resource metadata
- [ ] Dynamic client registration stores the client's name and redirect URIs. Authorization requests with an unregistered redirect URI are rejected
- [ ] `/authorize` sends a signed-out member through the existing login page and back. A signed-in member goes straight to consent
- [ ] The consent screen is server-rendered and names the client. Decline returns an access-denied error to the client
- [ ] Authorization code with PKCE S256 is required. A wrong verifier, a reused code, or an expired code is rejected
- [ ] Tokens are bound to the `/mcp` resource (resource indicator). A token for another audience is rejected
- [ ] Access tokens are opaque and short-lived, stored hashed, and checked per request. Each tool acts only as the token's member
- [ ] Dev access from ticket 02 still works locally and is still refused behind the proxy or with TLS on
- [ ] Behind the proxy, the MCP handler sets the SDK's `DisableLocalhostProtection`, because cloudflared on the Pi forwards to `localhost:8080` with the public Host header, which the SDK otherwise refuses with 403. Locally it stays on, guarding dev access against DNS rebinding. Manual check by the owner: a request through the tunnel isn't refused with 403
- [ ] Seam 2 (`httptest`, faked stores) covers metadata, 401, registration, the authorize → login → consent → code flow, PKCE failures, and the token exchange
- [ ] Seam 3 (test harness) covers no raw token being stored in the connections collection
- [ ] Manual check by the owner: connecting from claude.ai as a custom connector works and `get_today` answers for the signed-in member
