# 08: Refresh tokens so agents stay connected

**What to build:** A connected agent, such as a scheduled morning outlook agent running unattended, keeps working for months without the club member signing in again. When its access token expires, the host silently swaps a refresh token for a new access token and a new refresh token. A refresh token that has already been used is rejected. Expired access tokens are refused with a 401 the host knows how to recover from.

See [spec.md](../spec.md): Auth (refresh-token rotation).

**Blocked by:** 07 (OAuth sign-in)

**Status:** resolved

- [x] The token exchange issues a refresh token alongside the access token. Both are stored hashed
- [x] The refresh grant returns a new access token and a new refresh token, and invalidates the old refresh token
- [x] Reusing an already-rotated refresh token is rejected
- [x] Refresh tokens are long-lived, with the lifetime set in config, and expired ones are rejected
- [x] An expired access token on `/mcp` gets a 401 with `WWW-Authenticate`, not a generic error
- [x] Each successful `/mcp` call updates the connection's last-used time (used by ticket 09)
- [x] A replayed authorization code revokes the tokens already issued from it (OAuth 2.1 §4.1.3). Ticket 07 spends a code on first use but doesn't yet remember which connection it produced
- [x] Seam 2 tests cover refresh success, rotation, reuse rejection, and expired access and refresh tokens
- [ ] Manual check by the owner: a claude.ai connector still answers `get_today` more than an hour after connecting, without signing in again

## Comments

**Implemented 2026-12-17.**

What was built:

- **A token pair per connection** ([agentauth/agentauth.go](../../../agentauth/agentauth.go)).
  - `Connection` now embeds `Tokens`: the access token's hash and expiry, and the refresh token's hash and expiry. A refresh replaces the whole pair.
  - The access expiry is renamed `AccessExpiresAt` in Go but keeps the stored key `expires_at`, so ticket 07's documents still read.
  - `LastUsedAt` is nil until the agent first calls `/mcp`.
- **`/token`** ([agentauth/token.go](../../../agentauth/token.go)).
  - The code exchange issues a refresh token beside the access token. Only their SHA-256 hashes are stored.
  - `grant_type=refresh_token` swaps a refresh token for a new pair. It needs the connection's `client_id`, and checks `resource` when sent. An unknown, rotated, expired or revoked refresh token gets `invalid_grant`.
  - Rotation is a compare-and-swap. `RotateTokens` replaces the pair only while the connection is unrevoked and still holds the old refresh hash, so of two refreshes racing with one token, one wins.
  - Each refresh token lasts `MCP_REFRESH_TOKEN_DAYS` (default 90) from when it was issued, so an agent that refreshes within that window stays connected.
  - Metadata and registration now advertise the `refresh_token` grant.
- **Code replay** (OAuth 2.1 §4.1.3). A code's connection ID is fixed when the code is issued. A spent code stays in memory until its five minutes end. A second exchange of it revokes that connection.
  - A replay that lands while the first exchange is still storing its connection is caught as well: the first exchange checks for a replay after storing, and revokes its own connection.
  - Expiry is now checked before the replay check, so an expired code is "expired" however late pruning runs.
