# 04: `get_club_picks` and `get_standings`

**What to build:** An agent can call two more tools:

- `get_club_picks(week?)` returns other club members' picks for a week, but **only** what the website would show this member at this moment. It goes through the same visibility filter the site uses, so no agent-specific rule can drift from it.
- `get_standings` returns the club's scores for the current season.

Getting the visibility rule wrong would leak picks before their deadline. Review with that in mind.

See [spec.md](../spec.md): Tools (`get_club_picks`, `get_standings`), Rules → Visibility. Uses glossary term **Club Member**.

**Blocked by:** 02 (Tracer bullet), 05 (Mongo test harness)

**Status:** resolved

- [x] The port exposes "other members' picks for a week as seen by member X", and the real adapter implements it with the handler-facing visibility service's filter, with arguments in the service's actual order (season, week, then viewing member)
- [x] `get_club_picks` never returns a pick that the port's visibility filter withheld. Seam 1 tests use a fake filter that hides some picks and assert they're absent
- [x] The member's own picks aren't duplicated into `get_club_picks` output (they come from `get_my_picks`)
- [x] `get_standings` returns current-season club scores from the in-memory parlay scorer, not a per-call Mongo query
- [x] Both tools are annotated read-only, declare output schemas, and always include a text summary
- [x] A week outside the current season returns a clear error
- [x] `scripts/smoke.sh` calls both new tools (add them to its read-tool loop)
- [x] Seam 3: tests over the `database/mongotest` harness cover the real adapter's standings and club-picks read paths against seeded games and picks (pattern: `mcpserver/service_club_data_test.go`)

## Comments

**Implemented 2026-12-16.**

What was built:

- **Port** ([club_data.go](../../../mcpserver/club_data.go)). `ClubData` gains two methods:
  - `VisiblePicks(season, week, viewerID)` returns every club member's picks for a week as the site would show them to the viewer now, plus a count of each member's hidden picks.
  - `SeasonScores(season)` returns each club member's points per week.
- **Adapter** ([service_club_data.go](../../../mcpserver/service_club_data.go)). `NewServiceClubData` now takes a `ClubServices` struct, and `main.go` passes the website's own `visibilityService` and `memoryScorer`. So the MCP shares the site's visibility clock, debug time included, and the site's in-memory scores.
  - `VisiblePicks` reads the week's documents and names each member, then hands them all to `services.PickVisibilityService.FilterVisibleUserPicks(ctx, picks, season, week, viewerID)`, in the service's argument order. Only the filtered `Picks` and the summed `HiddenPickCounts` come back out.
  - `SeasonScores` reads points from the new `MemoryParlayScorer.SeasonPoints(season)`, one locked read of the scorer's map for that season. Only the names come from the users collection.
- **`get_club_picks(week?)`** ([get_club_picks.go](../../../mcpserver/get_club_picks.go)). Other club members, by name. Each member has `hidden_picks` and `game_days` (Pacific date plus visible picks in kickoff order, in the same pick shape as `get_my_picks`). The tool drops the viewer's own entry and regroups the port's picks. It never adds one. Weeks resolve as in `list_games`, so an out-of-season week is the same clear error. The summary gives visible and hidden totals and one line per member.
- **`get_standings`** ([get_standings.go](../../../mcpserver/get_standings.go)). Every club member with `rank`, `name`, `you`, `points`, `week_points` and `weeks` (weeks 1 through `through_week`). `through_week` is `models.CurrentWeek`, and later weeks never count, matching the site's cap in `GetUserSeasonTotal`. Ties share a rank (1, 2, 2, 4) and are listed by name. The summary names the leader and where the member stands.
- **Tests.**
  - Seam 1 ([club_tools_test.go](../../../mcpserver/club_tools_test.go)). The fake port's visibility filter hides chosen games except for the viewer. Tests cover: hidden picks absent with correct hidden counts; the member never listed; an explicit week; an empty week; ranking with ties; the week cap; and the annotation, schema and summary checks. `get_club_picks` also joined the out-of-season and read-only tables in `week_tools_test.go`.
  - Seam 3 ([service_club_data_test.go](../../../mcpserver/service_club_data_test.go)). The real filter runs on a pinned clock (`SetDebugDateTime`, Friday 9 AM PT): Thursday's final game is revealed, Saturday's picks are withheld, the viewer's own Saturday pick comes back, and week 17 is excluded. A second test checks the real scorer, wired as in `main`, scoring seeded weeks; last season's points stay out. Mutation checks: swapping season and week, an anonymous viewer, and moving the clock past the reveal each fail the test.
