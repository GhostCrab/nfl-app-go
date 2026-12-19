# 03: Club member table and member × team grid

**What to build:** Two tables stacked under the teams table: the club member table, and the member × team grid with All | Spread | Over/under buttons. See [spec.md](../spec.md), "Club members". Prototype: variants G (table) and I (grid with the buttons).

**Blocked by:** 01

**Status:** resolved

- [x] Member table columns: spread picks, favorites, underdogs, home, road, over/under picks, overs, unders (each a cover % with record), most-picked team with record, best and worst team (3+ decided picks), Game Days hit
- [x] The grid shows members down the side and the 32 teams across, one record per cell
- [x] All | Spread | Over/under switch the grid without a reload, defaulting to All. Spread counts picks on the team, over/under counts picks in its games (under both teams), and All counts both
- [x] Cell colours and bold follow the spec's thresholds for whichever breakdown is chosen
- [x] Graded picks only: no pick appears before its Reveal Time
- [x] Both follow Going into Week
- [x] Calculations are tested with hand-built fixtures, including an over/under pick counting under both teams

## Comments

### Implementation (2026-12-18, branch analytics-03)

**What was built**

- `analytics/members.go`: `BuildMembers(Scope)` builds the member table (spread, favorites, underdogs, home, road, over/under, overs, unders, most-picked team, best and worst team, Game Days hit) and the member × team grid in three breakdowns (All, Spread, Over/under) over the 32 teams. It reads only `Scope.Picks`, so it follows Going into Week and shows graded picks only, like the rest of the page.
- `templates/partials/analytics_members.html`: both tables, a "Club members" jump chip, and the grid's All | Spread | Over/under buttons as CSS radio tabs. All three grids are rendered and the checked radio shows one, so switching needs no request and no JS. All is checked by default.
- Tests: `analytics/members_test.go` (hand-built fixtures: splits, an over/under pick counting under both teams, All = both, WAS/WSH as one column, cell tones and bold, most picked/best/worst, Game Days hit with Void, parlays before 2025, Going into Week cut-offs including week 1 from last season). An added seam beyond the ticket: `handlers/analytics_members_test.go` renders the page over real templates with faked ports and checks the section, the radio buttons, and that a member with only a pending pick is left out.

**Guarded rules:** `03-club-member-tables.mutations`, 21 of 21 guarded with `scripts/mutate.sh -f`.

**Deploy notes:** no new collections, indexes, env vars, endpoints or startup steps. The section uses the picks the page already loads. It shows member names with records to signed-out visitors, as the spec says (the page stays public).

**Checks:** `scripts/check.sh` passes; `scripts/smoke.sh` passes (every analytics URL renders). Not checked in a browser or on a phone width.

**Open decisions**

- Going into week 1 the club tables count last season's graded picks (ticket 01's open decision); kept.
- The template, not Go, holds the member table's 55%/45% tints, so no mutation guards them (they are a reading aid the spec doesn't set).

**Decided without asking**

- Members are listed by name. Both tables show only members with a graded pick in scope (a member whose only picks are Void still shows, with dashes for records and the Void day counted).
- Before 2025 the last column reads "Parlays hit" and counts each week's regular and bonus parlays (`CalculateParlayPoints`), since Game Days don't score there. From 2025 it counts Game Days by Pacific date (`CalculateDailyParlayPoints`), Tuesday games included, as the picks page groups them.
- A Game Day counts only the picks in scope, which are graded, so a day with a pick still pending is judged on its graded picks. Going into a week, every earlier day is normally settled.
- Most picked, best and worst use spread picks only. Most picked counts graded spread picks (pushes included, Void left out); a tie goes to the team first alphabetically. Best is the highest Cover % among teams with 3+ decided picks, worst the lowest; ties go to more decided picks, then alphabetically. Worst is left empty when only one team qualifies, so the same team never shows as both.
- Member table cells are tinted green at 55% or better and red at 45% or worse (as prototype G); the grid follows the spec's colours.
- An over/under pick counts in the All grid under both teams, the same as in Over/under, so a team's All cell is its spread picks plus the over/under picks in its games.
- The grid's columns are the 32 teams in alphabetical order, with Washington as WSH.

