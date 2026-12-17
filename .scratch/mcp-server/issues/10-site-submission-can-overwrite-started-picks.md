# 10: Picks lock at Kickoff for every caller

**What's wrong:** `PickService.UpdateUserPicksForScheduledGames` treats the game of every incoming pick as replaceable, whether or not that game is still scheduled. The site's submission handler passes along whatever the form posts. Today only the form itself stops a club member from changing a locked pick, because it disables started games. A hand-crafted POST to `/submit-picks` with a pick on a game that has kicked off would replace the stored pick on that game, and could change its result.

The MCP path is not affected: `mcpserver.ServiceClubData.ReplaceScheduledPicks` drops picks on games that are no longer scheduled before it writes (ticket 06, open decision 5).

**What to build:** The Kickoff lock moves into the pick service, so every write path gets it. A pick on a game can be made, changed or removed only before the game's **Kickoff**, which means while its reported state is `scheduled`. The posted start time plays no part in it. The club's admin keeps a separate, named way to make an **Admin Correction** after Kickoff. See the glossary for both terms.

- One `models.Game` method answers whether the game is past Kickoff (its reported state is no longer `scheduled`). The service lock, the pick form and `set_pick`'s `lockedReason` all call it.
- `UpdateUserPicksForScheduledGames` reads the week's games itself through `gameRepo`, and its `gameMap` parameter goes. It ignores incoming picks on games past Kickoff, so their stored picks stay as they were, and it returns the games it ignored.
- A separate method (for example `CorrectUserPicks`) shares the internals and skips the lock. It keeps today's immediate result calculation for picks on started games and the `MemoryParlayScorer` re-score for completed ones. Only the admin branch of `/submit-picks` calls it.
- The pick form locks each game by its reported state, not `game.Date` (`canSubmitPicksArray`). The handler's week-level `canSubmitPicksForWeek` check goes, because the service lock covers it.
- A site submission saves the picks on unlocked games and names the skipped games in its success message, rather than counting them as saved.
- `ServiceClubData.ReplaceScheduledPicks` drops its own scheduled-state filter. `set_pick`'s `lockedReason` and its `storedAfterWrite` read-back stay as they are.
- `PickService.CreatePick` and `PickService.ReplaceUserPicksForWeek` have no callers and write without the lock: delete them. The legacy importer's direct repository writes are untouched.
- The CODING_STANDARDS "Pick writes" bullet says the service enforces Kickoff and admin goes through the correction method. Callers no longer have to filter.
- A new CODING_STANDARDS rule for the reviewer: Kickoff is judged only through that `models.Game` method. A `game.Date` comparison means the posted start time, which only Reveal Time, Game Day grouping and Pick Alert use.

**Out of scope:** Reveal Time keeps the posted start time for Wednesday and Monday games, Game Days stay grouped by posted date, and Pick Alert timing is unchanged.

**Blocked by:** None (can start immediately)

**Status:** resolved

- [x] A site submission carrying a pick on a game past Kickoff leaves the stored pick on that game as it was, and the response names that game as not saved
- [x] A pick on a game whose posted start time has passed but whose reported state is still `scheduled` is accepted
- [x] An Admin Correction can still make, change and remove picks on started and completed games, and a change on a completed game re-scores the member's Daily Parlay
- [x] The pick form disables a game by its reported state
- [x] MCP `set_pick` / `remove_pick` behave as before, including `refused` when a game kicks off between the read and the write
- [x] `CreatePick` and `ReplaceUserPicksForWeek` are gone, and `UpdateUserPicksForScheduledGames` no longer takes a game map
- [x] Database-backed tests (`mongotest`) cover the lock in the service and the admin bypass
- [ ] Manual check by the owner: submitting picks from the site before and after a game kicks off, and an admin correction

## Comments

**Decisions settled 2026-12-17** (grilling, owner agreed):

1. The lock follows the reported game state only. During a weather delay, members can pick on the site after the posted time, the same as agents can today.
2. The lock lives in `UpdateUserPicksForScheduledGames`, not in the handler, so every caller gets it.
3. Admin Corrections stay deliberately possible, through their own method rather than a boolean argument.
4. A refused pick doesn't fail the whole submission: the rest save, and the skipped games are named.
5. The service reads game states itself rather than trusting the caller's map.
6. MCP's read-back stays for now and could switch to the service's returned list later.
7. The unused unlocked write methods are deleted in this ticket.
8. Glossary: added **Kickoff** and **Admin Correction**. Reveal Time, Game Day and Pick Alert now say "posted start time" where the code uses `game.Date`, so "Kickoff" has one meaning.

**Built (Claude, 2026-12-17).**

