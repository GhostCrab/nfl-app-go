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

**Status:** ready-for-agent

- [x] The ticket records what ESPN's scoreboard sends for a postponed and a cancelled game (state, status name, `completed`)
- [x] The owner has decided how a pick on such a game grades, and GLOSSARY.md says so
- [ ] ESPN `STATUS_POSTPONED` / `STATUS_CANCELED` events are stored as `postponed` / `cancelled`, never `completed`; a `STATUS_FINAL` event is still `completed` (unit test on `convertGameState`, decoding the real events in [services/testdata/espn/](../../../services/testdata/espn/))
- [ ] Every `IsCompleted()` caller is checked for postponed and cancelled games, and each one that changes is listed in the Comments
- [ ] When a game with picks becomes postponed or cancelled, its picks are stored `void`, and a member's Daily Parlay with one void and one winning pick scores 1 (Seam 3)
- [ ] A postponed game that later becomes `completed` grades its picks on the result (Seam 3)
- [ ] A day whose only unsettled game is cancelled still scores (Seam 3)
- [ ] A pick on a game whose start time moves to another Game Day is scored in that Game Day's parlay (unit test on `GroupPicksByDay`)
- [ ] A pick on a game with no odds after its week's Locked Line is refused on the site and through `set_pick`; before the Locked Line it is accepted (Seam 3)
- [ ] Void picks show "Void" on the site and `void` through MCP
- [ ] `scripts/check.sh` and `scripts/smoke.sh` pass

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
