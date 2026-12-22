# 14: One constructor for the pick service wiring

**What to build:** `main.go` wires the pick service in an order-dependent sequence: `NewPickService`, then `SetSpecializedServices(parlayService, resultCalcService, analyticsService)`, then `NewMemoryParlayScorer`, then `SetMemoryScorer` on both `parlayService` and `pickService` (CLAUDE.md, "Order-dependent two-phase construction"). Three database-backed test harnesses copy that sequence by hand: [club_store_test.go](../../../services/club_store_test.go), [service_club_data_test.go](../../../mcpserver/service_club_data_test.go) and [pick_lock_mongo_test.go](../../../handlers/pick_lock_mongo_test.go). If `main`'s order changes, the copies drift silently and the tests exercise a wiring the app no longer has.

Add one constructor in `services` that takes the repositories and returns the wired pick service, parlay service and scorer, and have `main` and all three harnesses call it. `main`'s broadcaster and SSE setters stay where they are.

Found in ticket 10's retro.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [x] `main.go` and the five test harnesses build the pick service, parlay service and scorer through one `services` constructor
- [x] No test file calls `SetSpecializedServices` or `SetMemoryScorer` directly
- [x] `scripts/smoke.sh` passes, showing the app still starts and scores warm at boot

## Comments

2026-12-21: first ticket of [club-picks](../../club-picks/spec.md). Two more harnesses now copy the sequence: `handlers/game_void_mongo_test.go` and `handlers/dashboard_hidden_picks_mongo_test.go`, so all five move to the constructor.

**What was built (2026-12-21).** `services.NewPickServices(services.PickRepositories{WeeklyPicks, Games, Members})` in [pick_wiring.go](../../../services/pick_wiring.go) returns `PickServices{Picks, Parlays, Analytics, Scorer}`. `main` and all five harnesses call it. `SetSpecializedServices` and both `SetMemoryScorer` methods are deleted, so nothing outside `services` can wire these by hand. `main` still warms the scorer and sets the broadcasters.

**For club-picks 01.** Build the club picks module inside `NewPickServices` and return it as another `PickServices` field: the repositories and the scorer are already there. Both structs use named fields, so the module's clock can be a new `PickRepositories`-style input without changing existing callers. No clock was added here, since nothing would read it yet. The old visibility filter is still built by each caller from its game service.

**Mutations.** [14-one-pick-service-wiring.mutations](14-one-pick-service-wiring.mutations): 4 of 4 guarded, one per reference the constructor fills in, by the existing database-backed tests. No new test was written, since behavior doesn't change.

**Smoke.** `scripts/smoke.sh` passed against the dev database. `get_standings` returned season points, which come only from the scorer's memory, so it was warm at boot.

**Deploy notes.** None: no new collections, endpoints, `.env` settings or startup steps, and no new failure modes.

**Decided without asking.**
- `PickService` no longer holds the analytics service, which it never read. The odds details page still gets it. No member sees a difference.
- `scripts/full_database_refresh.go` keeps building its own pick service and result service: it only imports legacy data and never scores.

**Open club-rule questions.** None.
