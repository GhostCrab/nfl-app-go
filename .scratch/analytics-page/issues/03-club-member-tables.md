# 03: Club member table and member × team grid

**What to build:** Two tables stacked under the teams table: the club member table, and the member × team grid with All | Spread | Over/under buttons. See [spec.md](../spec.md), "Club members". Prototype: variants G (table) and I (grid with the buttons).

**Blocked by:** 01

**Status:** ready-for-agent

- [ ] Member table columns: spread picks, favorites, underdogs, home, road, over/under picks, overs, unders (each a cover % with record), most-picked team with record, best and worst team (3+ decided picks), Game Days hit
- [ ] The grid shows members down the side and the 32 teams across, one record per cell
- [ ] All | Spread | Over/under switch the grid without a reload, defaulting to All. Spread counts picks on the team, over/under counts picks in its games (under both teams), and All counts both
- [ ] Cell colours and bold follow the spec's thresholds for whichever breakdown is chosen
- [ ] Graded picks only: no pick appears before its Reveal Time
- [ ] Both follow Going into Week
- [ ] Calculations are tested with hand-built fixtures, including an over/under pick counting under both teams
