# 05: Apply the owner's decisions after the build

**What to build:** The code changes from the owner's 2026-12-21 decisions on the open questions tickets 01–03 left. See [spec.md](../spec.md), "Decisions (owner, 2026-12-21)", and GLOSSARY.md, **Going into Week** and **Game Days hit**.

**Blocked by:** None (01–04 are resolved)

**Status:** resolved

- [x] Going into week 1, the club tables carry the same "Last season · YYYY final" label as the team records (they already count last season's picks)
- [x] Going into week 1, the comparison hides its "Last season" row
- [x] ‹ ›, keyboard and swipe stop at the current week; Season Final is reachable only for a finished season; a URL past the current week (or Season Final of an unfinished season) still returns 200 and shows the nearest allowed moment
- [x] The teams table's club column is titled "Club ATS", with a tooltip saying it counts spread picks only
- [x] A Game Day with a pick still ungraded after its game kicks off counts as neither played nor hit until graded, before 2025 ("Parlays hit") too. Before kickoff the pick stays invisible and the day reads from its graded picks alone. This replaces the review fix that counted such a day as played, not hit
- [x] Each change is tested first, with hand-built fixtures; affected mutations files updated and guarded

## Comments

### Implementation (2026-12-21, main)

**What was built**

- **Week-1 club labels:** already true before this ticket, so no production change. The member table, the grid and the teams table print `Page.RecordsLabel`, and the scope's picks come from `Moment.RecordSeason()`. The new handler test, `TestAnalyticsClubTablesGoingIntoWeek1UseLastSeason`, pins it.
- **Comparison:** going into week 1, `gameRow` (`analytics/games.go`) leaves out the "Last season" row.
- **Navigation stops at the latest moment:** `DefaultMoment` is now also the furthest moment members can reach, which is the current week, or Season Final once every game is settled. `ParseMoment` turns anything past it into the default (still a 200). `Moment.Next(latest)` stops there, and so do the ‹ › links, the arrow keys and swipes, which only click the links. The week dropdown is `SeasonMoments(season, latest)`. `Moment.After` and `momentAt` order the moments, with Season Final after week 18.
- **Club ATS:** the teams table's club column is titled "Club ATS", with a native `title` tooltip: "Spread picks only: the club's graded spread picks on the team".
- **Game Days hit:** a scoring unit (a Game Day, or before 2025 a week's parlay) holding a pending pick whose game's posted start has passed is skipped in both numbers until that pick is graded. A pending pick on a game that hasn't started stays out of the scope, as before, so its day reads from its graded picks. This replaces ticket 03's rule that such a day was played but not hit.
- **Tests, all with hand-built fixtures:**
  - `analytics/moment_test.go`: clamping, ‹ › against the latest moment, the week dropdown, no schedule, and the calendar fallback past week 18.
  - `analytics/games_test.go`: the "Last season" row, hidden in week 1 and shown in week 2.
  - `analytics/members_test.go`: the wait rule, from 2025 and before 2025.
  - Handler tests over the real templates: stopping at the current week, the Club ATS header, and the week-1 labels.
- **Extra seam:** the handler-level navigation test, `TestAnalyticsStopsAtTheCurrentWeek`.

**Guarded rules**
- `05-owner-decisions-after-build.mutations`: 15 of 15 guarded with `scripts/mutate.sh -f`.
- `01-going-into-week-and-the-weeks-games.mutations`: one line updated for the new `Next`; 42 of 42 still guarded.
- `03-club-member-tables.mutations`: its two pending-day lines are removed, since that rule is replaced; 25 of 25 still guarded.

**Deploy notes**
- No new collections, indexes, env vars, endpoints or startup steps.
- Old links or bookmarks to a week past the current one, or to Season Final of the season being played, now open the current week instead of the later page.
- Nothing new can fail. A bad query value falls back to the default moment.

**Checks:** `scripts/check.sh` passes and `scripts/smoke.sh` passes. Not checked in a browser or at phone width.

**Open decisions:** none that are club rules.

**Decided without asking**

- The week dropdown lists only reachable moments: every week and Season Final of a finished season, and weeks 1 to the current week of the season being played.
- With no schedule yet for the configured season, the season dropdown still lists it, and picking it opens last season's Season Final. This was already the case before this ticket.
- If the calendar fallback (no indexed schedule) runs past week 18 before every game is settled, the page stays going into week 18 instead of opening at Season Final. The old code opened at Season Final here. This only happens with no indexed schedule, since the schedule index stops at the last stored week.
- "After kickoff" in the Game Days rule is judged by the game's posted start time, like the scope's Void rule, not by `PastKickoff`. The member-facing note says "start time" so it doesn't use Kickoff in a different sense from the glossary.
- A note under the member table reads: "A Game Day with a pick still ungraded after its game's start time counts once it is graded" ("Parlay" before 2025).
- The Club ATS tooltip is a native `title` attribute (no JS), so it doesn't show on touch screens. The column title and the grid's Spread note carry the meaning there.
- `Moment.Prev` still takes the configured season (it stops at the first season with data), while `Next` takes the latest moment. The two bounds differ, so their arguments do too.
