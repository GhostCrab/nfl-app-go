# MCP server for club members' agents

Status: ready-for-agent

Vocabulary: [GLOSSARY.md](../../GLOSSARY.md). Architecture decision: [ADR 0001](../../docs/adr/0001-mcp-served-from-the-app-with-its-own-oauth.md).

## Problem Statement

Club members increasingly run AI agents that assemble their day: a morning outlook sheet with their schedule, reminders and tasks. Today those agents know nothing about the Parlay Club. A club member has to open the site to learn whether there are games today, which picks they have in, when the first kickoff is, and whether they are about to miss a Daily Parlay because they have fewer than two picks. The only nudge is the pick-reminder email, which arrives on its own schedule, in a separate inbox, and can't be folded into anything else. And when the agent *could* act ("you still need a pick, here are today's games"), the club member still has to go to the site to make the pick themselves.

## Solution

The app exposes a remote MCP server that any MCP-capable agent can connect to: Claude.ai and its apps, ChatGPT, Gemini CLI, Cursor, and others. A club member connects their agent once, signs in with their normal club email and password, and approves access. From then on the agent can ask what's happening today, list games and lines, check the member's picks and the club standings, see other members' picks exactly when the website would show them, and make or change picks on the member's behalf on any game that hasn't kicked off. Every answer comes back as rich structured data plus a short readable summary, so each agent decides how to present it. A morning outlook agent calls one tool and can write "3 picks today, first kickoff 10:00 AM PT" or "Pick Alert: you have 1 pick today and 4 games haven't started." Club members can see and revoke their connected agents from the site at any time.

## User Stories

### Connecting

1. As a club member, I want to add the Parlay Club to my agent by pasting a single URL, so that I don't need to edit config files or handle API keys.
2. As a club member, I want my agent to send me to the normal club sign-in page, so that I use the email and password I already have.
3. As a club member, I want a consent screen that names the agent and says it will be able to view my picks and make picks for me, so that I know what I'm granting.
4. As a club member, I want to decline on the consent screen, so that an agent I didn't mean to connect gets nothing.
5. As a club member, I want my agent to stay connected without signing in again every day, so that a scheduled morning agent keeps working unattended.
6. As a club member who is already signed in to the site, I want connecting an agent to skip straight to the consent screen, so that connecting is quick.
7. As a club member, I want to connect more than one agent (say, Claude on my phone and an editor agent), so that each tool I use can reach the club.
8. As a club member using any MCP-capable agent, not only Claude, I want the connection to work the same way, so that I'm not locked into one AI vendor.

### Managing connections

9. As a club member, I want a "Connected agents" list on my account page, showing each agent's name, when I connected it, and when it was last used, so that I know what has access.
10. As a club member, I want to revoke any connected agent with one click and a confirm, so that a lost device or leaked token stops working immediately.
11. As a club member, I want revoking an agent to leave my browser session signed in, so that cleaning up agents doesn't disrupt my use of the site.
12. As a club member, I want a revoked agent's next call to fail with a clear "not authorized" response, so that the agent can tell me to reconnect.
13. As a club member, I want changing my password not to silently leave agents connected without my knowing, so that I can see and revoke them in the same list.

### Today

14. As a club member's morning agent, I want one call that describes today's Game Day, so that I can write a single line or section in the member's outlook.
15. As a club member, I want today's summary to list each of today's games with matchup, kickoff time in Pacific time, spread, total, and game status, so that my agent can tell me when to pay attention.
16. As a club member, I want today's summary to list my picks for today with the side I took and each pick's status or result, so that I know what I'm riding on.
17. As a club member, I want today's summary to say how many of today's games haven't kicked off yet, so that I know whether there's still time to act.
18. As a club member, I want a Pick Alert in today's summary when I have fewer than two picks today and at least one of today's games hasn't kicked off, so that I can still save my Daily Parlay.
19. As a club member, I want no Pick Alert when every game today has already kicked off, so that I'm not nagged about something I can't fix.
20. As a club member, I want two picks on a single game (a spread pick and an over/under pick) to count as satisfying the Pick Alert, so that a one-game day still lets me build a Daily Parlay.
21. As a club member, I want today's summary to show my Daily Parlay status for today (pending, won with N points, lost, pushed, or not eligible), so that my agent can report how the day is going.
22. As a club member, I want today's summary on a day with no games to say so and describe the next Game Day (date, first kickoff, games, my picks on it, and whether it would raise a Pick Alert), so that a Tuesday outlook can still say "Thursday: 1 game, 5:15 PM PT, you have 0 picks."
23. As a club member, I want "today" to mean today's Pacific-time date, so that it matches how Game Days are scored.
24. As a club member's agent, I want a short human-readable summary alongside the structured data, so that simple agents can relay it verbatim.

