# 01: Going into Week control and the week's games

**What to build:** `/analytics` becomes the new page. It has the **Going into Week** control (season dropdown plus ‹ week ›, defaulting to the current week, with **Season Final** as each season's last stop) and the "Week N games" section: games grouped by Game Day, each opening into the side-by-side comparison. The old page's sections, the All Seasons toggle and `/api/analytics` go. See [spec.md](../spec.md): "Scope and control", "No advice", "Numbers", "The week's games". Prototype: variant I on branch `prototype/analytics-page`.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] One control sets the moment the whole page describes. It defaults to the current week, falls back to the finished season's Season Final between seasons, and keyboard and swipe navigation still step weeks
- [ ] Records on week N's comparisons count only weeks before N, so viewing a past week shows what was known going into it
- [ ] Going into week 1, comparisons use last season's final records, labelled as such
- [ ] Games are grouped by Pacific Game Day. Each row shows kickoff, teams, logos, lines, total, a division tag, and the final score and result once finished
- [ ] A game with no line reads "Off the board" after the week's Locked Line takes effect and "No line yet" before it. "Lines lock [time]" shows until the line locks
- [ ] Each game opens into the comparison rows the spec lists, with the gold highlight on the higher number and up to 3 past meetings. There are no leans, no projected points and no sentence naming a side
- [ ] Cover % and Over % leave pushes and Void out, with the W-L-P record beside them
- [ ] The All Seasons toggle and `/api/analytics` are removed. Direct loads of any season/week URL return 200
- [ ] Team and comparison calculations are tested with hand-built fixtures, Going into Week cut-offs included
- [ ] The page works on a phone (390px) and on a desktop
