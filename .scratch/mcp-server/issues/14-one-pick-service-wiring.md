# 14: One constructor for the pick service wiring

**What to build:** `main.go` wires the pick service in an order-dependent sequence: `NewPickService`, then `SetSpecializedServices(parlayService, resultCalcService, analyticsService)`, then `NewMemoryParlayScorer`, then `SetMemoryScorer` on both `parlayService` and `pickService` (CLAUDE.md, "Order-dependent two-phase construction"). Three database-backed test harnesses copy that sequence by hand: [club_store_test.go](../../../services/club_store_test.go), [service_club_data_test.go](../../../mcpserver/service_club_data_test.go) and [pick_lock_mongo_test.go](../../../handlers/pick_lock_mongo_test.go). If `main`'s order changes, the copies drift silently and the tests exercise a wiring the app no longer has.

Add one constructor in `services` that takes the repositories and returns the wired pick service, parlay service and scorer, and have `main` and all three harnesses call it. `main`'s broadcaster and SSE setters stay where they are.

Found in ticket 10's retro.

**Blocked by:** None (can start immediately)

**Status:** needs-triage

- [ ] `main.go` and the three test harnesses build the pick service, parlay service and scorer through one `services` constructor
- [ ] No test file calls `SetSpecializedServices` or `SetMemoryScorer` directly
- [ ] `scripts/smoke.sh` passes, showing the app still starts and scores warm at boot
