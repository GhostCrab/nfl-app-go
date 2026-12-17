# 06: `set_pick` / `remove_pick`, with pick `source`

**What to build:** An agent can act on a club member's picks:

- **`set_pick(game_id, pick_type, side)`** makes or switches a spread pick or an over/under pick on any game this season that hasn't kicked off. It returns `created`, `changed` or `unchanged`, with the previous and current pick, a sentence like "Changed DET @ KC spread pick from DET to KC", and the week's line lock status (`line_locked` and `line_locks_at`, the same pair `list_games` returns).
- **`remove_pick(game_id, pick_type)`** removes a pick from an unstarted game.

Picks on started games are refused with a clear reason. Every other pick the member has that week, especially locked ones, is untouched. Writes go through the existing "replace picks for scheduled games" service path, so the change appears on everyone's open dashboards through the change stream and scores identically to a site pick.

Every pick now records `source`: `agent` from MCP and `web` from the site's submission. Existing picks without the field read as `web`. `source` is never displayed or returned to other members.

See [spec.md](../spec.md): Writes go through the existing path, Schema changes, Tools (`set_pick`, `remove_pick`). Uses glossary terms **Spread Pick**, **Over/Under Pick**, **Locked Line**.

**Blocked by:** 01 (Locked Line time), 02 (Tracer bullet), 05 (Mongo test harness)

**Status:** resolved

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

## Comments

**Implemented 2026-12-16.**

What was built:

- **`models`.**
  - `Pick.Source` (`web` | `agent`) is stored as `source,omitempty` with `json:"-"`. `Pick.MadeBy()` reads a missing source as `web`.
  - `models.ESPNTeamID` / `models.TeamAbbreviation` ([team_id.go](../../../models/team_id.go)) are one table used in both directions, and `ESPNTeamID` accepts WAS for WSH. The four older private copies are untouched.
  - `models.OverUnderLegacyTeamID` encodes over/under as 99/98, beside the existing decoder.
- **Port and adapter.** `ClubData.ReplaceScheduledPicks(member, season, week, picks)`. `ServiceClubData` reads the week's games fresh and passes only picks on still-scheduled games to `PickService.UpdateUserPicksForScheduledGames`, which `main.go` now hands it. So a pick on a started game can never be overwritten, whatever the tool sends.
- **`set_pick` and `remove_pick`** ([set_pick.go](../../../mcpserver/set_pick.go)).
  - Both read the member's week, compute the new set and write it through the port.
  - `set_pick` returns `action` (`created`, `changed`, `unchanged`, `refused`), `previous`, `current`, `season`, `week`, `line_locked` and `line_locks_at`, plus a summary such as "Changed DET @ GB Spread Pick from GB to DET. Lines locked …".
  - `remove_pick` returns `action` (`removed`, `not_found`, `refused`) and `removed`.
  - `unchanged` and `not_found` write nothing.
  - After a write the tool re-reads the week. If the game kicked off before the write landed, the answer is `refused`, not a success that didn't happen.
  - Sides are case-insensitive, and a Washington pick matches WSH or WAS.
  - `pick_type` is an enum in the input schema.
  - Annotations: neither tool is read-only. Both are destructive, and `set_pick` is idempotent.