- **Last used.** `VerifyAccessToken` stamps the connection on every accepted `/mcp` request. A failed write is logged and the request still proceeds.
- **Expired access tokens** already got 401. A test now pins the `error="invalid_token"` Bearer challenge naming the metadata, which is what tells a host to refresh.
- **Mongo** ([agentauth/mongo_store.go](../../../agentauth/mongo_store.go)) has a unique, **sparse** index on `refresh_token_hash`, so connections from before this ticket, which have none, don't stop the app starting. It also adds `FindConnectionByRefreshToken`, `RotateTokens`, `RevokeConnection` and `MarkConnectionUsed`.
- **Config.** `MCP_REFRESH_TOKEN_DAYS` is in `config.MCPConfig`, refused below 1 by `Validate`, wired in `main.go`, and has a README row. The README's "Connecting an agent" describes refresh and replay.
- **Tests.**
  - Seam 2 ([refresh_test.go](../../../mcpserver/refresh_test.go)) covers:
    - refresh after the access token expires
    - a refresh token working once, with the old access token dying and the current refresh token still working after a rejected reuse
    - two refreshes racing (the fake store lets one land between the other's lookup and rotation)
    - refusal for an expired refresh token, a revoked connection, another agent host, another resource and an unknown token
    - the 90-day window restarting on each refresh, and a configured 7-day lifetime
    - the expired access token's challenge
    - code replay revoking both tokens, only that connection, and during the first exchange's store
    - last used: never, each call, after a refresh, and not on a refused call
    - `golang.org/x/oauth2`'s own refresh (what the MCP SDK's agent host uses) against `/token`
  - Seam 3 ([oauth_mongo_test.go](../../../mcpserver/oauth_mongo_test.go)) covers:
    - rotation, reuse rejection, no raw access or refresh token stored, `last_used_at`, and replay revocation over `MongoStore`
    - `RotateTokens` refusing a spent hash and a revoked connection
    - the store opening over pre-refresh connections
  - Config: `MCP_REFRESH_TOKEN_DAYS` below 1 is refused.
- **`scripts/mutate.sh` KILLED** (25, kept in [08-refresh-tokens.mutations](08-refresh-tokens.mutations)):
  - the refresh token issued, stored only as a hash, the grant routed
  - refresh expiry, bound to the client, the resource
  - the lost race or revoked refused, each refresh restarting the lifetime, the configured and default lifetimes
  - replay recognised, replay revoking its connection (both call sites), the connection ID from the code, the replay during the first exchange, a second take marking a replay
  - last used recorded and at the request's time
  - the grant advertised
  - Mongo: the sparse index, rotating only the current token, only unrevoked, revoke, last used
  - config: at least a day

  A Go-side `conn.Revoked` check on refresh survived, because `RotateTokens` already refuses a revoked connection. It was removed, and the store's contract carries the rule.
  Ticket 07's mutations file had five lines that no longer matched (`code single use`, `store only the hash`, `verify revoked`, `verify expiry`, and the field rename). They were updated, and all 35 are `KILLED`.
- **Smoke.** `scripts/smoke.sh` passes against dev, including creating the new index.
- **Code review.**
  - Standards: no hard violations. Applied: the `AccessExpiresAt` name, shared error descriptions, `taken` in place of a local named like its field. Not applied (judgement calls, listed below): connection rules as methods (Feature Envy), a `tokenHash` type (Primitive Obsession), the 90-day default named in three places, and the race hook relying on lookup-before-rotate call order.
  - Spec: every checkbox covered. Applied: the replay-during-first-exchange race, and the Mongo replay test now replays within the code's five minutes. Raised: reuse doesn't revoke the connection (open decision 1).

**Deploy notes:**

- **New in ops Mongo.**
  - A unique sparse index on `agent_connections.refresh_token_hash`, created at boot. As in ticket 07, if creating it fails, the app exits rather than starting. Pre-refresh connections don't trip it (Seam 3 test).
  - New fields `refresh_token_hash`, `refresh_expires_at` and `last_used_at`.
- **A write per accepted `/mcp` request** (`last_used_at`). `agent_connections` isn't change-streamed (only `games` and `weekly_picks` are), so nothing fans out to browsers.
- **New optional `.env`: `MCP_REFRESH_TOKEN_DAYS`** (default 90). A value below 1 refuses to start. The Pi needs no change.
- **`/token` takes a new grant.** It is the same public endpoint, and it only issues tokens for an existing, unrevoked connection that holds the refresh token. Failures:
  - A store error on refresh gives 500 and fails closed: the host signs in again.
  - A failed last-used write fails open, but only as a stale "last used".
  - A failed revoke after a code replay is logged and the replay is still refused, but the replayed code's connection stays live. That fails open for that one connection.
- **The big change: agent access now outlives the hour.** An agent that refreshes within 90 days stays connected indefinitely. **The revoke page is ticket 09.** If 08 reaches ops before 09, a member can't cut off an agent from the site, only by editing Mongo. Deploying 08 and 09 together avoids that (open decision 9).
- **Connections from ticket 07**, if ops has any, keep working until their hour ends, then can't refresh. Their hosts sign in again.
- **Rollback.** Redeploy the previous binary. It ignores the new fields, has no refresh grant, and hosts go back to signing in hourly. The index stays and is harmless.

