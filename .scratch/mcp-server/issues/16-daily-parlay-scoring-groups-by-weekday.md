# 16: Daily Parlay scoring groups by weekday, not Game Day

**What's wrong:** Club scores come from `MemoryParlayScorer`, which scores a modern-season week through `ParlayService.calculateModernSeasonParlayScore` → `CalculateUserDailyParlayScores` ([parlay_service.go](../../../services/parlay_service.go)). That path groups a week's games with `models.GroupGamesByDayName`: by Pacific **weekday name**, not by Pacific date as GLOSSARY.md's **Game Day** says. It then folds the day scores into the legacy categories: Thursday → `bonus_thursday`, Friday → `bonus_friday`, and only Wednesday, Saturday, Sunday and Monday → `regular`.

- **A Tuesday Game Day scores nothing.** Its points are never added to any category. A real case: 2020 week 5's BUF–TEN, moved to Tuesday (ticket 13's research).
- **Two Game Days sharing a weekday name in one week would be scored as one Daily Parlay.** No real week has done this yet; the schedule index allows it.

Elsewhere the app groups by date: `models.GroupPicksByDay` (Pick Alert, `get_today`, `get_my_picks`, the dashboard). Ticket 13 pinned that a moved game takes its picks to its new date's Game Day, and the live scorer follows a move only by weekday.

**What to build:** Score each Game Day (Pacific date, `GroupPicksByDay`) with `models.CalculateDailyParlayPoints`, so every date in the week counts once. Decide how day points map onto `ParlayScore`'s three stored fields, which the scores partial and MCP standings read. A natural answer is to keep Thursday and Friday bonus days where they are, and put every other Game Day in `regular`. Seasons before 2025 are out of scope.

**Blocked by:** None (can start immediately)

**Status:** needs-triage

- [ ] A Daily Parlay won on a Tuesday Game Day adds its points to the member's week (Seam 3, through `MemoryParlayScorer`)
- [ ] The live scorer groups by Pacific date: a fixture week with two Game Days on the same weekday name scores them as two Daily Parlays (Seam 3)
- [ ] Club scores for the 2025 and 2026 seasons are unchanged on the dev copy of ops (checked once, by hand)

## Comments

2026-12-21, from the architecture review (read, not reproduced):

- The pick form (`templates/modern-daily-picker.html`) has a section per weekday and none for Tuesday, so a Tuesday game can't be picked on the site. A Tuesday pick made through `/mcp` is deleted by that member's next save on the site before Kickoff, because the save replaces picks on every open game.
- Scoring is planned as part of [architecture-review 01](../../architecture-review/issues/01-one-module-for-club-scoring.md). The form needs one section per Game Day.
- The owner notes Tuesday games don't happen on a normal schedule, so this is low priority.
