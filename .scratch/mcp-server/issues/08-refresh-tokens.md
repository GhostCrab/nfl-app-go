# 08: Refresh tokens so agents stay connected

**What to build:** A connected agent, such as a scheduled morning outlook agent running unattended, keeps working for months without the club member signing in again. When its access token expires, the host silently swaps a refresh token for a new access token and a new refresh token. A refresh token that has already been used is rejected. Expired access tokens are refused with a 401 the host knows how to recover from.

See [spec.md](../spec.md): Auth (refresh-token rotation).

**Blocked by:** 07 (OAuth sign-in)

**Status:** ready-for-agent

- [ ] The token exchange issues a refresh token alongside the access token. Both are stored hashed
- [ ] The refresh grant returns a new access token and a new refresh token, and invalidates the old refresh token
- [ ] Reusing an already-rotated refresh token is rejected
- [ ] Refresh tokens are long-lived, with the lifetime set in config, and expired ones are rejected
- [ ] An expired access token on `/mcp` gets a 401 with `WWW-Authenticate`, not a generic error
- [ ] Each successful `/mcp` call updates the connection's last-used time (used by ticket 09)
- [ ] A replayed authorization code revokes the tokens already issued from it (OAuth 2.1 §4.1.3). Ticket 07 spends a code on first use but doesn't yet remember which connection it produced
- [ ] Seam 2 tests cover refresh success, rotation, reuse rejection, and expired access and refresh tokens
