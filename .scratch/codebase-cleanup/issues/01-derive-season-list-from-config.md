# 01: Derive the season list from CURRENT_SEASON

**What to build:** Rolling the app to a new NFL season requires editing only `CURRENT_SEASON` in `.env`. Today four hardcoded season arrays must also be extended by hand, and a missed one silently drops the new season from legacy imports, club-score initialization, and stats queries.

One shared helper produces "all seasons with data" (earliest season through the configured current season), and every consumer uses it:

- `LegacyImportService.ImportAllLegacyData` and `GetImportSummary`
- `MemoryParlayScorer.InitializeClubScores` — this one is a live bug, not just a rollover hazard: it already accepts `currentSeason` as a parameter and then ignores it in favour of the hardcoded array, so club scores never initialize for a season newer than the literal list.
- `PickService.GetPickStats` — note this call site's loop body is a placeholder that writes `"Season N data"` strings rather than running real aggregation. Either point it at the derived range or remove the fake stats; don't preserve invented output.

**Blocked by:** None (can start immediately)

**Status:** resolved

- [x] A single helper is the only place that knows the earliest season with data
- [x] No `seasons := []int{...}` literal remains anywhere in the codebase
- [x] `InitializeClubScores` honours the season it is passed
- [x] A test proves a newly configured `CURRENT_SEASON` appears in the derived range with no Go source edits
- [x] `GetPickStats` either reports real per-season figures or stops reporting placeholder strings
- [x] README's "Annual Season Updates" section no longer lists season arrays as manual steps

## Comments

**Built (Claude, 2026-12-17).**

- **The helper** ([season.go](../../../models/season.go)). `models.FirstSeasonWithData` (2023) is the one place that knows the earliest season. `models.SeasonsWithData(currentSeason)` lists 2023 through the configured season, oldest first, and returns nothing for a season before 2023.
- **Consumers.**
  - `MemoryParlayScorer.InitializeClubScores` now scores the season it is given. This fixes the live bug: club scores for a season past the old literal list never initialized.
  - `LegacyImportService.ImportAllLegacyData` and `GetImportSummary` take `currentSeason`. Both go through one `legacySeasons` rule that skips a season with no `<season>_games` file. `legacy-dbs/` holds only 2023–2025, so the old list, which already included 2026, made a full refresh abort on the missing 2026 file. `scripts/full_database_refresh.go` and `cmd/import_legacy.go` read `CURRENT_SEASON` and exit before touching the database if it is missing or invalid.
  - The analytics handler's season dropdown uses the helper.
- **Navigation bounds** (from the Spec review). The arrow-key and swipe season navigation hardcoded `> 2023` on the dashboard and analytics pages, plus `< 2026` on the dashboard and an already stale `< 2025` on analytics. The dashboard's hidden season input now carries `data-first-season` and `data-last-season`, filled by the handler from the helper's first season and the configured season. The analytics page takes its bounds from the season dropdown's options.
- **`GetPickStats` deleted.** Nothing called it outside the dead `interfaces/` package, whose declaration also went. Its per-season entries were placeholder strings.
- **Docs.** README's "Annual Season Updates" step 2 is now a restart, with no season arrays. CLAUDE.md's "Season rollover" points at the helper.
- **Tests.**
  - [season_test.go](../../../models/season_test.go): the range for the configured season, a new season, the first season alone, and a season before any data.
  - [config_test.go](../../../config/config_test.go): `CURRENT_SEASON=2027` through `config.Load` yields 2023–2027 with no Go edit.
  - Seam 3, real services over the test harness:
    - [memory_parlay_scorer_test.go](../../../services/memory_parlay_scorer_test.go): a 2027 winning Sunday scores 2 when initializing 2027, and isn't scored when initializing 2026.
    - [legacy_import_test.go](../../../services/legacy_import_test.go): with files only for 2027 and 2028, importing through 2027 skips the empty seasons, imports 2027's game and pick, and leaves 2028 alone.
- **Mutations** ([01-derive-season-list-from-config.mutations](01-derive-season-list-from-config.mutations)). 11 rules, all `guarded`:
  - the range starts at 2023 and includes the current season
  - `CURRENT_SEASON` is read
  - club scores cover the season passed and stop there
  - legacy import runs through the current season and stops there, skips seasons without files, and reads each season's own games and picks files
