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

**Status:** ready-for-agent

- [ ] A site submission carrying a pick on a game past Kickoff leaves the stored pick on that game as it was, and the response names that game as not saved
- [ ] A pick on a game whose posted start time has passed but whose reported state is still `scheduled` is accepted
- [ ] An Admin Correction can still make, change and remove picks on started and completed games, and a change on a completed game re-scores the member's Daily Parlay
- [ ] The pick form disables a game by its reported state
- [ ] MCP `set_pick` / `remove_pick` behave as before, including `refused` when a game kicks off between the read and the write
- [ ] `CreatePick` and `ReplaceUserPicksForWeek` are gone, and `UpdateUserPicksForScheduledGames` no longer takes a game map
- [ ] Database-backed tests (`mongotest`) cover the lock in the service and the admin bypass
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