### Games and lines

25. As a club member's agent, I want to list the games for a given week, defaulting to the current week, so that I can show what's coming up.
26. As a club member, I want each listed game to include teams, kickoff, spread, total, state, and score when live or final, so that my agent can reason about it.
27. As a club member, I want each week to report whether its lines are locked and when they lock, so that my agent knows the spread it sees may still move.
28. As a club member's agent, I want to be told that making a pick does not lock a line and that every pick is graded against the week's Locked Line, so that I don't tell the member a pick is "at −3.5" when it isn't.
29. As a club member, I want any week of the current season to be listable, so that my agent can look ahead.

### My picks

30. As a club member, I want my agent to list my picks for a week, defaulting to the current week, grouped by Game Day, so that I can see each Daily Parlay.
31. As a club member, I want each pick to show the game, whether it's a spread pick or an over/under pick, the side, and its result, so that I know where I stand.
32. As a club member, I want each Game Day in my picks to show its Daily Parlay status and points, so that I can see how my week is scoring.

### Other members' picks and standings

33. As a club member, I want my agent to see other club members' picks only when the website would show them to me, so that the agent never gives me an unfair peek.
34. As a club member, I want a pick that's hidden on the site to stay absent from my agent's results, so that the rules are the same everywhere.
35. As a club member, I want my agent to fetch the club standings for the current season, so that it can tell me where I rank.

### Making picks

36. As a club member, I want my agent to make a spread pick on a game, so that I can pick without opening the site.
37. As a club member, I want my agent to make an over/under pick on a game, so that I can pick totals too.
38. As a club member, I want a game to hold at most one spread pick and one over/under pick from me, so that the agent can't create contradictory picks.
39. As a club member, I want asking for the other side of an existing pick to switch it, so that changing my mind works the same as toggling on the site.
40. As a club member, I want the agent told what changed ("Changed DET @ KC spread pick from DET to KC"), with the previous and new pick, so that it can confirm the change to me accurately.
41. As a club member's agent, I want repeating the same pick request to report "unchanged" rather than fail, so that retries are safe.
42. As a club member, I want my agent to remove a pick from a game that hasn't kicked off, so that I can back out.
43. As a club member, I want picks on games that have already kicked off to be refused with a clear reason, so that locked picks behave exactly as on the site.
44. As a club member, I want my agent to be able to pick any unstarted game this season, however far ahead, so that it matches what the site allows.
45. As a club member, I want my other picks, especially locked ones, untouched when my agent makes or removes one pick, so that a single change can't wipe my week.
46. As a club member, I want a pick made by my agent to appear on everyone's open dashboards immediately, just like a pick made on the site, so that the club sees one consistent state.
47. As a club member, I want agent-made picks scored identically to site-made picks, so that how I picked never matters for scoring.
48. As a club member, I want my agent's response to a pick to mention whether that week's lines are locked yet, so that I know the line may still move.
49. As a club member, I want my agent host to be able to ask me before it makes or removes a pick, so that nothing changes without my say-so if I prefer that.

### Club owner and operations

