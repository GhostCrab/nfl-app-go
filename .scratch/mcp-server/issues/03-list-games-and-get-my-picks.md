# 03: `list_games` and `get_my_picks`

**What to build:** An agent can call two more tools:

- `list_games(week?)` lists the games for any week of the current season, defaulting to the current week. Each game has teams, Pacific kickoff, spread, total, state, and score when live or final. The response includes that week's `line_locked` and `lines_lock_at`.
- `get_my_picks(week?)` returns the club member's picks for a week, grouped by Game Day. Each pick shows game, spread or over/under, side, and result. Each Game Day shows Daily Parlay status and points.

Both return structured content plus a text summary.

See [spec.md](../spec.md): Tools (`list_games`, `get_my_picks`). Uses glossary terms **Locked Line**, **Game Day**, **Daily Parlay**, **Spread Pick**, **Over/Under Pick**.

**Blocked by:** 01 (Locked Line time as a domain rule), 02 (Tracer bullet)

**Status:** ready-for-agent

- [ ] `list_games` defaults to the current week via the schedule index and accepts any week in the current season
- [ ] Line lock status and lock time come from the ticket-01 domain function (`models.IsLineLocked` / `models.LockedLineTime`, which take the season's `[]models.Game`). Tested before and after the lock time
- [ ] `get_my_picks` groups picks by Pacific Game Day, with Daily Parlay status and points per day, using the existing daily parlay scoring rules
- [ ] A week outside the current season returns a clear error
- [ ] Both tools are annotated read-only, declare output schemas, and always include a text summary
- [ ] Seam 1 tests cover defaults, explicit weeks, line lock status, grouping, and the out-of-range error
- [ ] Any new `ClubData` read method gets a Seam 3 test over the `database/mongotest` harness (pattern: `mcpserver/service_club_data_test.go`)
