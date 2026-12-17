# 13: Postponed and cancelled games make their picks Void

**What's wrong:** [espn.go](../../../services/espn.go)'s `convertGameState` maps ESPN's `status.type.state` to only `scheduled` (`pre`), `in_play` (`in`) or `completed` (`post`). ESPN reports a postponed or cancelled game as `post` with `completed: false` and a 0–0 score, so the app stores it as `completed` at 0–0 and grades picks on it: every Under wins and spreads grade against 0–0. `models.GameStatePostponed` exists but is never assigned.

A second gap, found while settling this: odds are fetched only until the week's Locked Line takes effect, so a game ESPN adds to a week after that (a same-week replay of a postponed game) never gets a line. Picks on it would stay pending forever and zero the member's Daily Parlay.

**What ESPN sends** (fetched 2026-12-17, every regular-season scoreboard 2000–2026, 6,994 events). Only four status names occur:

| Case | ESPN event | `type.id` / `name` | `state` | `completed` | Scores |
|---|---|---|---|---|---|
| Cancelled: 2022 Wk 17 BUF @ CIN | 401437947 | 5 / `STATUS_CANCELED` | `post` | `false` | 0–0 (real score at suspension was 7–3) |
| Postponed: 2014 Wk 12 NYJ @ BUF (snow) | 400554331 | 6 / `STATUS_POSTPONED` | `post` | `false` | 0–0 |
| Postponed: 2017 Wk 1 TB @ MIA (Irma) | 400951581 | 6 / `STATUS_POSTPONED` | `post` | `false` | 0–0 |
| Normal final | — | 3 / `STATUS_FINAL` | `post` | `true` | real |
| Not yet played | — | 1 / `STATUS_SCHEDULED` | `pre` | `false` | 0–0 |

- A postponed game that is replayed comes back as a **new event id** (2014: 400607990 in the same week 12; 2017: 400981391 in week 11). The original stays as a `STATUS_POSTPONED` shell on its first week.
- Short-notice moves (2020 COVID: NE–KC Sun→Mon, BAL–PIT Thanksgiving→Wed, BUF–TEN to Tue; 2021 Wk 15) show only a normal `STATUS_FINAL` on their new date. ESPN keeps the event and changes its date, with no postponed status.
- No event carries `STATUS_SUSPENDED` or `STATUS_DELAYED`. What BUF–CIN showed live on the night is unknowable now: ESPN serves only its final `STATUS_CANCELED` record.
- `ESPNStatusType` already decodes `name` and `completed`; neither feeds `convertGameState`.

**What to build** (club rules in GLOSSARY.md: **Void**, **Game Day**, **Locked Line**, **Pick Alert**):

