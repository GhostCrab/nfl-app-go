# 05: Apply the owner's decisions after the build

**What to build:** The code changes from the owner's 2026-12-21 decisions on the open questions tickets 01–03 left. See [spec.md](../spec.md), "Decisions (owner, 2026-12-21)", and GLOSSARY.md, **Going into Week** and **Game Days hit**.

**Blocked by:** None (01–04 are resolved)

**Status:** ready-for-agent

- [ ] Going into week 1, the club tables carry the same "Last season · YYYY final" label as the team records (they already count last season's picks)
- [ ] Going into week 1, the comparison hides its "Last season" row
- [ ] ‹ ›, keyboard and swipe stop at the current week; Season Final is reachable only for a finished season; a URL past the current week (or Season Final of an unfinished season) still returns 200 and shows the nearest allowed moment
- [ ] The teams table's club column is titled "Club ATS", with a tooltip saying it counts spread picks only
- [ ] A Game Day with a pick still ungraded after its game kicks off counts as neither played nor hit until graded, before 2025 ("Parlays hit") too. Before kickoff the pick stays invisible and the day reads from its graded picks alone. This replaces the review fix that counted such a day as played, not hit
- [ ] Each change is tested first, with hand-built fixtures; affected mutations files updated and guarded