- **Checks.**
  - `scripts/check.sh` passes.
  - `scripts/smoke.sh` passes. Served against dev, the dashboard renders `data-first-season="2023" data-last-season="2026"` and the analytics dropdown lists 2023–2026.
  - The navigation JS itself has no automated test. Checking it by hand means arrowing right from 2026 week 18 (it should stop) and left from 2023 week 1.
- **Code review.**
  - Standards found no hard violations. I applied: the shared `legacySeasons`/`legacyFile` rule, so the summary no longer logs "Cannot read" for an expected gap; shared test fixtures in [club_store_test.go](../../../services/club_store_test.go); `models.GetPacificTimeLocation()` in place of a re-loaded location; and the README naming both legacy tools.
  - Spec confirmed my three claims (the `GetPickStats` callers, the missing 2026 legacy file, and the unguarded rules listed below). It failed the "single helper" criterion on the template bounds, which are now fixed.

**Deploy notes.** No collections, indexes, endpoints or `.env` settings change. On boot, ops initializes club scores for 2023 through `CURRENT_SEASON` (2026), the same seasons as before. The two CLI tools now take their season from `CURRENT_SEASON`. Without it they fail closed, exiting before the refresh clears anything. Template changes need the restart the deploy already does. Nothing new is exposed.

**Open decisions.**

1. **2030 ceilings.** `config.Validate` rejects `CURRENT_SEASON` outside 2020–2030, and the dashboard handler ignores a `?season=` outside 2020–2030. Rolling to 2031 will need a Go edit. These are sanity bounds, not "earliest season with data", so I left them. Options: drop the upper bound, or bound requests by `FirstSeasonWithData`..`CURRENT_SEASON`.
2. **Demo mode's `2026`.** `services/game_service.go` (`DemoGameService`) asks for season 2026 twice. It is demo-only and not a season list, so I left it.
3. **CLI tools exit when `CURRENT_SEASON` is unset**, where `config.Load` falls back to 2026. The Standards review flagged the divergence and the duplicated 5-line parse. Failing closed seemed right for a script that clears the database. Loading `config` in the tools would unify them but would also make them need `JWT_SECRET`. Ticket 03 restructures these tools.
4. **Unguarded delegations.** No test covers `GetImportSummary`'s range (it only logs, and it shares `legacySeasons` with the guarded import) or `getAvailableSeasons`. The Standards review called the latter a Middle Man; I kept it to leave the handler's shape alone. The template bounds are checked by smoke render only.
5. **`MongoWeeklyPicksRepository.Count`** has no callers now that `GetPickStats` is gone. I left it as repository API.
6. **`(legacyDbsPath, currentSeason)` data clump.** The season could live on `LegacyImportService` through its constructor instead of riding with each call. I kept it as a method parameter because ticket 03 changes the constructor's callers anyway.

**Open decisions settled 2026-12-17** (grilling; the owner said yes to all):

1. **No 2030 ceiling.** `config.Validate` now requires `CURRENT_SEASON >= models.FirstSeasonWithData` and has no upper bound. The dashboard accepts a requested `?season=` only through `models.IsSeasonWithData` (the first season with data through `CURRENT_SEASON`) and otherwise shows the current season. Four new rules, all `guarded`, bring the mutations file to 15. The handler's call to `IsSeasonWithData` is a delegation with no handler test.
2. Demo mode's hardcoded `2026` stays.
3. The CLI tools keep exiting when `CURRENT_SEASON` is unset. Ticket 03 can revisit loading `config`.
4. The unguarded delegations are accepted: `GetImportSummary`'s range, `getAvailableSeasons`, and the template navigation bounds. The owner checks the arrow and swipe navigation by hand.
5. `MongoWeeklyPicksRepository.Count` stays.
6. The legacy import keeps the season as a method parameter.
7. No GLOSSARY.md or ADR changes. "Season with data" is a code range, not a club term.
8. **Mutation verdicts reworded.** `scripts/mutate.sh` now names what a result means for the rule, in lowercase: `guarded` (was KILLED), `unguarded` (was SURVIVED), `did not build`, `not applied`. `-f` aligns labels to the longest one and ends with "N of M rules guarded." CODING_STANDARDS, the ticket workflow and every `.mutations` header follow. Resolved tickets 07–11 keep their comments as history.