- **`models.Game.PastKickoff`** ([game.go](../../../models/game.go)): true once the reported state is no longer `scheduled`. The service lock, the pick form, `set_pick`'s `lockedReason` and `get_today`'s unstarted-game count all call it.
- **Pick service** ([pick_service.go](../../../services/pick_service.go)). `UpdateUserPicksForScheduledGames(ctx, member, season, week, picks)` reads the week's games through `gameRepo`. Only games before Kickoff are replaceable. It ignores incoming picks on games past Kickoff and returns those games, ordered by posted start time. `CorrectUserPicks` shares the internals (`writeWeekPicks`) and treats every game of the week as replaceable. It grades picks on games under way or final at once, and re-scores the member's week in `MemoryParlayScorer` when a change touches a final game, whether by an incoming pick or a stored one it removes. `CreatePick` and `ReplaceUserPicksForWeek` are deleted.
- **Site** ([pick_management_handler.go](../../../handlers/pick_management_handler.go)). The admin branch of `/submit-picks` calls `CorrectUserPicks`, and the member branch calls `UpdateUserPicksForScheduledGames`. The week-level `canSubmitPicksForWeek` check is gone. The HTMX reply counts only picks saved and names the rest: "✓ Saved 1 pick. Not saved, already kicked off: LAR @ SEA." The form disables each game by `PastKickoff`.
- **MCP** ([service_club_data.go](../../../mcpserver/service_club_data.go)). `ReplaceScheduledPicks` passes every pick through, with no filter of its own. `lockedReason` and `storedAfterWrite` are unchanged apart from calling `PastKickoff`.
- **`WeeklyPicks.ReplacePicksForScheduledGames`**: its game-set parameter is renamed `replaceableGameIDs`, since a correction replaces started games too (from the review).
- **Docs.** CODING_STANDARDS "Pick writes" now says the service enforces Kickoff and the admin goes through `CorrectUserPicks`. A new rule says Kickoff is judged only through `PastKickoff`. The CLAUDE.md data-model bullet now matches.
- **Tests, Seam 3** (mongotest):
  - [pick_lock_test.go](../../../services/pick_lock_test.go): a pick on a game past Kickoff leaves the stored pick and is returned. A pick past the posted start time on a game still `scheduled` is accepted. A correction makes, changes and removes picks on games under way and final. A correction re-scores after changing a pick to a loss, removing picks while Monday is unfinished, and adding picks on final games. Picks on games outside the week are ignored and not reported.
  - [pick_lock_mongo_test.go](../../../handlers/pick_lock_mongo_test.go), the first handler tests, over real templates: a hand-crafted POST is refused on the game under way and the reply names it, the form disables by state, and the admin's submission corrects a started game.
  - The existing MCP tests (`refused`, kicking off between read and write, Source kept on a site save) pass unchanged apart from the new signature.
- **Fixture change.** `seedWinningSunday`'s games gained a pick'em line. A completed game with no line grades pending, which let a re-score test pass for the wrong reason (a pending pick, not a loss). That test now also asserts NE is stored as a loss.
- **Mutations** ([10-site-submission-can-overwrite-started-picks.mutations](10-site-submission-can-overwrite-started-picks.mutations)): 16 rules, all `guarded`. "Removing a pick on a final game re-scores" was first `unguarded`: `checkAndTriggerScoring` re-scores a category once all its games are final, which masked it. The test now keeps a Monday game scheduled.
- `scripts/check.sh` passes. `scripts/smoke.sh` passes.
- **Code review.** Standards: no hard violations. Applied two fixes from it: the parameter rename, and `savedPickCount` uses a set. Left alone: a `Game.Matchup()` helper for the repeated `"%s @ %s"`, the `canSubmitPicksArray` name, and test helpers repeated across packages. Spec: every requirement met except that the non-HTMX path doesn't name skipped games. It confirmed all three of my claims: games outside the week, results calculated only on corrections, and the direct re-score mattering only while a category is unfinished.

**Deploy notes.** Nothing new reaches ops: no collections, indexes, endpoints, `.env` settings or startup steps. Each pick write now reads the week's games once (one indexed find, a dozen or so documents). If that read fails, the write fails with "Error saving picks" (site) or a tool error (MCP), so it fails closed and writes nothing. A member submitting for a week whose games have all reached Kickoff now gets "✓ Saved 0 picks." where they used to get a 403.

**Decided without asking.**

- A pick on a game outside the requested week is ignored and logged, and is not reported as a game past Kickoff. A stored pick on such a game (one ESPN moved to another week) stays.
- The returned games past Kickoff are ordered by posted start time and listed once each, however many picks were sent on them.
- An Admin Correction replaces the member's picks on every game of the week with what the admin form posts. The admin form posts every game, checked as stored, so this is how a correction removes a pick on a started game.
- A correction re-scores the member's week whenever it touches a final game, including re-sending an unchanged pick on one. It broadcasts only if the points moved.
- The non-HTMX path of `/submit-picks` still redirects with `success=1` and names no games. The form posts through HTMX, so only a hand-made POST reaches it.
- A week whose games have all reached Kickoff gets "✓ Saved 0 picks." rather than a 403. The service lock covers it, and the form has disabled every game, so nothing is posted.
- `get_today`'s unstarted-game count also goes through `PastKickoff`, with no change in behavior.

**Open decisions.**

1. **A postponed game counts as past Kickoff.** `PastKickoff` is "no longer `scheduled`", as this ticket specifies, so a game ESPN reports `postponed` locks on the site and in MCP. The glossary defines Kickoff as the moment a game "is reported as under way", which a postponed game isn't. Before this ticket the site's form used the posted start time, so a postponed game with a future date was pickable there (MCP already refused it). Should a postponed game take picks, and should the glossary say so either way? (Club rule.)
2. **A correction can now remove picks on started games.** Before, a started game's stored picks survived any admin save that sent no pick for it. Now, unchecking them in admin mode removes them and re-scores the week. The ticket asks for this ("make, change and remove"); it's listed because the admin will notice it. (Club rule, admin override.)

**Open decisions settled 2026-12-17** (grilling, owner said yes to all):

1. `PastKickoff` stays "no longer `scheduled`", and the glossary's **Kickoff** is unchanged. The app never stores `postponed`: `convertGameState` maps ESPN's states to only `scheduled`, `in_play` or `completed`. A postponed game therefore reaches the lock as whatever ESPN's state says.
2. An Admin Correction can remove picks on games under way or final by leaving them unchecked. The member's week is re-scored.
3. How ESPN reports postponed and cancelled games, and how picks on them grade, is a follow-up: [13-postponed-and-cancelled-games.md](13-postponed-and-cancelled-games.md) (`needs-triage`).

No glossary or ADR changes.