- **Site path.** The pick submission handler sets `Source: web`.
- **`get_today`** decodes sides through `models.ESPNTeamID` (`services.GetESPNTeamID` is no longer used in `mcpserver`).
- **Tests.**
  - `models`: the team table both ways, the WAS alias, unknown IDs (98/99 aren't teams), over/under round trip, a missing source read as web, and replace keeping the source of an unchanged re-submitted pick.
  - Seam 1 ([pick_tools_test.go](../../../mcpserver/pick_tools_test.go)):
    - created, changed (the other type on the game untouched), unchanged (no write), and an over/under beside a spread
    - the rest of the week and other members untouched
    - a later week's line lock, and the Washington alias
    - kickoff refusals for in-play, final and postponed games, from both tools
    - unknown game, last season's game, team not in the game, sides that don't fit the pick type, and an unknown pick type
    - removed and not_found
    - a kickoff that beats the write
    - annotations and schemas
  - Seam 3 ([pick_writes_mongo_test.go](../../../mcpserver/pick_writes_mongo_test.go)):
    - `agent` persisted and a legacy pick with no field read as `web`
    - set and remove leaving locked picks and other members intact
    - both tools refused on a final game
    - the adapter never overwriting a started game
    - a site re-save keeping an agent pick's source
  - Mutation checks were run on the kickoff lock, the unchanged shortcut, the agent source, the replaced-pick filter, side validation, the adapter's state filter, the adapter's week and source keeping. Each one failed the tests.
- **Fixtures.** Seam 1 and Seam 3 name teams through `team("LAR")`, `overID` and `underID` (from the `models` functions), so no literal team IDs are left. One `pick(...)` builder now serves both seams, which closes ticket 05's deferral. The fake's `SeasonGames` now filters by season.
- **Smoke, README, CLAUDE.md.** `scripts/smoke.sh` calls each write tool on game 0, which must answer with the unknown-game error, so it never writes to dev. The README names the write tools. CLAUDE.md's data-model notes mention `source` and the `models` team map.
- `scripts/check.sh` passes with the database tests running, and the smoke test passes.
- **Code review.**
  - Standards: no hard violations. From its smells I applied one `matches` predicate, a shared `teamInGame`, typed `PickAction` constants, the `seasonGames` name, test helper names that don't shadow the tools' own functions, a shared `pickKey`, and a doc line on the in-place source mutation.
  - Spec: I added the last-season test and the kickoff-beats-the-write check. The `DestructiveHint` is now asserted.
- **Not done here:** the owner's manual check that an agent pick appears live on an open dashboard.

**Open decisions:**

1. **A site re-save keeps an agent pick's `source`.** The site re-submits every unstarted pick on each save, so a literal "the site path sets `web`" would relabel every agent pick on the week's unstarted games whenever the member saves the form. `WeeklyPicks.ReplacePicksForScheduledGames` now keeps the stored source when a new pick has the same game and team ID. So `source` means "who made this exact pick". The cost is a change to a shared `models` method beyond the ticket's wording.
2. **Kickoff refusals are normal results, not tool errors.** The Go SDK drops structured content from `IsError` results, and the ticket wants the reason in both structured and text output. So a refusal comes back as `action: refused` plus `reason`, with `IsError` false. An unknown game, invalid side or unknown pick type is a tool error (`IsError`, text only). The spec lists only `removed|not_found` for `remove_pick`; `refused` is added to both tools.
3. **Both write tools are annotated destructive.** Switching a pick replaces the previous one. An MCP host may ask the member before calling a destructive tool (user story 49). `set_pick` is also idempotent.
4. **Kickoff races are checked by re-reading.** After writing, the tool reads the week back and answers `refused` if the pick isn't as asked. That costs one extra read per write. The alternative was a sentinel error from the adapter, which can't see a remove that didn't happen.
5. **The tool sends the whole week; the adapter filters.** The tool passes every kept pick, started games included, and the adapter drops the ones on games no longer scheduled. That's needed because `UpdateUserPicksForScheduledGames` marks every incoming pick's game as replaceable, started or not. A site submission that included a started game's pick could hit the same thing, but the site's form disables locked games.
6. **The fake's write doesn't keep sources.** The Seam 1 fake replaces scheduled picks without the `models` source-keeping rule. The rule is covered in `models` and Seam 3.
7. **Two functions, one table.** The checkbox says "one `models` function". The code has `ESPNTeamID` and `TeamAbbreviation` over one map. In `mcpserver`, `TeamAbbreviation` is only `pickSide`'s fallback for a team ID that matches neither team in the game.
8. **No numbers in write summaries.** Summaries name the side ("DET", "under") but never the spread or total, so an agent can't read a pick as locked at the number it saw. The structured `line_locked`/`line_locks_at` and the lock sentence carry that.

**Open decisions settled 2026-12-16** (grilling, owner said yes to all):

1. A site re-save keeps an agent pick's `source`. The spec's "Schema changes" bullet says so.
2. Kickoff refusals are normal results with `action: refused` and `reason`. Unknown games, invalid sides and unknown pick types are tool errors. Both tool bullets in the spec now list `refused`, and a new spec bullet covers refusals and errors.
3. Both write tools are annotated destructive. The spec's annotation line says so.
4. The read-back after each write stays. No doc change.
5. The site path's gap is tracked in [10-site-submission-can-overwrite-started-picks.md](10-site-submission-can-overwrite-started-picks.md) (`needs-triage`). It isn't fixed here.
6. The Seam 1 fake stays without source-keeping.
7. `ESPNTeamID` / `TeamAbbreviation` over one table meet the "one `models` function" checkbox.
8. Write summaries never name a spread or total. The spec's `set_pick` bullet says so.
9. No glossary or ADR changes.