50. As the club owner, I want every pick to record whether it was made on the site or by an agent, without that being displayed anywhere, so that we have a record if a dispute ever comes up.
51. As the club owner, I want agents to act only as the member who signed in, with no admin or act-as-another-member ability, so that an agent mistake can only affect its own member.
52. As the club owner, I want the MCP endpoint absent in demo mode, so that nothing half-works without a database.
53. As the club owner, I want agent tokens stored hashed and kept separate from browser sessions, so that a database leak doesn't hand out working agent credentials.
54. As the club owner, I want the MCP endpoint reachable through the existing public hostname and tunnel, so that I don't need new infrastructure.
55. As the club owner, I want agents told the club's rules when they connect (Daily Parlays, two-pick minimum, spread and over/under picks, kickoff locks, Locked Lines), so that agents make sensible picks without each member explaining the rules.

### Developer

56. As the developer, I want a dev-only switch that lets a local MCP client act as a fixed club member without OAuth, off by default and refused outside local development, so that I can try the tools in Claude Code before sign-in exists.
57. As the developer, I want the tool behaviour testable without any database, so that the rules are fast to test and run anywhere.
58. As the developer, I want a persistent local test Mongo that can never be the ops database, so that I can test the real data path safely.59. As the developer, I want database-backed tests to skip cleanly with a clear message when no test Mongo is available, so that the normal test command still works on a machine without Docker running.
60. As the club owner, I want tests never to call the NFL data source, so that running the test suite puts no load on ESPN's endpoints.

## Implementation Decisions

### Shape

- A remote MCP server is served by the existing Go server at `/mcp` over the Streamable HTTP transport, built on the official Go MCP SDK (new dependency). It is registered only on the normal (Mongo-connected) startup path, never in demo mode.
- New package for MCP. It owns tool definitions, input/output schemas, the server instructions text, and the feature's rules. It depends on **one narrow interface** (the "club data" port) rather than on concrete services, and the rules live in this package or in `models`, not in `PickService`. That follows the guidance to keep new logic out of the god object.
- The club data port offers roughly: current season and current week; all games for the season; a member's weekly picks; replace a member's picks for unstarted games in a week (with a `source`); each club member's points per week from the in-memory parlay scorer; and every club member's picks for a week as `services.ClubPicks` returns them for a given viewer (the viewer's own picks included, as on the site; `get_club_picks` drops them). One adapter implements it over the existing services and repositories and is wired in `main.go` after `services.NewPickServices`. Reads go straight to the repositories and the database game service (`PickService.GetUserPicksForWeek` fails for unknown members and fills display fields the MCP doesn't use). Scores come from `MemoryParlayScorer`, never a per-call scoring query; only member names are read from the members collection. Writes go through `PickService`, and other members' picks come from `services.ClubPicks`, always for the agent's member and never in Admin Mode. Both are `main`'s instances, so the MCP uses the site's Reveal Time clock and in-memory scores. The port grows one method at a time as each ticket needs it.
- Weeks never come from calendar arithmetic. Week-scoped tools (`list_games`, `get_my_picks`, `get_club_picks`) default to `models.CurrentWeek`. `get_today` keys off today's Pacific date and takes the week from that Game Day's games, because `CurrentWeek` rolls forward once a week's last game ends and would name the wrong week on, say, a Monday night after the game. Game Days are Pacific-time dates, using the same grouping as Daily Parlay scoring.
- Daily Parlay status and points are computed live from each pick's result with the same rule scoring uses (`models.CalculateDailyParlayPoints`), not read from stored scores, so a Game Day can show `pending` mid-slate. Statuses: `not_eligible` (fewer than two picks), `pending`, `won` (points = winning picks), `lost`, and `push` (every pick pushed or void, 0 points). A pick on a postponed or cancelled game is `void` and scores like a push.
- A game counts as not kicked off while its state is `scheduled`, the same rule the site's kickoff lock uses, so a Pick Alert never urges a pick the site would refuse.

### Writes go through the existing path

- `set_pick` and `remove_pick` read the member's week, compute the new pick set, and write it through the existing "replace picks for scheduled games" service method. That method already preserves picks on started games. Its write goes through the change-stream watcher, so SSE fan-out to open dashboards and scoring work without new broadcast code.
- Kickoff lock: a pick can be set or removed only while its game is still scheduled. Otherwise it fails with a clear reason.
- Each game holds at most one spread pick and one over/under pick per member. `set_pick` on an existing pick of the same type switches it. The legacy team-ID encoding (98/99 for under/over) stays the storage format and is decoded only in the existing helper.

