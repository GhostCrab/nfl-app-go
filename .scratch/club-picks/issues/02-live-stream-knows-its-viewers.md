# 02: The live stream knows its viewers

**What to build:** Each `/events` connection carries a viewer (from ticket 01) and its own message numbers.

Do both halves of the member 0 fix here, in one commit: `HandleDatabaseChange` skips `UserID` 0, and `Handle` gives a Visitor `UserID` 0. Broadcasting member 0's saves while Visitors count as member 0 would send that member's hidden picks to every Visitor.

**Blocked by:** 01

**Status:** ready-for-agent

- [x] A Visitor's connection is a Visitor, and never receives member 0's hidden picks when member 0 saves
- [x] Member 0's saved picks reach member 0's open dashboard and, once revealed, everyone's
- [x] The dashboard in Admin Mode opens its stream in Admin Mode; asking for that without being the admin gives the ordinary viewer
- [x] With several connections open, each one receives consecutive numbers across saves, broadcasts and heartbeats
- [x] A message dropped because a connection's buffer is full still leaves a gap in that connection's numbers, so its page refetches
- [x] After a real gap the page refetches once and then carries on from the number it received

## Comments

**What was built (2026-12-21).** Each `/events` connection carries the `services.Viewer` that `viewerFromRequest` gives, and its own message numbers, from 1. Both halves of the member 0 fix are in one commit. A saved pick is filtered for each connection's viewer through `PickVisibilityService.FilterForViewer`, which `FilterVisibleUserPicks` now wraps. The dashboard opens its stream with `?admin=true` in Admin Mode. The page restarts its count when a stream opens, and moves it on when it sees a gap.

The shared queue and its processor are gone. `SSEClient.send` numbers a message and puts it on that connection's own buffer (100 messages, as before), under a lock, so messages arrive in number order.

**Every path that writes to an `/events` connection.** "Before" means the `club-picks` tip this ticket started from.

| Event | Carries | Goes to | Filtered by | Hidden picks? |
|---|---|---|---|---|
| `connection` | fixed text | the connection opening | nothing to filter | no |
| `heartbeat` | fixed text | everyone | nothing to filter | no |
| `user-section-updated` (`BroadcastPickUpdate`) | one member's section for a week: picks, or hidden counts by day | everyone, rendered per connection | `FilterForViewer` with the connection's viewer; an error sends nothing | no. Changed here: member 0's saves are now sent, a Visitor is no longer member 0, and Admin Mode sees all |
| `game-state-update` | one game's row: score, state, line | everyone | nothing to filter | no |
| `pick-item-updated` (`broadcastPickUpdatesForGame`) | every member's picks on the changed game | everyone | **nothing** | **leak, for 03** |
| `pick-state-updated` (`BroadcastPickStateUpdate`) | the same picks, described | everyone | **nothing** | **leak, for 03** |
| `parlay-scores-updated` | names and points of members with picks that week | everyone | nothing; the template shows no picks | no pick. It does show who has picked, as hidden counts already do |
| `pick-container-refresh` | every member's section | nobody: it fails to render, as before | `FilterVisibleUserPicks` as a Visitor; an error sends nothing | no |
| `visibility-change` | an empty message, when no refresh handler is set | nobody: `main` sets one | nothing to filter | no |

**The two leaks left for 03.** Both existed before, and neither their contents nor their audience changed: they went to every open connection, and still do.
- `pick-state-updated` goes out on a change of game state, so postponing or cancelling a game before its Reveal Time leaks its picks.
- `pick-item-updated` goes out on every game change the watcher passes on: a new state, score, quarter or status, or an inserted game. So it can leak on a scheduled game with no postponement (read in the code, not reproduced). 03's first acceptance line names only postponing and cancelling; its fix needs to cover this one too.

**Shared pieces for 03.** `SSEClient.Viewer` can key a map of renders, and `client.send(event, html)` sends one. In tests, `club.events(t)` ([live_stream_mongo_test.go](../../../handlers/live_stream_mongo_test.go)) serves the real `/events`: `open(t, path, id)` connects as a member or visitor, `save` stores picks and raises the change event, and `heard` returns everything a connection was sent, with no waiting on a timeout.

**Mutations.** [02-live-stream-knows-its-viewers.mutations](02-live-stream-knows-its-viewers.mutations): all 11 guarded. Two rules have none:
- `HandleDatabaseChange` ignoring a change that names no member (-1). Without the check nothing is sent either, because no such member is found; it only saves an error in the log.
- The page's gap handling, since the repo has no way to test page scripts.

**Checked.**
- The page's script in headless Chrome on the smoke app, with made-up message numbers. Before: one gap refetched on every later message. After: one refetch per gap, then none; a second gap within 3 seconds of a refetch is refetched when the 3 seconds are up; a reopened stream causes none.
- On the smoke app with the dev database, five streams were open while member 0 set and removed a pick on next Monday's game: a Visitor, a Visitor asking for Admin Mode, member 0, the admin, and the admin in Admin Mode. Each received messages 1 and 2. Only member 0 and Admin Mode received the pick.
- Not run: the race detector, which needs cgo.

**Deploy notes.** No new collections, endpoints, `.env` settings or startup steps. Dashboards open during the deploy keep the old script until they reload: they reset their count when the connection drops, so they carry on. No new failure exposes anything.

**Decided without asking.**
- A deleted picks document, which no longer says whose it was, updates nobody's section, as before. The watcher reports its member as -1.
- A gap noticed within 3 seconds of a refetch is refetched when that wait ends. It used to be skipped, and only the repeat refetching covered it.
- A page that loses its connection and reopens it doesn't refetch for that alone, as before.
- A browser that disconnects during a broadcast can no longer crash the app: the server used to close a channel the broadcast could still be writing to.

**Open club-rule questions.** None.

**Review fixes (2026-12-21).** The live stream tests no longer include a Visitor or a member asking for Admin Mode in every scenario. `TestOnlyTheAdminsStreamOpensInAdminMode` still covers the acceptance line, on `/events` directly.
