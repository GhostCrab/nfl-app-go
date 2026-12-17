# 11: `get_today` reports the Locked Line status

**What to build:** A club member's agent asks `get_today` and learns whether the lines it sees are the ones every pick will be graded against. Today's Game Day and the `next_game_day` block each carry their week's `line_locked` and `line_locks_at`, the same pair `list_games` and `set_pick` already return. The text summary says whether that week's lines are locked or when they lock, in the wording `list_games` uses.

Found while testing ticket 07: at 11:17 PM PT on a Wednesday, an agent told the club member "the line can still move until the week's Locked Line takes effect". Week 15's lines had locked at 10:00 PM. `get_today` gave it nothing to go on, so it guessed. A Tuesday outlook is where the other half pays off: "lines lock tomorrow at 10 PM" is worth saying before a member picks.

See [spec.md](../spec.md): Tools (`get_today`, `list_games`), Server instructions. Uses glossary terms **Locked Line**, **Game Day**.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] Today's Game Day reports `line_locked` and `line_locks_at` for its week, computed by the same Locked Line rule `list_games` uses, never from the calendar
- [ ] `next_game_day` reports the same pair for its own week, which may differ from today's week
- [ ] The text summary states the lock (locked, or when it locks) for the Game Day it describes, phrased as `list_games` phrases it. It never presents a spread or total as locked before the lock
- [ ] The tool description and output schema describe both fields
- [ ] Seam 1 tests with "now" fixed in Pacific time: today's Game Day before and after its week's lock, a `next_game_day` in a week that hasn't locked while today's has (or the reverse), and the summary text in each case
- [ ] The spec's `get_today` bullet lists the two fields
