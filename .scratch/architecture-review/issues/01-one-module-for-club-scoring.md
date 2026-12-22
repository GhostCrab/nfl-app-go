# 01: One module for club scoring

**What's wrong:** `PickService`, `ParlayService` and `MemoryParlayScorer` call each other in a circle to score one week. `ProcessParlayCategory` computes each member's score three times and keeps the last: `UpdateUserParlayRecord` and `UpdateUserDailyParlayRecord` ignore the scores passed to them and call `RecalculateUserScore`. Ten `PickService` scoring and result methods have no caller.

**What to build:** One module owns the Daily Parlay and pre-2025 rules, grouping by Game Day, and the scores in memory. Callers can re-score a member or a week, and read scores. The pass-throughs and the two back-references that force ordered setters go.

Fix [mcp-server 16](../../mcp-server/issues/16-daily-parlay-scoring-groups-by-weekday.md) as part of this.

**Blocked by:** club-picks 04

**Status:** needs-triage

- [ ] Club scores for every season are unchanged on the dev copy of ops, apart from Tuesday Game Days
- [ ] A week is re-scored by computing each member's score once
- [ ] Construction needs no references back between services filled in afterwards (`services.NewPickServices` does this today)
