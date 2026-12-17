# 13: How postponed and cancelled games are stored and graded

**What to find out and build:** [espn.go](../../../services/espn.go)'s `convertGameState` maps ESPN's `status.type.state` to only `scheduled` (`pre`), `in_play` (`in`) or `completed` (`post`), and any other value to `scheduled`. `models.GameStatePostponed` is never assigned. Nobody has checked how ESPN reports a postponed or cancelled game. If it marks one `post` (with a status name such as `STATUS_POSTPONED` or `STATUS_CANCELED`), the app stores it as `completed` at its current score. Picks on it are then locked at Kickoff, as ticket 10 intends, but they are also graded, and the game could score as a push or worse in the member's Daily Parlay.

First establish what ESPN sends for postponed, suspended and cancelled games, from ESPN data or a fixture of a known case (2022 BUF–CIN, the 2020 COVID reschedules). Then the owner decides how picks on such a game grade (a club rule), and the code follows.

Found while settling ticket 10's open decisions.

**Blocked by:** None (can start immediately)

**Status:** needs-triage

- [ ] The ticket records what ESPN's scoreboard sends for a postponed and a cancelled game (state, status name, `completed`)
- [ ] The owner has decided how a pick on such a game grades, and GLOSSARY.md says so
- [ ] The stored game state and the grading follow that decision, with Seam 3 tests