### Schema changes

- **Pick gains `source`** (`web` | `agent`). The site's submission path sets `web`, and the MCP path sets `agent`. A pick re-submitted unchanged (same game, same side) keeps its stored source, because the site re-submits every unstarted pick on each save, so `source` records who made that exact pick. Existing picks without the field are treated as `web`. The field is stored only and never rendered or returned to other members.
- **New collection for OAuth clients** (dynamically registered agent hosts: client ID, name, redirect URIs, created time).
- **New collection for agent connections / grants**: member, client, hashed access token, hashed refresh token, issued time, expiry, last-used time, revoked flag. Raw tokens are never stored.

### Tools (API contract)

Every tool returns structured content with a declared output schema, deliberately rich, plus a one- or two-sentence text summary. Read tools are annotated read-only. `set_pick` and `remove_pick` are annotated as non-read-only and destructive (switching or removing a pick discards the previous one, so a host may ask the member first), and `set_pick` as idempotent.

- **`get_today`**: today's Pacific date and Game Day. Each game: matchup, kickoff (Pacific), spread, total, state, score. The member's picks today with side and status/result. The count of unstarted games. Daily Parlay status (see above) and points. Pick Alert (`active`, `picks_made`, `picks_needed`, `unstarted_games`). The Game Day's week's `line_locked` and `line_locks_at`, as `list_games` reports them. On a day with no games: `has_games: false` plus a `next_game_day` block with the same Game Day fields and the Pick Alert that block *would* raise.
- **`list_games(week?)`**: the week's games (default current week), with per-week `line_locked` and `line_locks_at`.
- **`get_my_picks(week?)`**: the member's picks grouped by Game Day, each with Daily Parlay status (same statuses as `get_today`) and points, plus the week's `points` total. Every Game Day of the week appears, including days without picks (`not_eligible`), so an agent can see where picks are missing.
- **`get_club_picks(week?)`**: other members' picks for the week, exactly as this member's dashboard shows them (`services.ClubPicks`), grouped by Game Day, with a total `hidden_picks` count per member. Members are named, never identified by ID, and listed only if they have a visible or hidden pick that week. There is no Daily Parlay status for other members: Monday and Wednesday picks reveal at each kickoff, so a Game Day can be partly visible, and a status computed from the visible picks could mislead. This tool follows from the decision that agents see what the member sees on the site; it was not in the original tool list.
- **`get_standings`**: club scores for the current season. Every club member, by name, with rank (ties share a rank), season points, the current week's points and points week by week, counted through `models.CurrentWeek` as the site caps them.
- **`set_pick(game_id, pick_type: spread|over_under, side: team abbreviation | over | under)`**: returns `action: created|changed|unchanged|refused`, `previous`, `current`, plus the week's line lock status. The summary names the side but never a spread or total, so an agent can't present a pick as locked at the number it saw.
- **`remove_pick(game_id, pick_type)`**: returns `action: removed|not_found|refused` and the removed pick.
- **Refusals and errors in the write tools.** A pick on a game that has kicked off, including one that kicks off before the write lands, is a normal result with `action: refused` and a `reason`, so the reason reaches the agent in both structured and text output. An unknown game, a game outside the current season, an invalid side or an unknown pick type is a tool error.
- All tools operate on the current season only. A week is in the season when the schedule has games for it (regular season only, since the ESPN fetch is). A week outside it, or an unknown game, is a clear error.

### Pick Alert rule

- Active when the member has fewer than two picks on today's Game Day **and** at least one of today's games is still scheduled. A spread pick and an over/under pick on the same game count as two.
- This rule applies to the MCP only. The existing reminder email keeps its current rule.

### Server instructions

