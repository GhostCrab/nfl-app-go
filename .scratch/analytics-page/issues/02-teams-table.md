# 02: Teams table

**What to build:** The sortable 32-team table under the week's games. Its columns follow the spec, a tapped team row opens its splits, and cells are coloured by rank. See [spec.md](../spec.md), "Teams table". Prototype: variant I (and the wider column set in E).

**Blocked by:** 01

**Status:** ready-for-agent

- [ ] Columns: team, W-L, cover % with record, avg cover, over % with record, avg vs total, strength of schedule, last-3 margin, last 5 against the spread, and the club's graded record on the team
- [ ] Tapping a team opens its splits: home, road, favorite, underdog, favored by 7+, division, after a loss, last season
- [ ] Sortable by cover %, avg cover, over %, wins and club record, keeping the Going into Week moment
- [ ] Cover % and avg cover are coloured green to red by rank. Over % and avg vs total use a neutral scale
- [ ] Follows Going into Week, including last season's records going into week 1
- [ ] Usable on a phone: the team column stays put while the rest scrolls sideways
- [ ] Calculations are tested with hand-built fixtures
