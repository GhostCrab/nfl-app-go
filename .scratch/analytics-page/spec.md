# Analytics page rebuild

Status: resolved

Vocabulary: [GLOSSARY.md](../../GLOSSARY.md), section "Analytics" (**Analytics**, **Cover**, **Cover %**, **Over %**, **Going into Week**, **Season Final**).

Prototype: branch `prototype/analytics-page` (local, commit 887a47f), nine variants of `/analytics` switched with `?variant=A..I`. **Variant I is the chosen layout**; E holds the extra data, F the presentation, G/H the two member tables. Run it on that branch with `SMOKE_SERVE=1 scripts/smoke.sh` and open `/analytics?variant=I`. The prototype code is throwaway: rebuild, don't promote it.

## Problem Statement

The analytics page is half-built. Its layout uses CSS variables that don't exist, so panels have no background. It shows a member leaderboard, a 32-team table and a few league numbers, none of which helps a member prepare a pick. It also has bugs:

- Loading `/analytics?week=N` directly returns a 500 (the template compares an `int` to a `*int`).
- With a week chosen, "Total Score" shows the season total through that week, not that week's points.
- "All Seasons" mixes every season's games with one season's picks.
- Point differentials are computed from a pick's `TeamName`, which is never filled in, and are never shown.
- The week selector defaults to "whole season" while much of the page is really about this week.

## Solution

One public, scrolling page about NFL teams, for members who want past performance when they make a pick and who like looking back on their own record. A single **Going into Week** control sets the moment the whole page describes. It never names a side to pick.

Sections, top to bottom:

1. **The week's games**, grouped by Game Day. Each row opens into a side-by-side comparison of the two teams.
2. **Teams table**: all 32 teams, sortable. Tap a team to open its splits.
3. **Club members table**: one row per member, with how they pick.
4. **Club members by team**: a member × team grid, switchable between All, Spread and Over/under.
5. **Trends**, strongest first, then how games finish (margins).

## Decisions (owner, 2026-12-18)

### Scope and control
- One control: a season dropdown plus ‹ week ›. It reads as **Going into Week N**: the page shows week N's games, and every record counts only weeks before N. Records shown for a past week stay as they were before that week.
- It defaults to the current week. Each season's last stop is **Season Final** (after week 18): no games list, and every record counts every week. Between seasons the page opens at the finished season's Season Final, and once the new season's schedule exists it opens going into week 1.
- Going into week 1, the team table, trends and comparisons use last season's final records, clearly labelled ("Last season · 2025 final"). From week 2 the current season takes over.
- Regular season only (the app fetches weeks 1–18).
- Removed: the "All Seasons" toggle, "whole season" as a filter, and `/api/analytics` (nothing calls it).
- The page stays public (`OptionalAuth`) and keeps the nav name "Analytics".

### No advice
- No leans, no counts of signals, no projected points from scoring averages, and no sentence that names a side for a game.
- Kept: every record, rest, past meetings, and a gold highlight on the higher number in each comparison row. That highlight is a reading aid, not a recommendation.

### Numbers
- **Cover %** = covers ÷ (covers + non-covers). Pushes and Void are left out. The full W-L-P record always shows beside the %. **Over %** works the same way against the total.
- Records are graded against the Locked Line (`game.Odds` after the line locks).
- Club data uses graded picks only, so nothing shows a pick before its Reveal Time.

