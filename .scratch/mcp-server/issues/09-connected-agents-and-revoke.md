# 09: "Connected agents" list and revoke

**What to build:** A signed-in club member opens their account page and sees a "Connected agents" section: one row per agent connection, with the agent's name, when it was connected, and when it was last used. Each row has a Revoke button, an HTMX request with no custom JavaScript, that removes the row. The agent's very next `/mcp` call, and its next refresh attempt, then fail with "not authorized". Revoking never signs the member out of the website.

See [spec.md](../spec.md): Auth ("Connected agents"), user stories 9 to 13.

**Blocked by:** 07 (OAuth sign-in)

**Status:** ready-for-agent

**Deploy:** ticket 08 (refresh tokens) is held back from ops until this ticket is resolved, and the two deploy together. Ticket 08 alone gives agents months of access with no Revoke button.

- [ ] The app has no account page today. This ticket adds a minimal one behind sign-in, reachable from the existing signed-in navigation, holding only the "Connected agents" section for now
- [ ] The account page lists only the signed-in member's agent connections: client name, connected at, last used (or "never")
- [ ] Revoke is an HTMX request that swaps the row out. It works without a full page reload, per HTMX docs conventions
- [ ] A member can revoke only their own connections. Another member's connection ID is rejected. The store's revoke must match the member as well as the ID: ticket 08's `RevokeConnection(id)` checks no member, because it serves code replay, where there is no member to check
- [ ] After revoke, both the access token and the refresh token for that connection are rejected immediately
- [ ] The member's browser `auth_token` session is unaffected by revoke
- [ ] The agent's name comes from `oauth_clients`: a connection stores only its `client_id` (ticket 07)
- [ ] Registered agent hosts that never got a connection are deleted after a day, since `/register` is open to anyone (ticket 07)
- [ ] Seam 2 tests cover listing, revoking, cross-member rejection, immediate token rejection, and the cookie surviving
- [ ] Manual check by the owner: the page renders correctly on desktop and in the iOS standalone layout
