# 09: "Connected agents" list and revoke

**What to build:** A signed-in club member opens their account page and sees a "Connected agents" section: one row per agent connection, with the agent's name, when it was connected, and when it was last used. Each row has a Revoke button, an HTMX request with no custom JavaScript, that removes the row. The agent's very next `/mcp` call, and its next refresh attempt, then fail with "not authorized". Revoking never signs the member out of the website.

See [spec.md](../spec.md): Auth ("Connected agents"), user stories 9 to 13.

**Blocked by:** 07 (OAuth sign-in)

**Status:** resolved

**Deploy:** ticket 08 (refresh tokens) is held back from ops until this ticket is resolved, and the two deploy together. Ticket 08 alone gives agents months of access with no Revoke button.

- [x] The app has no account page today. This ticket adds a minimal one behind sign-in, reachable from the existing signed-in navigation, holding only the "Connected agents" section for now
- [x] The account page lists only the signed-in member's agent connections: client name, connected at, last used (or "never")
- [x] Revoke is an HTMX request that swaps the row out. It works without a full page reload, per HTMX docs conventions
- [x] A member can revoke only their own connections. Another member's connection ID is rejected. The store's revoke must match the member as well as the ID: ticket 08's `RevokeConnection(id)` checks no member, because it serves code replay, where there is no member to check
- [x] After revoke, both the access token and the refresh token for that connection are rejected immediately
- [x] The member's browser `auth_token` session is unaffected by revoke
- [x] The agent's name comes from `oauth_clients`: a connection stores only its `client_id` (ticket 07)
- [x] Registered agent hosts that never got a connection are deleted after a day, since `/register` is open to anyone (ticket 07)
- [x] Seam 2 tests cover listing, revoking, cross-member rejection, immediate token rejection, and the cookie surviving
- [ ] Manual check by the owner: the page renders correctly on desktop and in the iOS standalone layout

## Comments

**Implemented 2026-12-17.**

What was built:

- **The account page** ([agentauth/account.go](../../../agentauth/account.go), [templates/account.html](../../../templates/account.html)).
  - `GET /account` shows a signed-in member's "Connected agents" list. A signed-out browser goes to `/login?next=/account` and comes back after signing in.
  - It is reachable from the member's name in the signed-in navigation on the dashboard, statistics and odds pages. The name is now a link.
  - Each row shows the agent's name, read from `oauth_clients`, when it was connected, and when it last used `/mcp` ("never" until then). Times are Pacific, for example "Dec 17, 2026, 9:05 AM PT".
  - Rows are sorted newest first. A connection whose access and refresh tokens have both expired is left out, since its agent has to sign in again anyway.
- **Revoke.**
  - Each row's button is `hx-delete="/account/agents/{id}"` with `hx-target="closest .agent-row"`, `hx-swap="outerHTML"` and `hx-confirm`. The server answers 200 with an empty body, which removes the row, as in HTMX's delete-row example.
  - When the last row goes, CSS `:has` shows "No agents are connected." There is no custom JavaScript. The page's only script is the dashboard's theme-on-load snippet.
  - The DELETE sits behind `http.NewCrossOriginProtection`, as consent does. It takes the member from the session cookie and never sets a cookie.
  - The handler logs which member revoked which connection.
- **A member-scoped store** ([agentauth/agentauth.go](../../../agentauth/agentauth.go), [agentauth/mongo_store.go](../../../agentauth/mongo_store.go)).
  - `ListMemberConnections(member)` returns the member's unrevoked connections.
  - `RevokeMemberConnection(member, id)` matches both the member and the ID. A stale page revoking its own already-revoked connection gets 200, and another member's ID gets 404.
  - Ticket 08's `RevokeConnection(id)` stays for code replay, and its doc comment points here.
  - Revocation needed no token changes. `VerifyAccessToken` already refuses a revoked connection with a 401 `invalid_token` challenge, and `RotateTokens` refuses to rotate one.
- **Cleanup of unused agent hosts.**
  - `MongoStore.PruneUnusedClients(now)` deletes `oauth_clients` registered more than a day before `now` that no connection names, revoked or not.
  - `main.go` runs it at boot and then hourly (`PruneUnusedClientsEvery`), and it logs only when it deletes something.
- **Tests.**
  - Seam 2 ([connected_agents_test.go](../../../mcpserver/connected_agents_test.go)) covers:
    - the list: only this member's connections, names, connected and last-used times in Pacific, newest first, including a connection whose access token has expired but which can still refresh
    - revoke: 200 with an empty body; the revoked agent's next `/mcp` call gets 401 `invalid_token`; its refresh gets `invalid_grant`; the member's other agent keeps working; no cookie is set; the member is still signed in afterwards; the row is gone from the page
    - another member's connection ID gets 404, and its agent keeps working
    - revoke refused when signed out (401) and from another site (403)
    - a signed-out member signing in lands back on the account page
    - connections with both tokens expired are left off the list
  - Seam 3 covers the same revoke over `MongoStore` (cross-member, a repeated revoke, the other agents untouched) in [connected_agents_mongo_test.go](../../../mcpserver/connected_agents_mongo_test.go), and pruning:
    - a host 25 hours old with no connection is deleted
    - a host 23 hours old is kept
    - hosts with a live connection or a revoked one are kept
- **`scripts/mutate.sh` KILLED** (18, kept in [09-connected-agents-and-revoke.mutations](09-connected-agents-and-revoke.mutations)):
  - list: only the member's, only unrevoked
  - Mongo revoke: matches the member, revoking again still clears the row, sets revoked
  - revoke as the signed-in member, another member's ID gets 404, refused when signed out, refused from another site
  - sign in and come back to the account page
  - the list leaves out dead connections, keeps one that can still refresh, newest first, names from `oauth_clients`, last used shown, times in Pacific
  - prune: after a day, keeps hosts that have connections

  Two of ticket 08's lines (`mongo: rotate only unrevoked`, `mongo: revoke`) matched text this ticket repeated, so they were lengthened. All 25 of ticket 08's are still `KILLED`.