- **Store the real state.** `convertGameState` takes `STATUS_POSTPONED` to `postponed` and `STATUS_CANCELED` to a new `models.GameStateCancelled` (`"cancelled"`). A game is `completed` only when ESPN says `post` **and** `completed: true`. A `post` with `completed: false` under any other name is logged as a warning and the game keeps its previously stored state. Both new states are past Kickoff (`PastKickoff` is already "not `scheduled`"), so picks on them lock.
- **Void.** Add `models.PickResultVoid` (`"void"`). When a game becomes `postponed` or `cancelled`, every pick on it is set to `void`, the same way completion grades them today. The SSE handler's state-change branch ([sse_handler.go:861](../../../handlers/sse_handler.go#L861)) currently resets picks to pending for any non-completed state; postponed and cancelled must void instead. If the game later becomes `completed`, its picks grade normally.
- **Scoring.** A void pick scores like a push in `CalculateDailyParlayPoints` (counts toward the two-pick minimum, no point), and in `CalculateParlayPoints` too so the two paths can't disagree. Scoring triggers that wait for every game in a day or category to be `completed` (`checkAndTriggerScoring` and its kin) treat `postponed` and `cancelled` as settled, or that day never scores.
- **Moved games.** No change: picks follow the game to the Game Day of its new posted start time, which is what `GroupPicksByDay` already does. Pin it with a test.
- **Off the board.** Once a week's Locked Line has taken effect, a game in that week with no odds cannot be picked: the pick service refuses it the way it refuses a game past Kickoff (site names it as not saved, `set_pick` returns `refused` with a reason), and the pick form disables it. Before the Locked Line, picking a game whose odds aren't posted yet behaves as today.
- **Pick Alert.** A void pick counts toward the two picks. Check that the reminder's pick count doesn't filter by result.
- **Display.** A void pick reads "Void" (its own CSS class, styled like a push); a postponed or cancelled game reads "Postponed" / "Cancelled" (`getGameStatusDescription` already has Postponed). MCP returns `void` as the pick result and `cancelled` as a game state, and the `state` jsonschema text in [get_today.go:52](../../../mcpserver/get_today.go#L52) lists it.
- **Analytics and standings** leave void picks out of win/loss records, as they do pushes.
- An Admin Correction on a postponed or cancelled game works as on any started game: it can change or remove the pick, and a pick it (re)makes on that game is graded `void` at once.

**Out of scope:** seasons before 2025 keep their imported results. The flex-game placeholder start time is ticket 15.

**Blocked by:** None (can start immediately)

**Status:** resolved

- [x] The ticket records what ESPN's scoreboard sends for a postponed and a cancelled game (state, status name, `completed`)
- [x] The owner has decided how a pick on such a game grades, and GLOSSARY.md says so
- [x] ESPN `STATUS_POSTPONED` / `STATUS_CANCELED` events are stored as `postponed` / `cancelled`, never `completed`; a `STATUS_FINAL` event is still `completed` (unit test on `convertGameState`, decoding the real events in [services/testdata/espn/](../../../services/testdata/espn/))
- [x] Every `IsCompleted()` caller is checked for postponed and cancelled games, and each one that changes is listed in the Comments
- [x] When a game with picks becomes postponed or cancelled, its picks are stored `void`, and a member's Daily Parlay with one void and one winning pick scores 1 (Seam 3)
- [x] A postponed game that later becomes `completed` grades its picks on the result (Seam 3)
- [x] A day whose only unsettled game is cancelled still scores (Seam 3)
- [x] A pick on a game whose start time moves to another Game Day is scored in that Game Day's parlay (unit test on `GroupPicksByDay`)
- [x] A pick on a game with no odds after its week's Locked Line is refused on the site and through `set_pick`; before the Locked Line it is accepted (Seam 3)
- [x] Void picks show "Void" on the site and `void` through MCP
- [x] `scripts/check.sh` and `scripts/smoke.sh` pass

## Comments

**Decisions settled 2026-12-17** (grilling, owner agreed):

1. A pick on a game ESPN marks postponed or cancelled is **Void**. That includes a suspended game that ends up cancelled (BUF–CIN).
2. A Void pick scores like a Push: it counts toward the two-pick minimum and earns no point. Members see "Void".
3. The app voids automatically from ESPN. The admin can still change or remove a Void pick through an Admin Correction.
4. A game moved to a new date (same game, new start time) keeps its picks, and they score on its new Game Day.
5. A game added to a week after its Locked Line has taken effect is off the board: shown, not pickable.
6. A Void pick counts toward the Pick Alert.
7. Glossary: added **Void**. **Game Day** says a moved game takes its picks with it, **Locked Line** says a late-added game has no line and can't be picked, **Pick Alert** says a Void pick counts.

**Decided without asking.**

- A game suspended mid-play that later resumes grades on its real final score whenever it finishes, and its Game Day stays pending until then. It is void only if ESPN marks it postponed or cancelled. ESPN's record has no such case.
- Seasons before 2025 keep their imported results. The void rule applies to games the app grades from ESPN.
- A void pick reads "Void"; a game reads "Postponed" or "Cancelled". MCP returns `void` and `cancelled`.
- Void picks are left out of win/loss records in analytics and standings, as pushes are.
- A `post` event with `completed: false` and a status name other than postponed or cancelled keeps its stored state and logs a warning, rather than being graded or voided.
- "Off the board" is judged as "no odds once the week's Locked Line has taken effect", so picking a game before its odds post behaves as today.
- If ESPN later reports a postponed or cancelled game as final, its picks grade on that result. That is how an ESPN mistake corrects itself, with no admin step.

**Built 2026-12-17.**

- **ESPN state.** `convertGameState` stores `STATUS_POSTPONED` as `postponed` and `STATUS_CANCELED` as the new `cancelled`. A `post` event is `completed` only when ESPN marks it completed, whatever its status name, so an overtime final still grades. Any other unfinished `post` status logs a warning and keeps the game's stored state. The updater, the first-boot loader and demo mode all resolve it through `keepStoredStateWhereUnknown`.
- **Void.** `models.PickResultVoid` (`"void"`). `Game.VoidsPicks()` (postponed or cancelled) and `Game.IsSettled()` (completed or voids picks) live in `models`. `CalculatePickResult` returns void for a called-off game. The SSE handler's state-change branch grades any settled game and resets only `in_play`/`scheduled` games to pending. An Admin Correction grades every pick it makes on a started game at once, so a pick it makes on a called-off game is void.
- **Scoring.** `CalculateDailyParlayPoints` and `CalculateParlayPoints` score void like push. The live daily scorer had its own copy of the rule (`ParlayService.calculateDayParlayScore`); it now calls `models.CalculateDailyParlayPoints`, so the two can't disagree. The scoring triggers (`checkAndTriggerScoring`, the updater's `checkForCompletedWeeks` / `checkForCompletedParlayCategories`) wait for games to settle rather than complete.
- **Off the board.** `models.IsOffTheBoard(game, weekGames, now)`: no line once the week's Locked Line has taken effect. The pick service treats such a game like one past Kickoff: incoming picks are ignored and returned, stored ones stay. The site disables it on the pick form and says "Not saved, no line: …". `set_pick` and `remove_pick` refuse it with a reason. The admin can still pick it. `PickService` and `PickManagementHandler` each gained a clock (`SetClock`), defaulting to `time.Now`.
- **Display.** A void pick reads "Void" in its own `void-pick-class`, styled like a push. Game rows read "Postponed" / "Cancelled". MCP returns `void` and `cancelled`, a Daily Parlay of only pushes and voids reads `push`, and the server instructions and `get_my_picks` say a void pick scores like a push. The dashboard's message on clicking a disabled game now covers both reasons.
- **Analytics** skip void picks the way they skip pending ones. Cancelled games sort with postponed ones, after finals, in the game list; before, a cancelled game would have sorted above live games.
- **Pick Alert.** No change needed. `get_today` and `PickReminderService` both count every pick regardless of result.
- **Seams added beyond the acceptance list:** a unit test on the background updater's completion checks (`services/background_updater_test.go`); a Seam 3 update cycle with ESPN stood in by an `httptest` server (`services/update_cycle_test.go`, reaching unexported hooks through `services/export_test.go`, since this package's own tests can't import `mongotest`); a unit test on the analytics page's member records (`handlers/analytics_void_test.go`); render tests on the real templates (`handlers/void_display_test.go`).

