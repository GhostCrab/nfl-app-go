# 03: `list_games` and `get_my_picks`

**What to build:** An agent can call two more tools:

- `list_games(week?)` lists the games for any week of the current season, defaulting to the current week. Each game has teams, Pacific kickoff, spread, total, state, and score when live or final. The response includes that week's `line_locked` and `lines_lock_at`.
- `get_my_picks(week?)` returns the club member's picks for a week, grouped by Game Day. Each pick shows game, spread or over/under, side, and result. Each Game Day shows Daily Parlay status and points.

Both return structured content plus a text summary.

See [spec.md](../spec.md): Tools (`list_games`, `get_my_picks`). Uses glossary terms **Locked Line**, **Game Day**, **Daily Parlay**, **Spread Pick**, **Over/Under Pick**.

**Blocked by:** 01 (Locked Line time as a domain rule), 02 (Tracer bullet)

**Status:** resolved

- [x] `list_games` defaults to the current week via the schedule index and accepts any week in the current season
- [x] Line lock status and lock time come from the ticket-01 domain function (`models.IsLineLocked` / `models.LockedLineTime`, which take the season's `[]models.Game`). Tested before and after the lock time
- [x] `get_my_picks` groups picks by Pacific Game Day, with Daily Parlay status and points per day, using the existing daily parlay scoring rules
- [x] A week outside the current season returns a clear error
- [x] Both tools are annotated read-only, declare output schemas, and always include a text summary
- [x] Seam 1 tests cover defaults, explicit weeks, line lock status, grouping, and the out-of-range error
- [x] Any new `ClubData` read method gets a Seam 3 test over the `database/mongotest` harness (pattern: `mcpserver/service_club_data_test.go`)

## Comments

**Implemented 2026-12-16.**

What was built:

- **`list_games(week?)`** ([list_games.go](../../../mcpserver/list_games.go)). Returns the week's games in kickoff order, with the same game shape as `get_today`, plus `season`, `week`, `line_locked` and `lines_lock_at`. The lock fields come from `models.LockedLineTime` and `models.IsLineLocked` over the season's games. The text summary gives the game count, the first kickoff and when lines lock or locked. The description repeats the Locked Line and kickoff rules.
- **`get_my_picks(week?)`** ([get_my_picks.go](../../../mcpserver/get_my_picks.go)). Returns the club member's picks grouped by Pacific Game Day. Each day has `date`, `first_kickoff`, `picks` (game, type, side, result, game state) and `daily_parlay` (the same statuses and rule as `get_today`). There is also a week `points` total. The summary gives one line per Game Day.
- **Shared week helpers** ([weeks.go](../../../mcpserver/weeks.go)). `resolveWeek` defaults to `models.CurrentWeek` (the schedule index) and refuses any week, requested or defaulted, that has no games in the current season. The refusal names the season's week range. `toPicks` and `picksOn` in `get_today.go` now serve both Game Day builders.
- **Tests, Seam 1** ([week_tools_test.go](../../../mcpserver/week_tools_test.go)):
  - the default week, including the roll forward after a week's last game
  - explicit past and future weeks
  - line lock a minute either side of the lock, and a later week still open
  - Game Day grouping with won, lost and not_eligible days
  - other members' picks and other weeks' picks excluded
  - an explicit week, and a week with no picks
  - weeks 15, 25 and -1 refused by both tools
  - a defaulted week with no games refused
  - read-only annotations, output schemas, an optional `week` input and non-empty summaries

  No new `ClubData` method was needed, so there is no new Seam 3 test.
- **Fixture fix.** `larTeamID` in `service_club_data_test.go` was 26, which is SEA. It is now 14. The Seam 3 tests only round-trip the ID, so they were unaffected.
- **Smoke.** `scripts/smoke.sh` now calls `get_today`, `list_games` and `get_my_picks` and fails if any returns nothing. Against dev it showed week 15: 16 games, lines locking Wed Dec 16 at 10:00 PM PT, and member 4 with 8 picks pending across 4 Game Days. The README's MCP section names the new tools.
- `scripts/check.sh` passes, with the database tests running.
- Code review: Standards found no hard violations, and Spec found no blocking gaps. I applied the duplication, string re-parsing and helper-placement smells and the silent empty `lines_lock_at` edge before committing.

**Open decisions:**

1. **Seam 1 tests write the global schedule index.** `CurrentWeek` reads a process-global index, so the shared `connect` helper calls `models.RegisterSchedule` with the fake's games. That's safe while no test calls `t.Parallel`, and it would race if one did. The alternative is a pure `models.CurrentWeek`-style function over a `[]models.Game`, the way ticket 01 made `LockedLineTime` take games. The tools would then compute the current week from the games they just loaded, and the global would be gone from this path. CODING_STANDARDS currently names `models.CurrentWeek` as the source.
2. **"Any week in the current season" means any week with games in the loaded schedule.** The ESPN fetch is regular season only (`seasontype=2`), so in practice that's weeks 1–18 and playoff weeks are refused. The error says "which has games in weeks X-Y", which assumes the weeks are contiguous.
3. **A defaulted week with no games is an error, not an empty answer.** The index is built at boot and refreshed by the background updater. If it names a week that the fresh games don't contain, the tools refuse rather than return an empty `lines_lock_at`. This comes from the review.
4. **`get_my_picks` lists every Game Day in the week, including days with no picks** (status `not_eligible`), so an agent can see where picks are missing. I also added a week `points` total and a per-day `first_kickoff`, which the ticket didn't ask for. There's no per-day Pick Alert; that stays in `get_today`.
5. **`week: 0` means the current week**, the same as omitting it. The input is a plain `int` so the schema stays a simple optional integer. A negative week is refused.
6. **`line_locked` beside `lines_lock_at`.** The reviewer flagged the singular/plural mix. Both names come from the spec and the ticket, so I kept them. They are cheap to align now and costly once agents depend on them.

**Open decisions settled 2026-12-16** (grilling, owner said yes to all):

1. The Seam 1 `connect` helper keeps registering the fake's schedule in the global index. Its comment now says tests in the package must not call `t.Parallel`. A pure `CurrentWeek` over `[]models.Game` waits until parallel tests are wanted.
2. A week is in the season when the schedule has games for it (regular season only). The spec's "current season only" bullet says so.
3. A defaulted week with no games stays an error. No doc change.
4. `get_my_picks` lists every Game Day of the week, including days without picks, and includes the week's `points` total. The spec's `get_my_picks` bullet says so.
5. `week: 0` stays the same as omitting it.
6. `lines_lock_at` is renamed `line_locks_at`, matching the glossary's singular **Locked Line**. The code, tests and spec are updated, and ticket 06's `set_pick` returns the same `line_locked` / `line_locks_at` pair.

No glossary or ADR changes: every term used is already defined.
