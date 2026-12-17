# 11: `get_today` reports the Locked Line status

**What to build:** A club member's agent asks `get_today` and learns whether the lines it sees are the ones every pick will be graded against. Today's Game Day and the `next_game_day` block each carry their week's `line_locked` and `line_locks_at`, the same pair `list_games` and `set_pick` already return. The text summary says whether that week's lines are locked or when they lock, in the wording `list_games` uses.

Found while testing ticket 07: at 11:17 PM PT on a Wednesday, an agent told the club member "the line can still move until the week's Locked Line takes effect". Week 15's lines had locked at 10:00 PM. `get_today` gave it nothing to go on, so it guessed. A Tuesday outlook is where the other half pays off: "lines lock tomorrow at 10 PM" is worth saying before a member picks.

See [spec.md](../spec.md): Tools (`get_today`, `list_games`), Server instructions. Uses glossary terms **Locked Line**, **Game Day**.

**Blocked by:** None (can start immediately)

**Status:** resolved

- [x] Today's Game Day reports `line_locked` and `line_locks_at` for its week, computed by the same Locked Line rule `list_games` uses, never from the calendar
- [x] `next_game_day` reports the same pair for its own week, which may differ from today's week
- [x] The text summary states the lock (locked, or when it locks) for the Game Day it describes, phrased as `list_games` phrases it. It never presents a spread or total as locked before the lock
- [x] The tool description and output schema describe both fields
- [x] Seam 1 tests with "now" fixed in Pacific time: today's Game Day before and after its week's lock, a `next_game_day` in a week that hasn't locked while today's has (or the reverse), and the summary text in each case
- [x] The spec's `get_today` bullet lists the two fields

## Comments

**Built (Claude, 2026-12-17).**

- **`get_today`** ([get_today.go](../../../mcpserver/get_today.go)). Each Game Day block, both `game_day` and `next_game_day`, now carries `line_locked` and `line_locks_at` for its own week. `buildGameDay` takes the season's games and applies the Locked Line rule to the whole week, never just the Game Day's games, because a week's lock depends on its first game. The text summary ends with the week's lock sentence in `list_games`' wording ("Lines locked …" or "Lines lock …; until then spreads and totals can still move."). The tool description names both fields and the lock timing, and repeats that making a pick does not lock a line.
- **Shared lock helper** ([list_games.go](../../../mcpserver/list_games.go)). `weekLineLock(week, seasonGames, now)` returns a `lineLock` (locked, at) whose `describe()` is the summary sentence. It replaces the same three lines in `list_games`, `set_pick` and `get_today`. `describeLock` is gone. The code review flagged the duplication.
- **Spec.** The `get_today` bullet lists the two fields.
- **Tests, Seam 1** ([get_today_test.go](../../../mcpserver/get_today_test.go)):
  - today's Game Day locked, with the summary sentence
  - `next_game_day` a minute before the lock and after it (the ticket-07 Wednesday 11:17 PM case)
  - a Tuesday outlook into an open week after the previous week has locked, and the day before a locked next Game Day
  - a Wednesday opener: open at Tuesday 11:59 PM, locked from 12:00 AM on its own Game Day
  - a later Game Day sharing its week's earlier lock
  - a game moved to a Wednesday after the rest of its week played (the 2020 Steelers–Ravens shape), reported locked since the week's lock, not a Tuesday 11:59 PM lock of its own
  - the output schema and description declare both fields
- **Mutations** ([11-get-today-reports-locked-line-status.mutations](11-get-today-reports-locked-line-status.mutations)). 10 rules, all `KILLED`: the lock is worked out from the whole week; it is checked against now and against the Game Day's own week; the locked status and lock time are reported, the time in Pacific; the summary states the lock, words an open line as open, and uses the lock time; the description names the fields.
- `scripts/check.sh` passes. `scripts/smoke.sh` passes, and against dev `get_today` ends with "Lines locked Wed Dec 16, 10:00 PM PT; every pick this week is graded against the Locked Line."
- Code review: Standards found no hard violations. Spec found every requirement met. It showed that the mutant I had first called equivalent (`IsLineLocked` over the Game Day's games alone) is not equivalent when a game has been moved within its week. The moved-game test now kills it, and the shared helper means status and time can no longer drift apart. I also applied: the shared helper, a plain `if` in place of a `map[bool]string` in a test, and the lock timing in the description.

**Deploy notes.** Nothing new reaches ops: no collections, indexes, endpoints, `.env` settings or startup steps. `get_today`'s output gains two fields per Game Day, an additive change to the structured content and a new last sentence in the text summary. No new failure path: a Game Day always has games, so its week always has a lock time.

**Open decisions.**

1. **Today's Game Day is always locked.** The lock falls on a day before the week's first kickoff, and every Game Day of the week is on or after that kickoff's date, so `game_day.line_locked` is always `true`. The ticket's test case "today's Game Day before … its week's lock" can't happen. The tests pin the closest edge instead (a Wednesday opener at 12:00 AM). The field stays for a consistent shape, and the description says "Today's Game Day is always past its week's lock; next_game_day's week may not be." That sentence goes beyond the ticket.
2. **"Every pick this week" on `next_game_day`.** The shared sentence says "this week" even when `next_game_day` is in the following week ("Next Game Day: Friday 2026-12-25 (week 17): … Lines locked …; every pick this week is graded …"). The ticket asked for `list_games`' wording, so I kept it. "that week" or "week 17" would read better there.
3. **Lock sentence placement.** It comes last in the summary, after the Pick Alert, so the alert stays next to the pick count.
4. **The shared helper touched `list_games` and `set_pick`.** It is behaviour-preserving, and their existing lock tests pass. It goes beyond the ticket's scope.
5. **Hidden summary state on the wire type.** `GameDay` carries an unexported `lock lineLock` field so the summary can phrase the lock without re-parsing `line_locks_at`. It never reaches JSON or the schema. Passing it beside the `GameDay` would remove it, at the cost of a wider `describeGameDay`.


**Open decisions settled 2026-12-17** (grilling, owner said yes to all):

1. `line_locked` stays on both Game Day blocks for one shape. The description keeps "Today's Game Day is always past its week's lock; next_game_day's week may not be."
2. The shared lock sentence names its week everywhere: "Lines locked Wed Dec 23, 10:00 PM PT; every pick in week 17 is graded against the Locked Line." This changes `list_games`, `set_pick` and `get_today` alike. `lineLock` carries its week, and a new mutation ("summary names the lock's week") is KILLED.
3. The lock sentence stays last in `get_today`'s summary, after the Pick Alert.
4. The `weekLineLock` helper stays shared by the three tools.
5. The unexported `lock` field stays on `GameDay`.

No glossary or ADR changes. The glossary's **Locked Line** already says it freezes before the week's first game, which is why today's Game Day is always locked.
