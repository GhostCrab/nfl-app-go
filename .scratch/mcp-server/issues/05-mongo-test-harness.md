# 05: Mongo test harness and adapter read tests

**What to build:** The developer starts a persistent local test Mongo once, with a documented Docker one-liner (a single-node replica set with a named volume), and leaves it running. `go test` then exercises the real club data adapter, with real services and repositories, against it. Each test creates its own prefixed throwaway database, seeds a few hand-built games and picks, and drops the database afterwards. Without that Mongo running, those tests skip with a message saying how to start it. The ops database can never be touched, and nothing ever calls ESPN.

See [spec.md](../spec.md): Test harness for Mongo, Testing Decisions → Seam 3.

**Blocked by:** 02 (Tracer bullet; the adapter must exist)

**Status:** ready-for-agent

- [ ] The connection string comes only from a dedicated test-only environment variable, never from the app's normal database settings or `.env`
- [ ] Unset or unreachable → database-backed tests skip with instructions. The plain `go test ./models/... ./services/...` still passes on a machine without Docker
- [ ] Safety rails: unique per-test database names with a fixed test prefix, dropped on cleanup. The harness refuses any database name equal to the app's configured one or missing the prefix
- [ ] Tests never construct the data loader, background updaters, or ESPN client. Fixtures are built in code
- [ ] The Docker one-liner and the environment variable are documented where developers will find them (the README's testing notes and CLAUDE.md's Commands section)
- [ ] Seam 3 tests cover the adapter's read paths used by tickets 02 to 04 that exist at the time (games for a season, a member's weekly picks, standings), against seeded data