- Sent on connect: Daily Parlays per Pacific Game Day; at least two picks per Game Day; pushes count toward the minimum but don't score; any loss or pending pick zeroes the day; a game can carry a spread pick and an over/under pick; picks lock at kickoff; picks are graded against the week's Locked Line, which locks Wednesday 10 PM PT before the week's first game (Tuesday 11:59 PM PT when the week opens on a Wednesday); making a pick does not lock a line. Tool descriptions repeat the rules that apply to each tool.

### Auth (OAuth 2.1 per the MCP authorization spec)

- The app is both the protected resource and the authorization server. It publishes protected-resource metadata and authorization-server metadata at the standard well-known locations, and `/mcp` answers unauthenticated requests with 401 and a `WWW-Authenticate` header pointing at the resource metadata.
- Supports dynamic client registration, authorization code with PKCE (S256 required), refresh-token rotation, and resource-indicator audience binding to the `/mcp` resource.
- `/authorize` reuses the existing login page when the member isn't signed in, then shows a server-rendered consent screen naming the client, with a single grant: view picks and make picks.
- Access tokens are opaque, short-lived (about an hour) and checked against the store on each request, so revocation is immediate. Refresh tokens are long-lived and rotated on use. Both are stored hashed. They are separate from the `auth_token` cookie, so revoking never signs a member out of the site.
- Settled in ticket 07:
  - The endpoints are `/authorize`, `/token` and `/register`, and the only scope is `picks`.
  - Every agent host registers as a public client (no secret, PKCE is the proof).
  - Loopback redirect URIs match on any port (RFC 8252), and redirect schemes go through a denylist, so app schemes like `cursor://` work.
  - The issuer, resource and challenge URLs come from the request's Host, with https only behind the proxy (`X-Forwarded-Proto`).
  - Only the path-specific protected-resource metadata is served.
  - The session cookie stays `SameSite=Strict`, and `/authorize` bounces through a same-site page to reach it ([ADR 0002](../../docs/adr/0002-strict-session-cookie-with-same-site-bounce-for-agent-sign-in.md)).
- Settled in ticket 08:
  - Refresh tokens are always issued, and `offline_access` isn't advertised. A refresh needs a matching `client_id`. `resource` is optional, and `scope` is ignored.
  - A refresh token lasts `MCP_REFRESH_TOKEN_DAYS` (whole days, at least 1, default 90), and each refresh starts a new window. There is no absolute cap: revoking is the cap.
  - A reused refresh token is rejected but doesn't revoke the connection ([ADR 0003](../../docs/adr/0003-refresh-token-reuse-is-rejected-not-revoked.md)). A replayed authorization code does revoke the connection it made. A spent code is remembered only for its five minutes, and expiry is checked first.
  - "Last used" is written on every accepted `/mcp` request, unthrottled.
  - Tickets 08 and 09 deploy together, so that agent access never outlives the hour without a Revoke button on the site.
- "Connected agents" on an account page: server-rendered list (client name, connected at, last used) with an HTMX revoke action. No custom JavaScript.
- Settled in ticket 09:
  - The account page is `/account`, linked from the member's name in the signed-in navigation.
  - A connection is listed while its agent can still use it: until both its access and refresh tokens have expired.
  - Revoke asks the browser's own confirm first, then removes the row. It matches the member as well as the connection, and revoking your own already-revoked connection succeeds.
  - Agent hosts registered more than a day ago that never got a connection are deleted hourly.
- Every tool resolves the acting member from the token and only that member.

### Dev access

- A dev-only setting (off by default) makes `/mcp` act as one fixed club member without OAuth, for local testing from Claude Code before OAuth exists. The server refuses to start with it enabled when behind the proxy or with TLS on, and logs a loud warning when it's active.

### Test harness for Mongo

