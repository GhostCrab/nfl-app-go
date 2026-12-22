# 03: Live updates read club picks

**What to build:** Every live update that carries picks or Club Scores reads through the club picks module and is rendered per viewer. This closes the postponed-game leak and makes picks appear at Reveal Time without a reload.

Covers a saved pick, a game's score or state change, a graded game, Club Scores, and the Reveal Time refresh. The unused `visibility-change` fallback goes. `VisibilityTimerService` asks the module what was revealed since its last check, rather than reading 18 weeks of games every minute.

**Blocked by:** 01, 02

**Status:** ready-for-agent

- [ ] Any change to a game before its Reveal Time sends its picks only to their owners and to Admin Mode: postponed, cancelled, a score, quarter or status change, back to scheduled after being reported in play, or deleted and reinserted (widened by 02's leak review, which reproduced it on a game that was never postponed)
- [ ] At Reveal Time, an open dashboard on that week shows the revealed picks without a reload, still shows the viewer's own hidden picks, and stays on its week
- [ ] A dashboard open on another week is unchanged by a reveal or a score update
- [ ] A score update keeps members with no picks that week in Club Scores
- [ ] If picks can't be judged, no picks are sent, on every path; a mutation that falls back to unfiltered picks when the read or filter fails is guarded on each, the saved-pick update included (unguarded after 02)
- [ ] Every id a live update targets exists on the rendered dashboard, and every event has a listener
- [ ] No handler can read other members' picks unfiltered: `PickService.GetAllUserPicksForWeek` is gone from its public methods. Re-scoring after a game asks the scorer for the week
- [ ] Checked in a browser through `SMOKE_SERVE=1 scripts/smoke.sh`
