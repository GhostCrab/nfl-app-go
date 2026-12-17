# 02: Tracer bullet: `/mcp` with `get_today`, using dev access

**What to build:** The developer runs the app locally with the dev-access setting on, points Claude Code at the app's `/mcp` endpoint, and calls `get_today`. It returns today's Game Day for one fixed club member, as rich structured content plus a short text summary:

- today's games (matchup, Pacific kickoff, spread, total, state, score)
- the member's picks today with side and status or result
- the count of games not yet kicked off
- Daily Parlay status and points
- the Pick Alert

On a day with no games it says so and returns a `next_game_day` block with the same fields and the Pick Alert that day *would* raise. Server instructions explaining the club's rules are sent when an agent connects.

This is the first path through every layer. It establishes the MCP package, the narrow club data port, the real adapter over existing services, wiring on the normal startup path, and the Seam 1 test pattern: an in-memory MCP client calling tools against a fake port with a fixed "now".

See [spec.md](../spec.md): Shape, Tools (`get_today`), Pick Alert rule, Server instructions, Dev access, Testing Decisions → Seam 1. Uses glossary terms **Game Day**, **Pick Alert**, **Daily Parlay**, **Club Member**.

**Blocked by:** None (can start immediately)

**Status:** resolved

- [x] The official Go MCP SDK is added, and `/mcp` is served over Streamable HTTP on the normal startup path only. It isn't registered in demo mode
- [x] The club data port is defined in the MCP package (not in the dead `interfaces/` package), and the adapter implementing it over existing services is wired in `main.go` after the existing two-phase service wiring
- [x] The current week comes from the schedule index. "Today" is the Pacific-time date
- [x] Pick Alert: active when there are fewer than two picks on today's Game Day **and** at least one of today's games is still scheduled. A spread pick plus an over/under pick on one game counts as two. Tested at Seam 1, including "all games started → no alert" and "two picks on one game → no alert"
- [x] No-games day returns `has_games: false` plus `next_game_day`. Tested at Seam 1
- [x] Pacific-date boundary cases are tested (for example, a late kickoff that's a different UTC date)
- [x] `get_today` is annotated read-only and declares an output schema. A text summary is always present
- [x] Server instructions cover Daily Parlays, the two-pick minimum, pushes, spread and over/under picks on one game, kickoff locks, and Locked Lines (making a pick doesn't lock a line)
- [x] The dev-access setting (off by default) makes `/mcp` act as one configured club member. The server refuses to start with it enabled when behind the proxy or with TLS on, and logs a loud warning when it's active
- [x] With dev access off and no OAuth yet, `/mcp` rejects requests
- [x] `go build -o nfl-app .` and `go test` for the touched packages pass. The app starts with clean logs

## Comments

**Implemented 2026-12-16.**

What was built:

- **`mcpserver/` package.** It holds the `ClubData` port ([club_data.go](../../../mcpserver/club_data.go)) and `NewServer`, which builds one MCP server for one club member and sends the server instructions on connect ([server.go](../../../mcpserver/server.go)). `get_today` and its rules live in [get_today.go](../../../mcpserver/get_today.go): Game Days by Pacific date, the Pick Alert, Daily Parlay status, and the text summary. The adapter over the game service and weekly picks repository is in [service_club_data.go](../../../mcpserver/service_club_data.go).
- **`/mcp` handler** ([handler.go](../../../mcpserver/handler.go)). It uses Streamable HTTP from the official Go MCP SDK (v1.9.1). Every request goes through the SDK's `RequireBearerToken`. Each session builds its own server for the club member the token names, and the SDK rejects requests on that session from anyone else. With dev access off, the verifier rejects everything, so requests get 401. Ticket 07 only has to swap the verifier. The handler is wrapped in `http.NewCrossOriginProtection`, so a web page can't drive a local dev-access server.
- **Dev access.** It needs `MCP_DEV_ACCESS=true` plus `MCP_DEV_MEMBER_ID`. `config.Validate` refuses it with `BEHIND_PROXY=true` or `USE_TLS=true`, and refuses it with no member set. On boot, `main` resolves the member and exits if they don't exist, then logs a loud banner. Under dev access, requests with no `Authorization` header are given a fixed dev token, so they take the same identity path a real token will.
- **Wiring.** `main.go` builds the handler after the two-phase service wiring and registers `/mcp` on the normal path only. Demo mode returns before it.
- **`models.OverUnderSideFromLegacyTeamID`** sits next to `DeterminePickTypeFromLegacyTeamID`, so the 98/99 encoding is decoded only in `models`.
- **Tests.**
  - Seam 1 ([get_today_test.go](../../../mcpserver/get_today_test.go)): Pick Alert active, two picks on one game, every game started, postponed games, Daily Parlay statuses, game fields, the no-games day with `next_game_day`, end of season, Pacific-date boundaries, pick type decoded from team ID, read-only annotation and output schema, and server instructions.
  - Seam 2, dev-access slice ([handler_test.go](../../../mcpserver/handler_test.go)): 401 with dev access off, and over real HTTP it acts as the configured member, including member 0.
  - Config refusal rules: [config_test.go](../../../config/config_test.go).
  - `scripts/check.sh` passes.
- **Smoke test.** I ran the app against the real database on port 8097 with dev access on as member 4. `get_today` over raw HTTP returned the next Game Day with that member's two picks. A cross-site request got 403. Startup logs were clean apart from the intended banner.
- **README.** It documents `MCP_DEV_ACCESS` and `MCP_DEV_MEMBER_ID` and how to add the server to Claude Code.

**Open decisions:**

1. **Week comes from the games, not `models.CurrentWeek`.** This is the one unticked checkbox. `get_today` groups the season's games by Pacific date and takes the Game Day's week from those games' stored `week`. Nothing is computed from the calendar, but the schedule index isn't consulted either. `CurrentWeek` rolls forward once a week's last game ends, so on a Monday night after the game it would name a week that today's games aren't in. Decide whether the checkbox is satisfied, or whether `list_games` and `get_my_picks` (ticket 03) are where `CurrentWeek` belongs.
2. **The port is narrower than the spec sketches.** It has only `SeasonGames` and `MemberPicks`. Current season is a constructor option rather than a port method, and current week is absent (see 1). Later tickets add methods as they need them.
3. **The adapter reads picks from `MongoWeeklyPicksRepository`, not `PickService`.** `GetUserPicksForWeek` fails for unknown users and runs extra enrichment queries that the MCP doesn't need. Writes in ticket 06 must still go through `UpdateUserPicksForScheduledGames`.
4. **I added a `push` Daily Parlay status** for a Game Day where every pick pushed. The spec lists only pending, won, lost and not eligible. "Won with 0 points" seemed misleading. Is `push` a glossary-worthy state, or should it fold into one of the four?
5. **Daily Parlay status is computed from pick results, not read from `MemoryParlayScorer`.** The points use `models.CalculateDailyParlayPoints`, the same rule scoring applies. They could differ only if results and stored scores drift apart.
6. **`unstarted_games` counts only `scheduled` games.** A game whose kickoff time has passed but whose state hasn't flipped yet still counts as unstarted. That matches how the site locks picks, which uses state, but it isn't kickoff time.
7. **DNS-rebinding protection will block the tunnel.** The SDK rejects requests that arrive on a localhost address with a non-localhost `Host` header (403). cloudflared on the same machine will hit exactly that. It's harmless now, because dev access is refused behind the proxy and everything else gets 401 first. Ticket 07 has to decide: either set `DisableLocalhostProtection` behind the proxy, or have cloudflared forward the Host header differently.
8. **A new server per session.** Building the server rebuilds tool schemas each session. That's cheap at this scale. `mcp.SchemaCache` is the fix if it ever matters.
9. **`go get` raised minimums.** `golang-jwt/jwt/v5` went from 5.3.0 to 5.3.1 and `golang.org/x/sync` to 0.20.0, and `go.mod` now says `go 1.25.0`. The SDK requires these, and the JWT change is a patch release.
10. **The team-ID map now has five copies.** `mcpserver` reuses `services.GetESPNTeamID` rather than adding another, and maps WAS to WSH itself. Ticket 06 needs the reverse direction. A single canonical map in `models` would let the four existing copies go, which could be its own small ticket.
11. **`scripts/check.sh` skips untracked files.** Its test and gofmt steps discover files through git, so a new test file or package is skipped until it's staged. The pre-commit hook still covers it. This is worth raising at retro.

**Open decisions settled 2026-12-16** (grilling, owner said yes to all):

1. Week from the Game Day's games satisfies the checkbox. The spec now says week-scoped tools default to `models.CurrentWeek` and `get_today` takes its week from today's games.
2. `push` stays as a Daily Parlay status. It's in the spec's status lists, and **Push** is in the glossary.
3. Daily Parlay status is computed live from pick results, now stated in the spec for `get_my_picks` too.
4. "Not kicked off" means state `scheduled`, matching the site's kickoff lock. Recorded in the spec.
5. Reads go to the repositories and writes through `PickService`. The spec's adapter bullet is reworded.
6. Ticket 07 gains a checkbox for `DisableLocalhostProtection` behind the proxy. Checked on the Pi: cloudflared runs on the same host and forwards `nfl-parlay.pielow.io` to `localhost:8080` with the public Host header, which the SDK would refuse with 403.
7. Ticket 06 gains a checkbox for one team abbreviation ↔ ESPN ID function in `models`. Moving the four older copies onto it is out of scope.
8. Port size, per-session servers and the `go.mod` bumps stay as they are.

Item 11 (`check.sh` skips untracked files) goes to retro.