- Database-backed tests connect to the local test Mongo's fixed address, which a dedicated test-only environment variable can override. If it's unreachable, they **skip** with a message saying how to start one. (Changed at the ticket 04 retro: an unset variable used to mean skip, which let a direct `go test` run skip silently.) They never read the app's normal database settings.
- Safety rails: each test creates a uniquely named throwaway database (with a fixed test prefix) and drops it afterwards. The harness refuses to run if the target database name equals the app's configured database name or lacks the test prefix.
- **No external data sources, ever.** Tests never run app startup, the data loader, the background updaters, or the ESPN client. Every database-backed test seeds its own small set of hand-built games and picks (a few documents), so it controls game states, kickoff times and "now" exactly, and makes zero network calls. A test that needs ESPN-shaped data uses a fixture in code, not a live fetch.
- **The test Mongo is persistent; the per-test databases are not.** A documented one-liner (Docker) starts a single-node replica-set Mongo once, with a named volume, and it's left running between test runs. A replica set lets change-stream behaviour be exercised too. Only the per-test databases inside it are created and dropped.

## Testing Decisions

- **What makes a good test here:** assert on what an agent or a club member observes (tool results, HTTP responses, stored picks), never on internal calls or intermediate structs. Tests should survive a refactor of the MCP package's internals.
- The seams are defined in [CODING_STANDARDS.md](../../CODING_STANDARDS.md) under "Tests". The bullets below list what each covers for this feature.
- **Seam 1, the MCP protocol boundary (primary).** Tests connect to the MCP server through the SDK's in-memory client transport, exactly as an agent would, with a fake club data port seeded with games, picks and a fixed "now". This covers every rule:
  - the Pick Alert (including "no alert when nothing is left to start" and "two picks on one game satisfy it")
  - the no-games day with `next_game_day`
  - Pacific-date boundaries
  - created/changed/unchanged/removed outcomes
  - kickoff lock refusals
  - one spread and one over/under pick per game
  - line lock status
  - writes carrying `source: agent`
  - `get_club_picks` returning only what the port lets the member see
  - unknown game / out-of-season errors
  - read-only and write annotations
- **Seam 2, the HTTP auth boundary.** `httptest` against the real router and handlers with faked token/client/user stores: metadata documents; 401 + `WWW-Authenticate` on `/mcp`; dynamic registration; authorize → login redirect → consent → code; PKCE verification (wrong verifier rejected); token exchange and refresh rotation (an old refresh token is rejected after use); revoked and expired tokens rejected; revoke via the account page; the browser cookie surviving a revoke; the dev-access refusal rules.
- **Seam 3, the Mongo adapter against the test harness.** The real adapter over real services and repositories against a throwaway database: `source` persisted on agent picks and defaulted to `web` on legacy documents; set/remove preserving picks on started games and leaving the rest of the week intact; hashed token storage (no raw token in the collection).
- **Not automated:** `main.go` wiring, and end-to-end behaviour with a real agent host. The owner verifies those by running the app.
- **Prior art:** [models/schedule_test.go](../../models/schedule_test.go) and [models/locked_line_test.go](../../models/locked_line_test.go), table-driven tests with fixed times in Pacific time. Follow their style for time-sensitive cases. There is no prior art for the in-memory MCP client, `httptest`, or the Mongo harness. The first ticket of each seam establishes the pattern.

## Out of Scope

- Push notifications from the MCP server. Agents poll, and the reminder email remains the push channel.
- Changing the reminder email's rule.
- A read-only scope or a scope picker on consent.
- Admin tools or acting as another club member.
- Past seasons or legacy (three-category) scoring.
- Displaying pick `source` anywhere.
- MCP resources and prompts. Tools and server instructions only.
- Rate limiting beyond what the tunnel provides.

## Further Notes

- The MCP depends on the tunnel's public HTTPS hostname. Agent hosts like claude.ai connect from the internet, not the LAN.
- Define the club data port in the MCP package, where it is consumed. (The dead `interfaces/` package this note once warned against extending was deleted in codebase-cleanup ticket 02.)
- Season rollover: no new hardcoded season arrays. The MCP uses the configured current season.
- Suggested build order: (1) `/mcp` with `get_today` behind dev access, plus the Seam 1 pattern; (2) the remaining read tools; (3) the Mongo harness and adapter; (4) `set_pick` / `remove_pick` with `source`; (5) OAuth and the connected-agents page; (6) remove the reliance on dev access for production. `/to-tickets` decides the final slicing.