**`IsCompleted()` audit.** Changed: `handlers/sse_handler.go` (state-change grading → `IsSettled`), `PickService.ProcessGameCompletion` (accepts settled games), `checkAndTriggerScoring` and the updater's two completion checks (→ `IsSettled`), `writeWeekPicks`' correction grading (`IsCompleted() || IsInProgress()` → `PastKickoff()`), `ResultCalculationService.CalculatePickResult` (void first). Left as they are, correctly: analytics point differentials and team/league line stats and `odds_detail_handler` (they want real results, so called-off games stay out); `Game.Winner` / `SpreadResult`; `ResultCalculationService.ProcessGameCompletion` / `ProcessAllCompletedGames` (legacy import only, out of scope); `touchesFinalGame` in `writeWeekPicks` (see below); `ValidatePickAgainstGame` (no callers); `mock_background_updater.go`, `legacy_import.go`.

**Mutations.** [13-postponed-and-cancelled-games.mutations](13-postponed-and-cancelled-games.mutations): 29 of 29 rules guarded. Ticket 10's file was updated for the moved code: 16 of 16 guarded. The 12 template branches (the Void label in 8 pick-value blocks of `dashboard.html`, Postponed and Cancelled in 2 blocks each of `partials/games.html`) can't go in a mutations file: templates are read from disk, where `go test -overlay` doesn't reach. Each was broken by hand, one at a time, and the render tests failed every time.

