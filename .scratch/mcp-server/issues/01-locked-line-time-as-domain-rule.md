# 01: Locked Line time becomes a domain rule

**What to build:** "When does week N's Locked Line take effect?" is answered by one pure domain function in the models layer, computed from that week's scheduled games. The background updater uses it instead of its own private method, so the MCP tools (ticket 03, ticket 06) can report line lock status without depending on the background updater. Behaviour is unchanged: lines lock Wednesday 10 PM PT before the week's first game, or Tuesday 11:59 PM PT when the week opens on a Wednesday.

Prefactor for [spec.md](../spec.md). Uses the **Locked Line** term from the glossary.

**Blocked by:** None (can start immediately)

**Status:** resolved

- [x] A pure function in the models layer returns a week's line lock time (and "no games → no lock") from the season's games
- [x] The background updater's odds-update cutoff uses that function. Its own copy of the rule is gone
- [x] The existing odds-cutoff test cases (normal weeks, Wednesday opener, Thanksgiving Eve, lock always precedes first kickoff) pass against the new function
- [x] A "has week N's line locked as of time T" helper exists for callers that need a yes/no
- [x] `go build -o nfl-app .` and `go test ./models/... ./services/...` pass

## Comments

**Built (Claude, 2026-12-16).**

- `models/locked_line.go`: `LockedLineTime(week, games []Game) (time.Time, bool)` holds the rule. It is pure, and a week with no games returns ok=false. `IsLineLocked(week, games, now) bool` answers yes/no for a given time.
- The background updater's `oddsCutoffForWeek` and `isAfterOddsCutoff` are gone. Both odds checks call `models.IsLineLocked(game.Week, dbGames, time.Now())`.
- `services/odds_cutoff_test.go` moved to `models/locked_line_test.go` with the same fixtures and expected values. The wall-clock `TestIsAfterOddsCutoff` became a table-driven `TestIsLineLocked` that passes a fixed Pacific `now`.
- The updater's comments and log lines now say the week's Locked Line has taken effect, not "past Wednesday 10 PM", which was wrong for Wednesday-opener weeks. CLAUDE.md points at the new function and test.

**Open decisions.**

1. **The function takes `[]*Game`.** That matches the updater, which gets its games from `MongoGameRepository.GetGamesBySeason`. `DatabaseGameService.GetGamesBySeason`, which the MCP tools are likely to call, returns `[]Game`. Ticket 03 will either convert, or we add a `[]Game` variant in the style of `RegisterSchedule` / `RegisterScheduleFromPtrs`.
2. **`services` now has no tests.** The odds-cutoff file was its only test file, so `go test ./services/...` passes without running anything. Nothing tests the updater's wiring to `IsLineLocked`, because the updater has no seam that avoids Mongo and ESPN. Ticket 05's harness is the natural place for one if we want it.
3. **The timezone fallback no longer logs.** The old method logged an error when `America/Los_Angeles` failed to load. The pure function falls back to fixed PST silently, through `GetPacificTimeLocation`, the same way the rest of `models` does.
4. **Each odds check rescans the season.** `IsLineLocked` scans every game for each game it checks. That is the same cost as before and fine at about 280 games. Working out each week's lock time once would remove it if it ever matters.
5. **"Cutoff" wording stays in the updater.** Names like `gamesSkippedByCutoff` and the `ODDS CUTOFF` log tag are unchanged. "Cutoff" isn't on the glossary's Avoid list.

**Settled (grilling, 2026-12-16).**

1. Switched to `[]Game`, the type the MCP tools' `ClubData.SeasonGames` returns and the style `RegisterSchedule` follows. The updater copies its pointer slice into a value slice once per odds pass.
2. Left the updater's wiring untested. The risk is in the rule, which is tested, and ticket 05 doesn't change.
3. Accepted the silent timezone fallback, which matches the rest of `models`.
4. Left the per-game rescan alone.
5. Left the "cutoff" names in the updater and the glossary unchanged.
