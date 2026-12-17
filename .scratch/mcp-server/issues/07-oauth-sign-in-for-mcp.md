# 07: OAuth sign-in for `/mcp`

**What to build:** A club member adds the app's `/mcp` URL as a custom connector in claude.ai (or any MCP host). The host discovers the sign-in metadata, registers itself, and sends the member to the existing club login page. Signing in leads to a server-rendered consent screen that names the agent and grants viewing picks and making picks. After the member approves, the host exchanges the code using PKCE and gets an access token. `/mcp` then acts as that member. A member who declines grants nothing, and an unauthenticated call to `/mcp` gets a 401 pointing at the sign-in metadata.

Access tokens are opaque, last about an hour, are stored only as hashes, are checked on every request, and are separate from the browser `auth_token` cookie. Refresh tokens come in ticket 08, and the connected-agents page in ticket 09.

See [spec.md](../spec.md): Auth, Schema changes (OAuth clients, agent connections), Testing Decisions → Seam 2 and Seam 3. Architecture: [ADR 0001](../../../docs/adr/0001-mcp-served-from-the-app-with-its-own-oauth.md).

**Blocked by:** 02 (Tracer bullet), 05 (Mongo test harness)

**Status:** resolved

- [x] Protected-resource metadata and authorization-server metadata are served at the standard well-known locations
- [x] Unauthenticated `/mcp` requests get 401 with a `WWW-Authenticate` header referencing the resource metadata
- [x] Dynamic client registration stores the client's name and redirect URIs. Authorization requests with an unregistered redirect URI are rejected
- [x] `/authorize` sends a signed-out member through the existing login page and back. A signed-in member goes straight to consent
- [x] The consent screen is server-rendered and names the client. Decline returns an access-denied error to the client
- [x] Authorization code with PKCE S256 is required. A wrong verifier, a reused code, or an expired code is rejected
- [x] Tokens are bound to the `/mcp` resource (resource indicator). A token for another audience is rejected
- [x] Access tokens are opaque and short-lived, stored hashed, and checked per request. Each tool acts only as the token's member
- [x] Dev access from ticket 02 still works locally and is still refused behind the proxy or with TLS on
- [ ] Behind the proxy, the MCP handler sets the SDK's `DisableLocalhostProtection`, because cloudflared on the Pi forwards to `localhost:8080` with the public Host header, which the SDK otherwise refuses with 403. Locally it stays on, guarding dev access against DNS rebinding. Manual check by the owner: a request through the tunnel isn't refused with 403
- [x] Seam 2 (`httptest`, faked stores) covers metadata, 401, registration, the authorize → login → consent → code flow, PKCE failures, and the token exchange
- [x] Seam 3 (test harness) covers no raw token being stored in the connections collection
- [ ] Manual check by the owner: connecting from claude.ai as a custom connector works and `get_today` answers for the signed-in member

## Comments

**Implemented 2026-12-16.**

What was built:

- **[agentauth/](../../../agentauth/agentauth.go), the app's own OAuth 2.1 server.**
  - Protected-resource metadata is served at `/.well-known/oauth-protected-resource/mcp`, and authorization server metadata at `/.well-known/oauth-authorization-server`. The latter advertises S256 only, public clients only, and RFC 9207 `iss`.
  - `/register` is dynamic client registration. It stores the agent's name and redirect URIs in `oauth_clients`, and refuses unsafe redirect URIs: plain http off loopback, `javascript:`/`data:`/`file:` and similar, fragments, and relative URIs.
  - `GET /authorize` validates the request. An unknown client or unregistered redirect URI gets a 400 page on the site. Every other fault goes back to the agent: `invalid_request` without PKCE S256, `invalid_target` for another resource, `unsupported_response_type`.
  - A signed-in member sees the consent screen ([templates/agent-signin.html](../../../templates/agent-signin.html)). It names the agent, says what it can do, and names the host that approving returns to.
  - `POST /authorize` takes Approve or Decline behind `http.NewCrossOriginProtection`. Decline sends `error=access_denied`, and Approve a one-time code.
  - `/token` exchanges the code: PKCE S256 verified, single use, five-minute life, bound to its client, redirect URI and resource. It issues an opaque one-hour access token and stores only its SHA-256 hash in `agent_connections`.
  - `VerifyAccessToken` checks every `/mcp` request against the store and rejects unknown, revoked, expired and other-resource tokens.
