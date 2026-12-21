# 01: Going into Week control and the week's games

**What to build:** `/analytics` becomes the new page. It has the **Going into Week** control (season dropdown plus ‹ week ›, defaulting to the current week, with **Season Final** as each season's last stop) and the "Week N games" section: games grouped by Game Day, each opening into the side-by-side comparison. The old page's sections, the All Seasons toggle and `/api/analytics` go. See [spec.md](../spec.md): "Scope and control", "No advice", "Numbers", "The week's games". Prototype: variant I on branch `prototype/analytics-page`.

**Blocked by:** None (can start immediately)

**Status:** resolved

- [x] One control sets the moment the whole page describes. It defaults to the current week, falls back to the finished season's Season Final between seasons, and keyboard and swipe navigation still step weeks
- [x] Records on week N's comparisons count only weeks before N, so viewing a past week shows what was known going into it
- [x] Going into week 1, comparisons use last season's final records, labelled as such
- [x] Games are grouped by Pacific Game Day. Each row shows kickoff, teams, logos, lines, total, a division tag, and the final score and result once finished
- [x] A game with no line reads "Off the board" after the week's Locked Line takes effect and "No line yet" before it. "Lines lock [time]" shows until the line locks
- [x] Each game opens into the comparison rows the spec lists, with the gold highlight on the higher number and up to 3 past meetings. There are no leans, no projected points and no sentence naming a side
- [x] Cover % and Over % leave pushes and Void out, with the W-L-P record beside them
- [x] The All Seasons toggle and `/api/analytics` are removed. Direct loads of any season/week URL return 200
- [x] Team and comparison calculations are tested with hand-built fixtures, Going into Week cut-offs included
- [ ] The page works on a phone (390px) and on a desktop (desktop checked; 390px not checked in a browser, see Comments)

## Comments

### Implementation (2026-12-18, branch analytics-01)

**What was built**

- New package `analytics/`: pure functions over games and picks. `moment.go` (the Going into Week `Moment`: default, parsing `?season=&week=1..18|final`, ‹ › steps, which season and weeks records count), `scope.go` (the shared `Scope` every section reads: the season's games, the week's games, the graded record games, last season, two seasons of history, graded club picks, members), `record.go` (W-L-P and Cover %/Over %), `teamgame.go` (one team's view of a graded game: cover and total margins against the Locked Line, WAS/WSH as one team), `teamstats.go` (per-team records, avg cover, strength of schedule, last-3 margin), `divisions.go`, `format.go` (Pacific Game Day, logos, lines), `games.go` ("Week N games" and the comparison), `page.go` (assembles the sections). `teams.go`, `members.go` and `trends.go` hold empty sections for tickets 02-04.
- `handlers/analytics.go` rewritten over three narrow ports (games by season, picks by season, members); `/api/analytics`, the All Seasons toggle and the old page's sections are gone. `PickService.GetPicksForAnalytics` now takes a season and returns its picks as stored, without the per-pick game lookups.
- Templates: `templates/analytics.html` (page, control, shared styles) and one partial per section under `templates/partials/analytics_*.html`. HTMX: the control and ‹ › links swap `#analytics-root` and push the URL; the arrow keys and 90px swipes just click ‹ ›.
- `scripts/smoke.sh` also loads `/analytics?season=2025&week=1`, `week=9` and `week=final`.
- Seams: unit tests in `analytics/` with hand-built fixtures (cut-offs included), plus a handler test over the real templates with faked ports (`handlers/analytics_test.go`), beyond the ticket's list. `handlers/analytics_void_test.go` went with the code it tested; ticket 13's matching mutation is retired in its mutations file.

**Guarded rules:** `01-going-into-week-and-the-weeks-games.mutations`, 36 of 36 guarded with `scripts/mutate.sh -f`.

**Deploy notes:** no new collections, indexes, env vars or startup steps. `/api/analytics` is removed (nothing called it). The page reads three seasons of games and one season of picks per load, all from Mongo; a load failure is a 500 for that request and exposes nothing. Picks shown are graded only.

**Checks:** `scripts/check.sh` passes; `scripts/smoke.sh` passes (all analytics URLs render). The desktop layout was checked in a browser against the dev database. The 390px layout was not: the browser window wouldn't resize and the app's `X-Frame-Options: DENY` blocks a framed check, so the phone CSS (stacked game rows, bars hidden, sticky control) still needs a look on a phone.

**Open decisions**

- Going into week 1, the club picks in scope are last season's (the same rule as team records). Tickets 03 and 02's club column inherit this.
- "Last season" in the comparison is the season before the moment's season, so going into week 1 it repeats the Cover % row.
- The placeholder sections are stubs until tickets 02-04 land; they must not reach `main` empty.

**Decided without asking**

- Navigation reaches every week 1-18 and Season Final of every season with data, future weeks included; the season dropdown keeps the week.
- A past season opened with no week shows its Season Final; an unknown season or week falls back to the default moment.
- The page opens at Season Final once every game of the configured season is settled (completed, postponed or cancelled).
- A Void pick enters the club scope only after its game's posted start, so it can't show before its Reveal Time; records leave Void out.
- "Last 3, margin per game" uses the same ±10-point bar scale as avg cover margin, so its gold needs a 3.4-point gap.
- A row with no line shows "No line yet"/"Off the board" in place of the total, and the role row is left out for a pick'em or a game with no line.
- A postponed or cancelled game shows "Postponed or cancelled" where the final score would be.

### Review fixes (2026-12-21, branch analytics-03)

- Past meetings and final scores print Washington as WSH (through `Team`), so a game stored with WAS no longer reads "WAS covered".
- Visibility: club picks now pass `services.PickVisibilityService.FilterVisibleUserPicks` in the handler (new port `AnalyticsVisibility`), one call per week of the record season, on top of the scope's graded-only rule. CODING_STANDARDS needs no exception. Cost: the filter reads the season's games from Mongo once per week it judges (up to 18 reads per load). `/analytics` loaded in about 0.4-0.5 s against the dev database. If that is too slow on the Pi, the filter could be handed the games the page has already loaded.
- Arrow keys and swipes stay in JavaScript, and the script now says why. An htmx key filter (`hx-trigger="keyup[key=='ArrowLeft'] from:body"`) is compiled with `Function()`, and the site's Content-Security-Policy has no `'unsafe-eval'`, so it can't run. htmx has no swipe trigger at all.
- Refactors, behaviour unchanged: `Team` gets the WAS/WSH alias from `models.ESPNTeamID` and `models.TeamAbbreviation`. Logos come from a new `models.TeamLogoURL`, which also replaces the two copies in `models/game.go` and `templates/template_funcs.go`. `Signed` moved to `format.go`. `Last5` grades through the same `outcome` as `Record.Add`. Trends use one `isNight`. The `avgtotal` sort key, which no link could select, is gone, and the avg vs total column keeps its neutral colours.
- Guarded: `01-going-into-week-and-the-weeks-games.mutations` 42 of 42 (new rules for the WSH text and the filter), and 02 and 04 all guarded after their anchors moved.

**Decided without asking**

- The filter judges the picks for no particular member (-1). Every visitor, signed in or not, sees the same page, and a member's own picks count only once others can see them too.
- A pick is filed under its game's week (from the loaded games) for the filter, not under its stored week field.

### Owner decisions (2026-12-21)

The open decisions above that were club rules are settled in the spec, "Decisions (owner, 2026-12-21)". Code changes they need are in [ticket 05](05-owner-decisions-after-build.md).