### The week's games
- Heading "Week N games" (the glossary avoids "slate"). Games are grouped by Game Day, in Pacific time.
- A row shows kickoff, both teams with logos and lines, the total, a "division" tag where it applies, and "final" with the score and result once finished.
- A game with no line says **Off the board** after the week's Locked Line takes effect, and "No line yet" before it. "Lines lock [time]" shows next to the week until then.
- The comparison rows, away on the left and home on the right: cover %, record in this game's role (favorite or underdog), road or home record, last season's record against the spread, average cover margin, games to the over, strength of schedule (opponents' win %), rest (days, off a bye, short week), last-3 margin per game, and up to 3 past meetings from the last two seasons with who covered.

### Teams table
- Columns: team, W-L, cover % (with record), avg cover, over % (with record), avg vs total, strength of schedule, last-3 margin, last 5 against the spread (dots), and the club's graded record picking that team.
- Tapping a team row opens its splits: home, road, favorite, underdog, favored by 7+, division games, after a loss, last season.
- Sortable by cover %, avg cover, over %, wins and club record.
- Cells are coloured by rank among the 32. Cover % and avg cover use green (high) to red (low). Over % and avg vs total use a neutral one-colour scale, since "goes over" is neither good nor bad.

### Club members
- **Member table**: one row per member. Columns: spread picks, favorites, underdogs, home, road, over/under picks, overs, unders (each a cover % with its record), most-picked team with its record, best and worst team (3+ decided picks on that team), and Game Days hit. Prototype: variant G.
- **Member × team grid**: members down the side, the 32 teams across, each cell that member's record on that team. Buttons switch between **All | Spread | Over/under**, defaulting to All, without reloading. Prototype: variant I.
  - Spread: spread picks on that team. A pick on the opponent counts under the opponent.
  - Over/under: over/under picks in that team's games. One pick counts under both teams.
  - All: both combined.
  - Cell colour: green for more covers, red for more misses, grey when even. Bold at 4+ decided picks and 75% or better, or 25% or worse.
- Both tables follow Going into Week. Signed-out visitors see member names with records, as they do today.

### Trends
- League-wide, over the weeks in scope, each shown as a % with its record and "±N from even", sorted by distance from 50%, and only with 8+ decided games. No "strong", "lean" or "coin flip" words.
- Against the spread: favorites, home teams, favorites by spread size (3 or less, 3.5–6.5, 7+), favorites at night, home underdogs, road favorites, road favorites of 7+, division underdogs, teams off a bye, teams on a short week, teams after a loss, teams after a 14+ point win.
- Totals: overs overall, by total size (under 42, 42–47.5, 48+), night and day.
- Margins: decided by exactly 3, by exactly 7, one-score games (8 or fewer), blowouts (17+), and games landing within 3 of the spread.

### Removed from the page
- The member leaderboard, superlatives, the team map, the old "League Statistics" block, and point differentials.

## Decisions (owner, 2026-12-21)

Settled after the build, from the tickets' open decisions. Code changes are in [ticket 05](issues/05-owner-decisions-after-build.md).

- Going into week 1, the club tables (member table, grid, teams table's club column) count last season's graded picks, labelled like the team records ("Last season · 2025 final").
- Going into week 1, the comparison hides its "Last season" row, since every other row already counts last season.
- ‹ › stop at the current week. Season Final appears only once a season is finished. Changing season in the dropdown keeps the week.
- The page opens at Season Final once every game of the season is completed, postponed or cancelled, and going into week 1 once the new season's schedule exists.
- The teams table's club column counts spread picks only. It is titled "Club ATS", with a tooltip saying so; the grid's Spread view matches it.
- Before 2025 the member table's last column is "Parlays hit", counting each week's regular, Thursday and Friday parlays.
- A Game Day with a pick still ungraded after its game's posted start time counts as neither played nor hit until it is graded. Before that time the pick stays hidden and the day reads from its graded picks alone.
- Kept though not specified: the jump chips to each section, the Season Final note under the control, and the member table's green/red tints at 55%+/45%−.

## Added after the spec (owner request, 2026-12-21)

- **Picks against a team.** The member × team grid gains a fourth button, **Against**: each cell is the member's spread picks on that team's opponent, with the member's own record on them (they cover when that team doesn't). The member table gains a **Most picked against** column beside Most picked: the team, how many picks, and that record. Same rules as the rest of the section: graded picks only, Void left out, ties go alphabetically, Against never adds into All.

## Decided without asking

- "Night game" means kickoff at 5 PM PT or later.
- "Short week" means 5 or fewer days since the team's previous game. "Off a bye" means the team had no game the previous week.
- Divisions are a fixed table in code, since the app stores none. WSH and WAS both map to NFC East.
- Past meetings come from the two previous seasons plus the current season before this game.
- Strength of schedule is the average win % of the opponents played, counting ties as half a win.
- The gold highlight in a comparison row needs both teams to have 3+ decided games and a gap of at least 15 points. For margins and schedule it uses a third of the bar's scale.
- The comparison drops the per-game notes ("SF is 7-3-1 as a favorite") because its rows show the same records.
- The grid shows only members with graded picks in scope.

## Out of scope

Line movement (only the Locked Line is stored), injuries, weather, dome or outdoor splits, playoffs, and NFL standings (no division standings data).

## Further Notes

- This replaces `handlers/analytics.go` and `templates/analytics_htmx.html` outright. The existing bugs above go with them and need no separate fix.
- Team figures come from games alone (`GameService`). Club figures come from picks (`services.ClubPicks.Season`, read as a Visitor, graded only). Neither needs the memory scorer.
- The team and club calculations are pure functions over games and picks. Test them with hand-built fixtures (no real member data), Going into Week cut-offs included.
- The keyboard and swipe week navigation on the current page should keep working with the new control.
