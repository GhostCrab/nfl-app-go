# 02: Teams table

**What to build:** The sortable 32-team table under the week's games. Its columns follow the spec, a tapped team row opens its splits, and cells are coloured by rank. See [spec.md](../spec.md), "Teams table". Prototype: variant I (and the wider column set in E).

**Blocked by:** 01

**Status:** resolved

- [x] Columns: team, W-L, cover % with record, avg cover, over % with record, avg vs total, strength of schedule, last-3 margin, last 5 against the spread, and the club's graded record on the team
- [x] Tapping a team opens its splits: home, road, favorite, underdog, favored by 7+, division, after a loss, last season
- [x] Sortable by cover %, avg cover, over %, wins and club record, keeping the Going into Week moment
- [x] Cover % and avg cover are coloured green to red by rank. Over % and avg vs total use a neutral scale
- [x] Follows Going into Week, including last season's records going into week 1
- [x] Usable on a phone: the team column stays put while the rest scrolls sideways
- [x] Calculations are tested with hand-built fixtures

## Comments

### Implementation (2026-12-18, branch analytics-02)

**What was built**

- `analytics/teams.go`: `BuildTeams` gives a row for each of the 32 teams over the scope's record games (so it follows Going into Week, last season's final going into week 1): W-L, Cover % with record, avg cover, Over % with record, avg vs total, strength of schedule, last-3 margin, last 5 against the spread, and the club's graded record on the team. Each row carries its splits (home, road, favorite, underdog, favored by 7+, division, after a loss, last season). Cover % and avg cover get a green-to-red rank class (`r0`..`r4`), Over % and avg vs total a neutral one (`n0`..`n4`). Sorted by `?sort=` (cover, avgcover, over, wins, club).
- `analytics/teamstats.go` gained `BigFavorite`, `DivisionGames`, `AfterLoss`, `AvgTotal()` and `Last5()`; nothing renamed.
- `analytics/scope.go`: `Inputs.TeamSort` / `Scope.TeamSort`; `handlers/analytics.go` sets it from `?sort=` (one line).
- `templates/partials/analytics_teams.html`: the table inside `.an-scroll` with a sticky team column. Sortable headers are boosted links that keep the moment and jump to `#an-teams`. A team's splits open from a visually hidden checkbox in its team cell with CSS `:has()`, so there's no script.
- `scripts/smoke.sh` also loads `/analytics?season=2025&week=9&sort=club`.
- Seams: unit tests in `analytics/teams_test.go` (hand-built fixtures, week cut-offs, week 1 from last season, Season Final), plus `handlers/analytics_teams_test.go` rendering the table over real templates with `?sort=`, beyond the ticket's list.

**Guarded rules:** `02-teams-table.mutations`, 24 of 24 guarded with `scripts/mutate.sh -f`.

**Deploy notes:** no new collections, indexes, env vars, endpoints or startup steps. `?sort=` takes only the five known keys; anything else falls back to cover %. The club column reads graded picks only (the scope's), so it shows no pick before its Reveal Time.

**Checks:** `scripts/check.sh` passes; `scripts/smoke.sh` passes. Not looked at in a browser or on a phone: the sticky column, the `:has()` split rows and the colours need a look.

**Open decisions**

- The club column counts Spread Picks only. An Over/Under Pick names no team, so it counts under neither team here. Ticket 03's grid does put it under both teams. That could read as a mismatch.
- Going into week 1, the club column shows last season's picks (ticket 01's rule for club scope).
- The "Last season" split is the season before the moment's season. Going into week 1 it repeats the table's own Cover % (as in ticket 01's comparison).
- `:has()` needs a current browser (Safari 15.4+, Chrome 105+, Firefox 121+). On an older one the splits just don't open; the table still works.

**Decided without asking**

- Sorting is high to low. Teams with nothing to sort by go last. Ties go alphabetically. The ‹ › week arrows and the season and week dropdowns don't keep the sort.
- "Wins" sorts by win share, ties counting half a win, so a team with a bye isn't penalised.
- "Club" sorts by the club's Cover % on the team. A team with only pushes or no club picks goes last.
- Rank colours spread the teams that have a figure over five levels. Ties share their average rank, a lone team sits in the middle, and a team with no games has no colour. Strength of schedule and last-3 margin aren't coloured.
- "Favored by 7+" includes exactly 7. "After a loss" means after a straight-up loss, not a tie.
- A team with no graded games yet shows dashes and sorts last; the splits show "–" with no record.
- The splits open one team at a time or many: each team row toggles on its own.

### Owner decisions (2026-12-21)

The open decisions above that were club rules are settled in the spec, "Decisions (owner, 2026-12-21)". Code changes they need are in [ticket 05](05-owner-decisions-after-build.md).