**Open decisions:**

1. **Refresh-token reuse is rejected but doesn't revoke the connection.** RFC 9700 §4.14.2 and OAuth 2.1 §4.3.1 describe rotation as reuse *detection*: presenting a rotated token revokes the whole grant.
   - This build only rejects. It keeps no old hashes, so a reused token looks like an unknown one.
   - Why: a host whose refresh response was lost, or that refreshes twice concurrently, would have its legitimate connection killed.
   - Cost: an attacker who refreshes first keeps the connection. The member's host gets `invalid_grant` and signs in again, making a second connection, which ticket 09's list will show.
   - Alternative: keep the last N rotated hashes and revoke on their reuse, perhaps with a few seconds' grace for concurrent refreshes. Worth an ADR either way.
2. **Sliding 90-day window, no absolute cap.** Each refresh starts a new 90 days, so an agent in use never expires. RFC 9700 asks for idle expiry, which this is. Revoke (ticket 09) is the cap.
3. **`MCP_REFRESH_TOKEN_DAYS` is whole days** (an int, at least 1), not a Go duration like `2160h`, to keep `.env` readable.
4. **Spent codes are remembered only for their five minutes.** A replay after that gets "expired" and revokes nothing. Expiry is now checked before the replay check, which changes ticket 07's order: client mismatch used to come before expiry.
5. **A replay during the first exchange fails both requests** and revokes the connection, since either side could be the attacker.
6. **Last used is written on every accepted `/mcp` request**, unthrottled, and not on refresh. A throttle (say once a minute) would cut writes if it matters.
7. **Refresh needs `client_id`** to match the connection (OAuth 2.1 public clients), else `invalid_grant`. `resource` is optional and defaults to the connection's. `scope` is ignored, as at `/authorize`.
8. **`offline_access` isn't advertised.** Refresh tokens are always issued, whatever was requested (MCP SEP-2207 lets a server do either). Registration answers `grant_types` with both grants.
9. **Deploy 08 with 09?** See the deploy notes: 08 alone gives months-long agent access with no revoke button.
10. **Ticket 09's revoke must be member-scoped.** `RevokeConnection(id)` revokes any connection by ID. It is for replay, where there is no member to check. Ticket 09 needs a revoke that also matches the member.
11. **Standards judgement calls not applied:**
    - the token rules as `Connection` methods (`AccessUsable`, `RefreshUsable`)
    - a `tokenHash` type so a raw token can't be stored by mistake
    - the 90-day default in `DefaultRefreshTokenTTL`, `config.go` and the README
    - the race-test hook depending on lookup-before-rotate order (the Mongo test checks the same rule through results)

**Open decisions settled 2026-12-17** (grilling, owner said yes to all):

1. A reused refresh token is only rejected and revokes nothing. Recorded as [ADR 0003](../../../docs/adr/0003-refresh-token-reuse-is-rejected-not-revoked.md).
2. The 90-day window restarts on every refresh, with no absolute cap. Revoking is the cap.
3. `MCP_REFRESH_TOKEN_DAYS` stays whole days, at least 1.
4. Spent codes are remembered only for their five minutes, and expiry is checked before replay.
5. A replay during the first exchange fails both requests and revokes the connection.
6. "Last used" is written on every accepted `/mcp` request, unthrottled. Add a throttle only if Mongo load ever shows it matters.
7. Refresh rules stay: `client_id` must match, `resource` is optional, and `scope` is ignored.
8. Refresh tokens are always issued, and `offline_access` isn't advertised.
9. Tickets 08 and 09 deploy together. 08 is held back from ops until 09 is resolved. The spec and ticket 09 say so.
10. Ticket 09 builds a revoke that also matches the member. A line is added to ticket 09.
11. The four Standards judgement calls are left as they are.
12. GLOSSARY's Agent Connection gains one sentence: "It stays connected while its agent keeps using it, and ends when revoked."