Not guarded, because no test can catch them:
- `touchesFinalGame` stays on `IsCompleted()`. Switching it to `IsSettled()` can't change a member's points: a void pick only moves points beside a win, a win is always on a final game, and in a correction a stored or added pick on a final game already sets it.
- `keepStoredStateWhereUnknown` in `DataLoader` and `DemoGameService`: their odds fetch goes to a fixed ESPN address, so a test would contact ESPN.
- "Cancelled" in `PickService.getGameStatusDescription` reaches only logs and `PickDescription`, which nothing renders.
- MCP description text, the dashboard click message, and the CSS.

**Deploy notes.**
- No new collections, indexes, endpoints, `.env` settings or startup steps. Games gain a new stored state value, `cancelled`.
- Nothing is retroactive. The dev copy of ops has no 2026 game without a line and no 0–0 `completed` game. If ESPN marks a stored game postponed or cancelled, the next sync re-stores it, the change stream fires, and its picks are voided and scored like any state change.
- New failure modes:
  - An unknown unfinished ESPN status fails closed: the game keeps its stored state, nothing is graded, and a warning is logged.
  - The off-the-board check fails closed: if ESPN's odds feed were down for a whole week until its Locked Line, every game of that week would be off the board and members couldn't pick. The admin can still pick through an Admin Correction. Odds stop updating at the Locked Line, as before.

**Open decisions.**
- **Club rule: a pick on a game that never gets a line.** A pick made before the Locked Line on a game whose line hasn't posted stays pending if the line never posts. The game is off the board, so the member can't remove the pick, and it zeroes that Daily Parlay. Options: leave it (the admin fixes it through an Admin Correction); let members remove such a pick; or grade picks on a game with no line as Void.
- **Club rule: is "off the board" a glossary term?** Members see "no line" on the site; code and tests say "off the board" (`IsOffTheBoard`), which GLOSSARY.md doesn't define. Add it under Locked Line, or rename the code to "no line".
- **Decided without asking.**
  - A game ESPN reports `post`, not completed, under an unknown status name, with no state stored yet (only on a first-boot season load), is stored `scheduled`, so it is open to picks until ESPN reports it properly. ESPN's record since 2000 has no such event.
  - A called-off game shows its 0–0 score beside "Postponed" / "Cancelled" in the game list.
  - Pick visibility is unchanged: picks on a postponed or cancelled game are revealed at the game's time-based Reveal Time, like a scheduled game's.
  - Void picks are left out of the analytics page's records entirely (totals and win %), as pending picks are. Pushes still count as pushes.
  - `AnalyticsService` has no callers, so it was left alone.
  - A category whose games were all called off now triggers scoring (it scores 0). Before, the trigger also needed one completed game.
  - `remove_pick` refuses a game off the board, as it refuses one past Kickoff.
  - A Daily Parlay of only pushes and voids reads `push` through MCP.
  - The pick form shows an off-the-board game disabled, with its blank line, and no extra label.
- **Follow-ups (smells the review flagged, left for now).** "Push or void" is checked in four places; a `Pick.ScoresLikePush()` would give one source. The pick form and the pick service each hold a clock, and tests must set both. `ProcessGameCompletion` now also voids picks, so its name undersells it.

**Open decisions settled 2026-12-17** (grilling, owner agreed):

1. A pick made before the Locked Line on a game whose line never posts stays pending, and the admin fixes it through an Admin Correction if it ever happens. No code change: the owner judged it never happens.
2. GLOSSARY.md gains **Off the board**, under Locked Line: a game with no line once its week's Locked Line has taken effect, which can be picked only through an Admin Correction. The code keeps `IsOffTheBoard`, and the site keeps saying "no line".

**Retro 2026-12-17.** `scripts/mutate.sh` now mutates templates in place, so the template rules joined the mutations file: 35 of 35 guarded. The dashboard's 8 Void branches test one `$void` set at the top of each pick-item template. Ticket 16 files the live scorer grouping by weekday, found while pointing it at the shared rule.
