# 04: Trends and margins

**What to build:** The bottom section: league-wide trends sorted by distance from 50%, then how games finish. See [spec.md](../spec.md), "Trends". Prototype: variant I.

**Blocked by:** 01

**Status:** resolved

- [x] Every trend the spec lists, each as a % with its record and "±N from even", sorted by distance from 50%, shown only with 8+ decided games
- [x] No verdict words ("strong", "lean", "coin flip")
- [x] Margins: decided by exactly 3, by exactly 7, one-score games, blowouts, and games landing within 3 of the spread, each as a % with its count
- [x] Follows Going into Week, including last season going into week 1
- [x] Calculations are tested with hand-built fixtures

## Comments

### Implementation (2026-12-18, branch analytics-04)

**What was built**

- `analytics/trends.go`: `BuildTrends(Scope)` returns the 20 trends the spec lists (14 against the spread, 6 on totals). Each one shows a %, its W-L-P record and "±N from even", sorted furthest from 50% first, and only with 8+ decided games. It also returns the five margin shares ("N of M games"). Everything reads `Scope.RecordGames`, so it follows Going into Week, including last season's final records going into week 1.
- `templates/partials/analytics_trends.html`: the "Trends" jump chip and section, with trend cards (a bar with the 50% mark) and a "How games finished" row. It has no verdict words.
- Tests: `analytics/trends_test.go` (hand-built fixtures: each situation, the 8-decided minimum with a push, sort order, cut-offs at weeks 1/8/9/10 and Season Final, margins at their boundaries, a previous game with no line), plus `TestAnalyticsPageShowsTrendsAndMargins` in `handlers/analytics_test.go` (real templates). That page test is one seam beyond the ticket's list. The situation test reads the unfiltered records (`trendRecords`) so small fixtures can check every trend's counting. The public 8-game filter and the sort are tested through `BuildTrends`.

**Guarded rules:** `04-trends-and-margins.mutations`, 20 of 20 guarded with `scripts/mutate.sh -f`.

**Deploy notes:** none. No new collections, indexes, env vars, endpoints or startup steps. The section is pure computation over games the handler already loads.

**Checks:** `scripts/check.sh` passes; `scripts/smoke.sh` passes. I didn't check the layout in a browser.

**Open decisions**

- None that are club rules. The trends are about NFL games, not about what members can do or how they score.

**Decided without asking**

- Margins count the same games as the trends: graded games (completed, with a Locked Line) in the weeks in scope. A finished game with no line is left out of the margins too.
- "Landed within 3 of the spread" means the home side's cover margin is between −3 and +3, both ends included (a push counts).
- Situations that depend on a team's previous game (off a bye, short week, after a loss, after a 14+ point win) look only within the record season. A team's first game of a season has none, and going into week 1 that season is last season. The previous game counts even when it had no line, since only the trend's own game needs a result against the line.
- "Off a bye" and "short week" use the comparison's definitions (no game the week before; 5 or fewer Pacific days). "Night" is a 5 PM PT kickoff or later.
- Favorite spread sizes: 3 or less, 3.5 to 6.5, 7 or more. Total sizes: under 42, 42 to 47.5, 48 or more. A pick'em game counts in "Home teams cover" but in no favorite or underdog trend.
- Team-side trends (home underdogs, road favorites, off a bye and the rest) count each team's game once per qualifying side, so one game can count for both teams (both coming off a loss, say).
- "±N from even" is the rounded % minus 50, so it always agrees with the % shown. The sort uses the unrounded distance. A trend at 50% reads "even".
- With no trend at 8 decided games, the section says "No trend has 8 decided games yet." With no graded games, the margins say "No finished games yet."
