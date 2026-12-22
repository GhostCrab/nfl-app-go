# 03: Live updates read club picks

**What to build:** Every live update that carries picks or Club Scores reads through the club picks module and is rendered per viewer. This closes the postponed-game leak and makes picks appear at Reveal Time without a reload.

Covers a saved pick, a game's score or state change, a graded game, Club Scores, and the Reveal Time refresh. The unused `visibility-change` fallback goes. `VisibilityTimerService` asks the module what was revealed since its last check, rather than reading 18 weeks of games every minute.

**Blocked by:** 01, 02

**Status:** ready-for-agent

- [x] Any change to a game before its Reveal Time sends its picks only to their owners and to Admin Mode: postponed, cancelled, a score, quarter or status change, back to scheduled after being reported in play, or deleted and reinserted (widened by 02's leak review, which reproduced it on a game that was never postponed)
- [x] At Reveal Time, an open dashboard on that week shows the revealed picks without a reload, still shows the viewer's own hidden picks, and stays on its week
- [x] A dashboard open on another week is unchanged by a reveal or a score update
- [x] A score update keeps members with no picks that week in Club Scores
- [x] If picks can't be judged, no picks are sent, on every path; a mutation that falls back to unfiltered picks when the read or filter fails is guarded on each, the saved-pick update included (unguarded after 02)
- [x] Every id a live update targets exists on the rendered dashboard, and every event has a listener
- [x] No handler can read other members' picks unfiltered: `PickService.GetAllUserPicksForWeek` is gone from its public methods. Re-scoring after a game asks the scorer for the week
- [x] Checked in a browser through `SMOKE_SERVE=1 scripts/smoke.sh`

## Comments

**What was built (2026-12-21).** Every live update with picks or Club Scores goes through `SSEHandler.sendClubWeek`. It reads the week from `ClubPicks` once per distinct viewer and sends the render only to connections with that viewer. If the read or render fails, that viewer is sent nothing. `ClubWeek` now also carries the week's `Games`, the ones its picks were judged by, so what is drawn matches what was judged.

- **A new state, a new start time or a new game** sends the week's sections, since each can reveal picks or hide them again. The change stream watcher now passes on start-time changes; it used to drop them.
- **A new score, quarter or status** sends only the rows on that game that each viewer may see.
- **Reveal Time**: `VisibilityTimerService` asks `ClubPicks.RevealedBetween` each minute and sends those weeks' sections. A check that fails is covered again by the next one.
- **Re-scoring after a game** uses the scorer's `CalculateAndStoreWeekScores`, which now keeps a member's score when it can't be recalculated.

**Every path that writes to an `/events` connection.** This replaces 02's table.

| Event | Sent when | Carries | Goes to | Filtered by | Hidden picks? |
|---|---|---|---|---|---|
| (a comment, no event) | a stream opens | `connected` | that connection | nothing to filter | no |
| `heartbeat` | every 30 seconds | fixed text | everyone | nothing to filter | no |
| `game-state-update` | any game change the watcher passes on | one game's row: teams, score, state, line | everyone | nothing to filter | no |
| `user-section-updated` | a member's picks change: a save, a removal or an Admin Correction, but not grading (see "Fixed after the leak review") | that member's section | everyone, rendered per viewer | `ClubPicks.Week` | no |
| `user-section-updated` | a game's new state or start time, a new game, a Reveal Time | every member's section | everyone, rendered per viewer | `ClubPicks.Week` | no |
| `pick-item-updated` | a game's new score, quarter or status | the rows on that game the viewer may see | everyone, rendered per viewer; nothing when they may see none | `ClubPicks.Week` | no |
| `parlay-scores-updated` | a week is re-scored | every member's name and points | everyone, rendered per viewer | `ClubPicks.Week` | no picks |

Gone: `connection` (now the comment), `pick-state-updated`, `pick-container-refresh` and `visibility-change`, with their listeners. The contract test now also fails on a listener no event uses.

**No unfiltered reads left for handlers, apart from 04's.** `GetAllUserPicksForWeek` is deleted and `GetAllPicksForWeek` is unexported. `PickService.GetPicksForAnalytics` is still public for analytics, which filters it; 04 removes it. `GetUserPicksForWeek` stays for the pick form and reminders, and the SSE handler no longer calls it.

**For 04.** Only analytics and `/mcp` still use `services.PickVisibilityService`, and only `FilterVisibleUserPicks` is left on it. `NewDashboardHandler` no longer takes it.

**Mutations.** [03-live-updates-read-club-picks.mutations](03-live-updates-read-club-picks.mutations): all 30 guarded. A fallback to unfiltered picks is guarded separately for a saved pick, a section refresh, a score change and Club Scores. Four of 02's mutations were rewritten for the new code, and one now runs the `/mcp` tests; all 11 are guarded. One rule has none (a second, `sendClubWeek` sending one update at a time, got its test in the review fixes below):
- The page's refetch when its stream reopens, since the repo can't test page scripts. Checked in Chrome.

**Checked in headless Chrome**, on the smoke app and the dev database, with four dashboards open: a Visitor and the member who had picks on week 16, the admin in Admin Mode on week 16, and a Visitor on week 15.
- Next Monday's game moved to 75 seconds ahead: still hidden from the Visitor. 21 seconds after its Reveal Time its two picks appeared, with no reload or refetch, and the page stayed on week 16.
- Kickoff, a score, and back to scheduled next Monday: the Visitor's rows updated, then became a hidden count again.
- A hidden Sunday game postponed: the Visitor saw no change. Its owner and the admin in Admin Mode saw Void.
- The Admin Mode page showed all 11 picks throughout and kept its controls.
- The week 15 page's HTML was identical after every step.
- The app restarted across a Reveal Time: each page refetched once when its stream came back, showed the picks, and kept its week.
- The dev games and picks were put back and compared equal to the copy taken before.
- Not checked in a browser: a proxy answering with an error while the app restarts. The HTMX extension then opens a new stream without the page's listeners (read in its code), so the page refetches at once and its watchdog reloads it 75 seconds later, as today.

**Deploy notes.** No new collections, endpoints, `.env` settings or startup steps. Dashboards already open during the deploy keep the old page: they still take saves, reveals and score rows, but Club Scores wait for a reload, because the id changed. The watcher passes on more game changes (start times), so an ESPN schedule sync that moves games refreshes open dashboards. The new failures send nothing, so they fail closed.

**Decided without asking.**
- A game moved so that its new Reveal Time is already past shows its picks at once. One moved to a later day hides them again on open pages, though members may have seen them.
- A game that reaches Kickoff before its Reveal Time shows its picks at Kickoff. If it goes back to scheduled, they are hidden again.
- A reveal reaches open pages within a minute of the Reveal Time, as the timer was built to do.
- A page whose stream drops and reopens refetches its week, so a reveal during a restart isn't missed. This replaces 02's decision not to.
- A reveal that can't be sent is tried again each minute until it goes out.
- A page keeps what it shows when an update can't be judged. It isn't blanked.
- Connections share a render only when their viewers are equal. The admin in Admin Mode and the admin outside it are different viewers.
- A game moved to another week: pages open on its old week keep what they showed until they reload, when its picks are withheld, as on any page load.
- Club Scores on a page showing another week no longer change, even though its season totals can. They update on the next load.
- An open page also shows a game's new start time as soon as it moves, though not its new place in the list.
- The page decides which section is "MY PICKS" by member ID, not by name, as live updates do.

- Saving the same picks again sends nothing to open dashboards. It used to resend that member's section.

**Fixed after the leak review (2026-12-21).** Calling off a hidden game, or putting it back to scheduled, sent every connection one extra `user-section-updated` per pick on it, naming the member. The picks in it were filtered, but the messages showed who had picked the game.
- **Cause**: grading writes each pick's result, which comes back as a change to that member's picks. The handler meant to skip those, but the watcher passed on which fields changed only for games, so the skip never fired. That was so before this ticket too.
- **Fix**: the watcher says what changed for picks as well, and the handler skips an update that doesn't write the whole `picks` list. That covers one that touched only results, and one that touched only `updated_at`: re-grading a pick that is already Void writes nothing else, so postponed to cancelled still leaked with the first half alone.
- **Every write of results**: grading (`ProcessGameCompletion`) and un-grading (`ResetPickResultsForGame`) both use `UpdateIndividualPickResults`, which writes results alone. A save or an Admin Correction writes the whole list, results included, so it still goes out. `UpdatePickResults`, which graded by writing the whole list, had no callers and is deleted.
- **Owners** still see Void, and pending again, from the sections the game's own change sends.
- **Tests**: [watched_changes_mongo_test.go](../../../handlers/watched_changes_mongo_test.go) goes through the real watcher, which hand-made events had bypassed. `StartWatching` now takes a context, so a test can stop it.
- Grading done outside the running app, as the legacy importer does, no longer refreshes open dashboards. It grades only completed games, and a reload shows the results.

**Club-rule questions, settled.**
- A Void pick on a game still hidden counts toward the two-pick minimum at once. A member with one win that day can go from 0 to 1 point in Club Scores before the game's Reveal Time, which shows they picked the called-off game. Decided by the owner (2026-12-21): the point shows immediately. The case is very unlikely, and members learning each other's picks matters little.

**Review fixes (2026-12-21).**
- **One update at a time is now tested.** The clock given to the services can hold an update after it has judged its picks: the test sends the reveal meanwhile, then lets the first go. Without the lock in `sendClubWeek` the late update hides the revealed pick again. It has a mutation.
- **Telling a save from grading is simpler.** A save or an Admin Correction always writes `picks` whole, and grading never does, so an update without that field is skipped. These are the only two writes to a stored week. The function and pattern that matched result fields are gone.
- `RevealedBetween` and the timer's `Check` no longer take a context they ignored.

**Covered by less after trimming.**
- First acceptance line: before a Reveal Time, tests now cover a score, a postponement, back to scheduled, and a move to a later day. Cancelled, a quarter or status change, and deleted and reinserted are tested no longer while hidden. They go through the same filtered read.
- "If picks can't be judged, on every path": tests now cover a saved pick and the refresh at Reveal Time, with a mutation each. The mutations for a score change and for Club Scores are removed. Every path still shares `sendClubWeek`, which sends nothing when the read fails.
- Who picked a called-off game: one set of picks and one change, postponing. The mutation for re-grading that changes no result is removed, since both cases are now one rule.
- Keeping a score when a re-score fails is tested in `services` instead.

**Known gaps.**
- The page's refetch when its stream reopens has no automated test, since the repo can't test page scripts.
- A reveal can miss a page rendered just before it whose stream opens just after. The window is about a second, and older than this branch. The picks show on the next update of that week or a reload.
