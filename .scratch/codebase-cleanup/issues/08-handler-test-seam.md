# 08: A test seam for page handlers

**What to build:** Tests can reach a page handler's rules through an HTTP request, the way they reach services through the test harness (Seam 3).

No handler has a test today. In ticket 01, the dashboard's rule for which requested seasons it accepts had to move into `models.IsSeasonWithData` before a test could guard it. The handler's call to that rule, and the season bounds it renders into the page, stayed unguarded, and `scripts/smoke.sh` page renders are the only check. Every handler rule meets the same choice: move it out to test it, or leave it unguarded.

Build a harness that serves a real handler (starting with `GameDisplayHandler`) through `httptest`, over real services and a throwaway database from `database/mongotest`, with the templates parsed as `main` parses them. A test then asserts on the response: status, and the rendered HTML it cares about.

**Blocked by:** None (can start immediately)

**Status:** wontfix

- [ ] A handler test builds the dashboard handler over the test harness and the real templates without duplicating `main`'s wiring by hand in every test
- [ ] A test shows the dashboard ignores a requested season outside the first season with data through `CURRENT_SEASON`, and accepts one inside it
- [ ] A test shows the dashboard renders `data-first-season` and `data-last-season` from the helper and the configured season
- [ ] The handler's call to `models.IsSeasonWithData` is guarded (a mutation that bypasses it fails a test)

## Comments

2026-12-21: replaced by [club-picks 01](../../club-picks/issues/01-club-picks-module-and-dashboard.md), which does this work as part of the club picks module.
