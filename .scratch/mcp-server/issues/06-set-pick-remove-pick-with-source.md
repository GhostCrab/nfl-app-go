# 06: `set_pick` / `remove_pick`, with pick `source`

**What to build:** An agent can act on a club member's picks:

- **`set_pick(game_id, pick_type, side)`** makes or switches a spread pick or an over/under pick on any game this season that hasn't kicked off. It returns `created`, `changed` or `unchanged`, with the previous and current pick, a sentence like "Changed DET @ KC spread pick from DET to KC", and the week's line lock status (`line_locked` and `line_locks_at`, the same pair `list_games` returns).
- **`remove_pick(game_id, pick_type)`** removes a pick from an unstarted game.

Picks on started games are refused with a clear reason. Every other pick the member has that week, especially locked ones, is untouched. Writes go through the existing "replace picks for scheduled games" service path, so the change appears on everyone's open dashboards through the change stream and scores identically to a site pick.

Every pick now records `source`: `agent` from MCP and `web` from the site's submission. Existing picks without the field read as `web`. `source` is never displayed or returned to other members.

See [spec.md](../spec.md): Writes go through the existing path, Schema changes, Tools (`set_pick`, `remove_pick`). Uses glossary terms **Spread Pick**, **Over/Under Pick**, **Locked Line**.

**Blocked by:** 01 (Locked Line time), 02 (Tracer bullet), 05 (Mongo test harness)

**Status:** ready-for-agent

- [ ] At most one spread pick and one over/under pick per game per member. Setting an existing type switches it. Repeating a request returns `unchanged`
- [ ] Kickoff lock: set or remove on a non-scheduled game is refused, with the reason in both structured and text output
- [ ] An unknown game, a game outside the current season, or an invalid side (a team not in the game, or over/under on a spread pick) returns a clear error
- [ ] The legacy team-ID encoding (98/99 for under/over) stays the storage format, decoded only through the existing helpers (`DeterminePickTypeFromLegacyTeamID`, `OverUnderSideFromLegacyTeamID`)
- [ ] Team abbreviation ↔ ESPN team ID lives in one `models` function, with the WAS/WSH alias, used by `mcpserver` in both directions (`get_today`'s side decoding switches to it). Moving the four older private copies onto it is out of scope
- [ ] Seam 1 and Seam 3 fixtures in `mcpserver` name teams through that `models` function (for example the ID for `"LAR"`), not literal team IDs. Ticket 03 found a constant named `larTeamID` holding SEA's ID
- [ ] Pick gains `source`. The site submission path sets `web`, the MCP path sets `agent`, and a missing field reads as `web`. It isn't rendered anywhere or returned by `get_club_picks`
- [ ] `set_pick` is annotated non-read-only and idempotent. `remove_pick` is annotated non-read-only
- [ ] Seam 1 tests cover created/changed/unchanged/removed/not_found, kickoff refusals, the one-per-type rule, line lock status in the response, and that writes carry `agent`
- [ ] Seam 3 tests (test harness) cover `source` persisted and defaulted, picks on started games preserved, and the rest of the week left intact after a set or remove
  - Ticket 05 deferred to here: Seam 1's `fakeClub.addPick` and Seam 3's `pick`/`seedPicks` build picks the same way. Once the write tests show what a shared fixture builder needs, consolidate them.
- [ ] Manual check by the owner: an agent pick appears live on an open dashboard