- **Smoke and README.** `scripts/smoke.sh` calls both tools. Against dev on Wednesday night it showed 21 other members' week 15 picks, all hidden until Thursday, and member 4 first of 7 with 37 points. The README's MCP section names the new tools.
- `scripts/check.sh` passes, with the database tests running.
- **Code review.** Neither reviewer found a leak path in a line-by-line read. Applied from the review:
  - The Seam 3 visibility test now pins "now" in Pacific time instead of using the real clock. This was the one hard violation.
  - Team IDs in the fixtures are named.
  - Visible picks are counted once.
  - The summary's tie check reuses `tied`.
  - The adapter holds `ClubServices` directly.
  - The `through_week` schema explains its roll-forward.

**Open decisions:**

1. **The port returns the viewer's own picks too.** `VisiblePicks` mirrors what the site's filter returns, own picks included, and `get_club_picks` drops them. The spec's port sketch says "the visibility-filtered picks of other members". Mirroring the filter keeps the adapter a straight pass-through. Excluding the viewer in the adapter would make the port match the spec's words.
2. **Names come from the users collection on every call.** Both tools call `GetAllUsers` once per call. Scores never touch Mongo, so the checkbox's intent holds, but strictly it is one query per call. The scorer holds only IDs.
3. **`through_week` rolls forward on Monday night.** It is `models.CurrentWeek`, the same week `list_games` defaults to. Once a week's last game ends it names the next week, so `week_points` reads 0 until that week scores. Season totals are unaffected. The alternative is the latest week with a finished game. The schema says so for now.
4. **No Daily Parlay status for other members.** Monday and Wednesday games reveal at each kickoff, so a Game Day can be partly visible. A status computed from only the visible picks could say `won` or `not_eligible` when the truth is pending. Points stay in `get_standings`, where a hidden (pending) pick can't score anyway.
5. **`hidden_picks` is a total.** The site shows hidden counts per weekday. A per-Game Day count would match the site more closely and discloses nothing new.
6. **Who appears.** `get_club_picks` lists members who have at least one visible or hidden pick that week. Members with no picks, and documents for members who no longer exist (the site skips those too), are left out. `get_standings` lists every club member, including those with 0 points. Members are identified by stored name only (for example `RYAN`), never by ID.
7. **New public read on a service.** `MemoryParlayScorer.SeasonPoints` was added because the scorer had no way to list a season's weeks. The spec says reads go to repositories, but the ticket requires scores from the scorer.
8. **`get_standings` needs the schedule index.** If the season has no indexed schedule it returns an error, like the week tools, rather than summing every week.
9. **Debug time fabricates game state.** With `SetDebugDateTime` active, `models.PickVisibilityService` invents a random in-progress state for any game in the four hours after kickoff. Tests that pin the clock must keep it outside those windows, as the Seam 3 test does. This is worth knowing before ticket 06 adds write tests.

**Open decisions settled 2026-12-16** (grilling, owner said yes to all):

1. The port stays a pass-through of the site's filter, the viewer's own picks included. The spec's port bullet now says `get_club_picks` drops them.
2. Scores come from the scorer and names from the members collection on each call. The spec's adapter bullet says so.
3. `through_week` stays `models.CurrentWeek`, so every tool agrees on the current week. The schema explains the roll-forward. No doc change.
4. `get_club_picks` has no Daily Parlay status for other members, and the spec's `get_club_picks` bullet gives the reason.
5. `hidden_picks` stays one total per member. No follow-up ticket.
6. Who appears in each tool, and naming by stored name only, are now in the spec's two tool bullets.
7. `MemoryParlayScorer.SeasonPoints` is the accepted exception for scores. The spec's adapter bullet names the scorer.
8. `get_standings` errors without a schedule index. No doc change.
9. CODING_STANDARDS "Tests" gains a line: pin the visibility clock away from the four hours after a kickoff.
10. **Reveal Time** is in the glossary.
