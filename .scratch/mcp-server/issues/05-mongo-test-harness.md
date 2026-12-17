# 05: Mongo test harness and adapter read tests

**What to build:** The developer starts a persistent local test Mongo once, with a documented Docker one-liner (a single-node replica set with a named volume), and leaves it running. `go test` then exercises the real club data adapter, with real services and repositories, against it. Each test creates its own prefixed throwaway database, seeds a few hand-built games and picks, and drops the database afterwards. Without that Mongo running, those tests skip with a message saying how to start it. The ops database can never be touched, and nothing ever calls ESPN.

See [spec.md](../spec.md): Test harness for Mongo, Testing Decisions → Seam 3.

**Blocked by:** 02 (Tracer bullet; the adapter must exist)

**Status:** resolved

- [x] The connection string comes only from a dedicated test-only environment variable, never from the app's normal database settings or `.env`
- [x] Unset or unreachable → database-backed tests skip with instructions. The plain `go test ./models/... ./services/...` still passes on a machine without Docker
- [x] Safety rails: unique per-test database names with a fixed test prefix, dropped on cleanup. The harness refuses any database name equal to the app's configured one or missing the prefix
- [x] Tests never construct the data loader, background updaters, or ESPN client. Fixtures are built in code
- [x] The Docker one-liner and the environment variable are documented where developers will find them (the README's testing notes and CLAUDE.md's Commands section)
- [x] Seam 3 tests cover the adapter's read paths used by tickets 02 to 04 that exist at the time (games for a season, a member's weekly picks, standings), against seeded data

## Comments

**Implemented 2026-12-16.**

What was built:

- **The harness, [database/mongotest](../../../database/mongotest/mongotest.go).** `mongotest.New(t)` returns a `*database.MongoDB` on a fresh `nfltest_<16 hex>` database and drops it in `t.Cleanup`. The connection string comes only from `NFL_TEST_MONGO_URI`. The harness never imports `config` or loads `.env`. It connects once per test binary and skips with the Docker one-liner when the variable is unset, the server is unreachable (3s), or the server isn't a writable primary yet. `checkDatabaseName` refuses any name that lacks the prefix, is the bare prefix, or equals the app's database name (`DB_NAME` from the process environment, default `nfl_app`). It runs before the cleanup is registered and before the handle is returned.
- **`database.NewMongoDBFromClient`** wraps a connected client and a database name, because `NewMongoConnection` only builds host/port URIs and the harness needs its own client.
- **The test Mongo.** A single-node replica set, `mongo:7` on host port 27019 with named volume `nfl-test-mongo-data` and `--hostname nfl-test-mongo`. Its health check runs `rs.initiate()` until the set exists, which keeps start-up to one command. The fixed hostname keeps the replica config on the volume valid if the container is recreated (verified). Documented in the README's new "Running tests" section, in CLAUDE.md's Commands section, and in the harness's skip message.
- **Seam 3 tests, [service_club_data_test.go](../../../mcpserver/service_club_data_test.go).** The real `ServiceClubData` over `DatabaseGameService`, `MongoGameRepository` and `MongoWeeklyPicksRepository`, seeded through those repositories with hand-built fixtures:
  - `SeasonGames` returns only this season's games, with kickoff time, odds, state and teams round-tripped.
  - An empty season returns none.
  - `MemberPicks` returns only that member's picks for that week (member 0 included), with type and result.
  - A week with no picks returns an empty, non-nil slice.
  - `get_today` over the Mongo adapter sees stored picks.

  Breaking the adapter (wrong week, wrong season) fails three of the five tests.
- **Harness tests, [mongotest_test.go](../../../database/mongotest/mongotest_test.go).** A table for the name rail, which runs without Mongo. Two tests get distinct prefixed databases, and the first one is gone once its test ends.
- **Verified.** `scripts/check.sh` passes with `NFL_TEST_MONGO_URI` set (DB tests run) and `go test ./models/... ./services/... ./mcpserver/ ./database/mongotest/` passes with it unset (DB tests skip). No leftover `nfltest_` databases after runs.

**Open decisions:**

1. **Skip messages are silent without `-v`.** `scripts/check.sh` shows `ok` for `mcpserver` whether the DB tests ran or skipped, so a developer can believe Seam 3 passed when it never ran. Options: leave it; have `check.sh` print a one-line notice when `NFL_TEST_MONGO_URI` is unset; or have it fail when unset (that would break the "passes without Docker" criterion).
2. **The app-database comparison doesn't see `.env`.** It reads `DB_NAME` from the process environment and falls back to the same `nfl_app` default as `config/config.go`. A name set only in `.env` isn't compared. The prefix rule makes this safe on its own, so the equality check is a second rail. The default is duplicated in two places.
3. **Port 27019 and `mongo:7` are my choices.** The Pi's ops and dev databases use 27017 and 27018, so 27019 avoids confusion if those are ever tunnelled locally. The image was not pinned to match the Pi's Mongo version.
4. **`NewMongoDBFromClient`'s `Close` disconnects the shared client.** The harness documents "tests must not Close the handle". A test that does would break every later DB test in that binary. A non-closing wrapper type is possible if it ever bites.
5. **Fixtures are per-package.** Seam 3's `pick(...)` / `seedPicks` and Seam 1's `fakeClub.addPick` build picks the same way in the same test package but seed different stores. Ticket 06's write tests will add more. A shared fixture builder could wait until then.
6. **Standings isn't covered** because it doesn't exist yet (ticket 04). Ticket 04 should add its Seam 3 test using this harness; worth a line in that ticket.
7. **Docker Desktop was started on the dev machine** to verify, and the `nfl-test-mongo` container is left running as the harness intends.

**Open decisions settled 2026-12-16** (grilling, owner said yes to all):

1. `scripts/check.sh` prints a non-failing `NOTE` line when `NFL_TEST_MONGO_URI` is unset, so a green check doesn't hide skipped database tests.
2. `config.DefaultDatabaseName` is the single home of the `nfl_app` default. The harness compares against it (or `DB_NAME` from the process environment) and still never reads `.env`.
3. The test Mongo is `mongo:8.0`, matching ops and dev on the Pi (v8.0.12), on host port 27019. The local container and volume were recreated on 8.0.
4. `Close` on the harness handle stays as is, documented ("tests must not Close the handle").
5. Shared pick fixtures are deferred to ticket 06, noted there.
6. Ticket 04 gains a Seam 3 acceptance line (and 05 as a blocker); ticket 03 gains "any new `ClubData` read method gets a Seam 3 test".
