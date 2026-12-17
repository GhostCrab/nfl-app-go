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

**Status:** ready-for-agent

- [ ] The official Go MCP SDK is added, and `/mcp` is served over Streamable HTTP on the normal startup path only. It isn't registered in demo mode
- [ ] The club data port is defined in the MCP package (not in the dead `interfaces/` package), and the adapter implementing it over existing services is wired in `main.go` after the existing two-phase service wiring
- [ ] The current week comes from the schedule index. "Today" is the Pacific-time date
- [ ] Pick Alert: active when there are fewer than two picks on today's Game Day **and** at least one of today's games is still scheduled. A spread pick plus an over/under pick on one game counts as two. Tested at Seam 1, including "all games started → no alert" and "two picks on one game → no alert"
- [ ] No-games day returns `has_games: false` plus `next_game_day`. Tested at Seam 1
- [ ] Pacific-date boundary cases are tested (for example, a late kickoff that's a different UTC date)
- [ ] `get_today` is annotated read-only and declares an output schema. A text summary is always present
- [ ] Server instructions cover Daily Parlays, the two-pick minimum, pushes, spread and over/under picks on one game, kickoff locks, and Locked Lines (making a pick doesn't lock a line)
- [ ] The dev-access setting (off by default) makes `/mcp` act as one configured club member. The server refuses to start with it enabled when behind the proxy or with TLS on, and logs a loud warning when it's active
- [ ] With dev access off and no OAuth yet, `/mcp` rejects requests
- [ ] `go build -o nfl-app .` and `go test` for the touched packages pass. The app starts with clean logs