- **Smoke.** `scripts/smoke.sh` now checks that a signed-out `/account` redirects to `/login?next=/account`. It passes against dev.
- **Docs.**
  - The README's "Connecting an agent" describes connected agents and the cleanup.
  - CLAUDE.md names `/account` under Auth and the hourly prune under Background work.
- **Code review.**
  - Standards: no hard violations. Applied: the template comment no longer claims the page has no script at all, and the prune is listed under Background work. Not applied (judgement calls): connection usability as a `Connection` method (also left as is in ticket 08), and a shared toolbar partial, since the duplication predates this ticket.
  - Spec: no blocking gaps. Applied: a test now asserts the 401 `invalid_token` challenge after revoke, and revoking one's own already-revoked connection is idempotent (the reviewer found a stale tab's revoke failed silently). Raised: decisions 1 to 6 below.

**Deploy notes:**

- **Tickets 08 and 09 deploy together** (ticket 08, settled decision 9). With this ticket resolved, 08 is no longer held back.
- **No new collections or indexes, and no `.env` change.** Nothing new can stop the app at startup.
  - The list queries `agent_connections` by `member_id` without an index (open decision 5).
- **New pages.**
  - `GET /account` is signed-in only. A signed-out request gets a 303 to login and shows nothing.
  - `DELETE /account/agents/{id}` refuses signed-out (401), cross-site (403), and other members' connections (404). Every failure fails closed: nothing is revoked, and nothing about another member's connection is revealed.
- **A new background job deletes `oauth_clients` documents** in ops: hosts registered more than a day ago that have no connection. It runs at boot and hourly.
  - A failed run is logged and retried next hour, so it fails safe.
  - It deletes only hosts with no connection, so no connected agent is affected.
- **Navigation.** The member's name in the toolbar now links to `/account` on the dashboard, statistics and odds pages. Owner's manual check: the account page on desktop and in the iOS standalone layout.
- **Rollback.** Redeploy the previous binary. Revoked connections stay revoked (the old binary honours the flag), and the pruned hosts are gone, which is harmless.

**Open decisions:**

1. **Revoke asks first.** `hx-confirm` shows the browser's own confirm dialog ("Revoke Cursor? It stops working right away."). User story 10 says "one click". A confirm prevents a stray tap from cutting off a scheduled morning agent. Drop it for a true one-click revoke if preferred.
2. **Dead connections drop off the list.** A connection is listed while either of its tokens is unexpired. Once both have expired, its agent can't come back without signing in again, so it is hidden rather than shown as expired. Connections from ticket 07, which have no refresh token, disappear an hour after connecting.
3. **A failed revoke leaves the row with no message.** HTMX doesn't swap 4xx or 5xx responses. A repeated revoke of your own connection now succeeds, so only another member's ID (which the page never shows) or a server error leaves the row in place. A 500 could be surfaced with `hx-target-error` or an `HX-Reswap` error banner if wanted.
4. **Pruning and a sign-in in progress.** A host registered just over 24 hours ago, whose member is part-way through consent at that moment, could be deleted, and its token exchange would then fail with "unknown client". The host registers again. Also, a host deleted between the prune's two queries could leave a connection naming a missing host. The list then shows "An unknown agent", and the connection still works. Both are unlikely, and both fail closed.
5. **No index on `agent_connections.member_id`.** The collection holds a few documents per member, so the list's scan is trivial. An index would add a boot step that can stop the app (as tickets 07 and 08's indexes can).
6. **What the page shows.**
   - It is titled "Your account", and the revoke 404 says "isn't connected to your account". GLOSSARY lists "Account" under _Avoid_ for Club Member, but here the word names the page, as the ticket does.
   - Times are absolute Pacific ("Dec 17, 2026, 9:05 AM PT"), not relative ("2 hours ago").
   - The page shows no theme toggle, to avoid more JavaScript. It follows the theme set on the dashboard.
7. **Scope beyond the ticket:**
   - rows sorted newest first
   - "An unknown agent" when a host is missing
   - the smoke check
   - a Seam 3 revoke test
   - the revoke log line
   - the legacy `games.html`, which no handler renders, was left alone
8. **Standards judgement calls not applied:**
   - "can this connection still be used" as a `Connection` method, shared with `token.go`
   - a shared toolbar partial, now that four pages copy it
   - `PruneUnusedClientsEvery` reading `time.Now()` rather than `Options.Now`, since it hangs off the store, not the sign-in server

**Open decisions settled 2026-12-17** (grilling, owner said yes to all):

1. Revoke keeps the browser's confirm dialog. Spec user story 10 now says "one click and a confirm".
2. Connections whose access and refresh tokens have both expired stay hidden. The spec's Auth section says a connection is listed while its agent can still use it.
3. A failed revoke (a server error, or a forged ID) leaves the row with no message. No error banner.
4. Both pruning races are accepted as they are: a host deleted mid-consent registers again, and a connection whose host is gone shows "An unknown agent".
5. No index on `agent_connections.member_id` until the collection grows.
6. The page keeps "Your account", absolute Pacific times, and no theme toggle. GLOSSARY's Club Member entry now says "account page" names a page and is fine.
7. The additions stay: newest first, the "An unknown agent" fallback, the smoke check, the Seam 3 revoke test, the revoke log line.
8. The Standards judgement calls stay as they are. The duplicated toolbar is [ticket 12](12-shared-toolbar-partial.md), `needs-triage`.