- **The Strict cookie bounce (owner's choice this session).** When `/authorize` sees no session, it answers with a page carrying `Refresh: 0; url=/authorize?…&same_site=1` and a Continue link. That navigation starts on the site, so the `SameSite=Strict` cookie comes along, and a signed-in member goes straight to consent. Only a marked request that still has no session goes to `/login?next=…`.
- **Login page.** It carries `next` through the form and through failed attempts. `localPath` keeps it to paths on this site: no `//host`, `/\host`, scheme or host.
- **`/mcp`** ([mcpserver/handler.go](../../../mcpserver/handler.go)).
  - It takes `Verify` and `ResourceMetadataURL`, so a 401 carries `WWW-Authenticate: Bearer resource_metadata="…/.well-known/oauth-protected-resource/mcp"`.
  - Dev access still answers requests with no Authorization header, and OAuth tokens work beside it.
  - `BehindProxy` sets the SDK's `DisableLocalhostProtection`, which stays on locally.
- **Wiring.** `main.go` builds `agentauth.NewMongoStore` (unique index on `access_token_hash`) and the server on the normal path only, and registers its routes after `/mcp`. Demo mode returns before any of it.
- **Tests.**
  - Seam 2 ([oauth_test.go](../../../mcpserver/oauth_test.go)) uses the SDK's own OAuth client (`auth.AuthorizationCodeHandler`) as the agent host. A simulated browser withholds the Strict cookie on cross-site navigations, as a real browser does. The tests cover:
    - a signed-out member through the login page
    - a signed-in member straight to consent
    - two agents each acting only as their member, and decline
    - the 401 challenge and both metadata documents
    - registration's redirect URI table, an unregistered redirect URI, an unknown client, and authorize faults
    - PKCE wrong verifier, code reuse and expiry, and a code from another client, redirect URI or resource
    - opaque, hashed tokens, and expired, revoked and other-resource tokens on `/mcp`
    - a cross-site consent post, and login `next`
    - loopback any-port matching
    - the proxy: the public Host over loopback works, and is refused locally
    - dev access beside OAuth
  - Seam 3 ([oauth_mongo_test.go](../../../mcpserver/oauth_mongo_test.go)) runs the full sign-in over `MongoStore` on a throwaway database. No raw token appears in `agent_connections`, and the client's name and redirect URIs round-trip.
  - `scripts/check.sh` passes with the database tests running.
- **Smoke.** `scripts/smoke.sh` now checks the authorization server metadata's issuer, and that a bogus bearer token gets 401 with the resource metadata URL. It passes against dev.
- **`scripts/mutate.sh` KILLED:**
  - the same-site bounce, and login keeping `next`
  - `localPath` refusing `/\` and scheme/host
  - unknown client and unregistered redirect pages
  - loopback any port, but the same path
  - PKCE S256 required, the S256 method, the authorize resource, `response_type=code`
  - decline, consent as the signed-in member, cross-site consent refused
  - code single use, expiry, bound to client, bound to redirect URI
  - verifier checked, and the PKCE comparison
  - the token resource, storing only the hash
  - verify: revoked, expiry and audience
  - https behind the proxy, rebinding protection off behind the proxy and on locally
  - the challenge naming the metadata, OAuth beside dev access
  - registration: http only on loopback, no `javascript:`/`data:`, no fragment, absolute only

  A `//host` guard in `localPath` survived because `url.Parse` already reads it as a host, so it was removed.
  The list is kept in [07-oauth-sign-in-for-mcp.mutations](07-oauth-sign-in-for-mcp.mutations). `scripts/mutate.sh -f` on it reports all 35 `KILLED` (re-run at the retro).
- **Code review.**
  - Standards: no hard violations. Applied: one OAuth parameter list (the consent fields range over `params()`), and clearer names (`siteAuth`, `form`, `retry`/`sameSite`/`afterLogin`).
  - Spec: no blockers. Its decision points are below.
- **README** has a "Connecting an agent" section. **CLAUDE.md** describes agent sign-in and the bounce.

**Deploy notes** (added at the retro, from a read-only look at the Pi):

- **New in ops Mongo.** The `oauth_clients` and `agent_connections` collections, and a unique index on `agent_connections.access_token_hash`, created at boot. If creating the index fails, the app exits rather than starting. The same `nflapp` user created it on dev.
- **New public endpoints.**
  - `/.well-known/oauth-protected-resource/mcp` and `/.well-known/oauth-authorization-server`, both read-only.
  - `/register`, open to anyone, with each call adding a document. Fails open in the sense of unbounded writes; cleanup is in ticket 09.
  - `/authorize`, which needs a signed-in member who approves.
  - `/token`, which needs a code that member approved.
- **`/mcp` now accepts tokens.** Before, it answered 401 to everything in ops. Now an agent a member approved can read and make that member's picks.
  - There is no revoke page until ticket 09, but a token dies within the hour.
  - There are no refresh tokens until ticket 08, so hosts ask the member to sign in again about hourly.
- **`.env` and tunnel: no changes needed.**
  - Ops runs with `BEHIND_PROXY=true`: the live `/logout` cookie has no `Secure` flag, which is what the app sets behind the proxy. The https URLs and the DNS-rebinding switch depend on it.
  - `/etc/cloudflared/config.yml` maps `nfl-parlay.pielow.io` to `http://localhost:8080` with no `httpHostHeader` override, so the public Host reaches the app.
  - `X-Forwarded-Proto: https` is documented by Cloudflare as the visitor's protocol, but not yet observed at the origin. Without it, sign-in URLs say `http://` and claude.ai refuses to connect. That fails closed.
- **Rollback.** Redeploy the previous binary. The new collections are then inert.

**Open decisions:**

1. **The bounce relies on the browser treating a `Refresh` navigation as same-site.** Chrome and Firefox do. Safari is the one to watch in the owner's claude.ai check. The Continue link is a click, which is always same-site, so the worst case is one extra tap.
2. **Public URLs come from the request**, not from a configured base URL: the Host header, plus `X-Forwarded-Proto: https` trusted only with `BEHIND_PROXY=true`. The Pi needs no `.env` change. The issuer, resource and challenge all follow whichever host the agent used.
3. **Only the path-specific protected-resource metadata** (`/.well-known/oauth-protected-resource/mcp`) is served, not the root one. Agents find it through the 401's `resource_metadata`. A root document would have to name the origin as its resource, and tokens are bound to `/mcp`.
4. **Endpoints sit at the root** (`/authorize`, `/token`, `/register`). These are also the paths older MCP clients assume without metadata.
5. **Public clients only.** Registration always answers `token_endpoint_auth_method: none` and issues no secret, whatever the client asked for. PKCE is the proof.
6. **A loopback redirect matches on any port** (RFC 8252 §7.3), and `localhost` counts as loopback. Native agents such as Claude Code pick a free port each time. This loosens the checkbox's literal "unregistered redirect URI is rejected" for http loopback only: same host and path, any port. Narrow it to IP literals (§8.3) or exact ports if preferred.
7. **Redirect schemes go through a denylist.** https, loopback http and any app scheme are allowed, except `javascript`, `data`, `file`, `vbscript`, `blob`, `about`, `ftp` and `ws`/`wss`. An allowlist of reverse-DNS private schemes would be tighter but would refuse e.g. `cursor://`.
8. **Authorization codes live in memory** for five minutes. A restart drops pending codes, and the agent starts sign-in again. A code is spent by its first exchange attempt even when that attempt fails, so a stolen code can't be retried against guessed verifiers.
9. **A replayed code doesn't revoke tokens already issued from it.** OAuth 2.1 says SHOULD. It needs spent codes remembered with their connection ID. Could go with ticket 08's rotation work.
10. **`/register` is unauthenticated and unbounded.** Each call adds an `oauth_clients` document. Rate limiting is out of scope by the spec. Cleaning up clients with no connections could go with ticket 09.
11. **The scope is named `picks`.** Requested scopes are ignored, and every token gets `picks`. A missing `resource` at `/authorize` defaults to `/mcp`, and a different one is refused.
12. **Additions beyond the ticket:**
    - RFC 9207 `iss` on the redirect back, which the SDK client then requires
    - CORS on discovery, `/register` and `/token`, for browser-based hosts such as the MCP Inspector
    - the consent screen naming the return host, so a misleading agent name can't hide where approval goes
    - an approval log line naming the member
13. **A connection stores `client_id`, not the agent's name.** Ticket 09's list will join `oauth_clients`.
14. **Where the tests live.** The agent sign-in tests are in `mcpserver/`, to reuse its fake club and `get_today` helpers. `agentauth/` has no test files of its own. The sign-in server's clock in those tests starts at the real time, not a fixed Pacific time, because the SDK checks token expiry against the real clock. Nothing in sign-in depends on a Pacific date.
15. **`BEHIND_PROXY` defaults to `true`** in `config/config.go`, but the README says `false`, and this predates the ticket. A local run that doesn't set it gets the proxy behaviour, which now includes the rebinding check being off. Dev access refuses to start in that state, so dev access is still guarded. Make the README or the default agree.
16. **Glossary.** "Agent", "agent host" (`Client` in code) and "agent connection" have no glossary entries yet.
17. **`go.mod` and gofmt.** `golang.org/x/oauth2` (test PKCE helpers) and `github.com/google/jsonschema-go` (already imported directly) moved from indirect to direct with `go mod tidy`. `handlers/auth.go` was gofmt'd as a whole, so its diff includes whitespace.

**Open decisions settled 2026-12-16** (grilling, owner said yes to all):

1. The `Refresh` bounce plus Continue link stays. The owner checks Safari during the claude.ai connector test. Recorded as [ADR 0002](../../../docs/adr/0002-strict-session-cookie-with-same-site-bounce-for-agent-sign-in.md).
2. URLs come from the request's Host, with https only behind the proxy. There is no `PUBLIC_URL` setting. The spec's Auth section says so.
3. Only the path-specific protected-resource metadata is served.
4. The endpoints sit at the root, and every registration is a public client (no secret). The spec says so.
5. Loopback redirects match on any port (same host and path, `localhost` included). That meets the "unregistered redirect URI is rejected" checkbox.
6. Redirect schemes keep the denylist.
7. Codes stay in memory for five minutes and are spent by any exchange attempt.
8. Revoking tokens issued from a replayed code moves to [ticket 08](08-refresh-tokens.md) as a checkbox.
9. Deleting agent hosts that never got a connection, after a day, goes to [ticket 09](09-connected-agents-and-revoke.md).
10. The scope stays `picks`, requested scopes are ignored, and a missing resource defaults to `/mcp`. The spec names the scope.
11. The additions stay: `iss`, CORS on discovery/`/register`/`/token`, the return host on the consent screen, and the approval log line.
12. Connections store `client_id` only. Ticket 09 gains a line to read names from `oauth_clients`.
13. Tests stay in `mcpserver/`. CODING_STANDARDS' time rule now exempts token and code expiry.
14. `BEHIND_PROXY`'s default stays `true`, and the README table now says so.
15. **Agent**, **Agent Host** and **Agent Connection** are in the glossary.
16. ADR 0002 records the Strict cookie and the same-site bounce.
17. The `go.mod` promotions and the whole-file gofmt of `handlers/auth.go` stand.
