# 02: Delete the unused interfaces package

**What to build:** The `nfl-app-go/interfaces` package compiles, by virtue of no longer existing. It currently does not compile at all: its compliance assertions (`var _ Iface = (*impl)(nil)`) have drifted from the real service signatures in roughly six places — missing methods, and parameter orders that disagree with the implementations.

Nothing in the codebase imports it. `main.go` wires concrete service types directly and handlers accept concrete `*services.X` values, so the package provides no abstraction seam — only a drift check that nothing ran. It drifted precisely because nothing depended on it.

Delete it rather than repairing it. If seams are wanted later for testing, declare the interface at the consumer that needs it, which is the Go idiom and keeps the contract next to its user.

**Blocked by:** None (can start immediately)

**Status:** resolved

- [x] The `interfaces` package is removed
- [x] A repo-wide search confirms nothing referenced it
- [x] The root binary still builds and the existing tests still pass

## Comments

**Built (Claude, 2026-12-17).**

- **Deleted** `interfaces/` (`compliance.go`, `core_services.go`, `services.go`, 231 lines). Before deletion, `go build ./interfaces/` failed on five of its assertions: missing methods on `AnalyticsService`, `AuthService` and `DatabaseUserService`, and wrong signatures for `EmailService.SendPasswordResetEmail` and `PickVisibilityService.FilterVisibleUserPicks`.
- **Repo-wide search.** An unrestricted `grep -r` from the root found no import of `nfl-app-go/interfaces`. Remaining "interfaces" hits are a different TypeScript project (`repomix-*.xml`, `split-repomix/`, `split_repomix.py`), an unrelated comment in `services/parlay_service.go`, and resolved-ticket history in `.scratch/`. `go list -deps .` never included the package.
- **What only existed because of it:**
  - `scripts/check.sh` loses the "no imports of the dead interfaces/ package" guard and the `interfaces` entry in the test-skip list.
  - CODING_STANDARDS line 3 no longer lists that guard among the mechanical rules. Line 15 ("Ports are defined where they are consumed") still carries the advice the guard's message gave.
  - CLAUDE.md loses the `interfaces/` bullet under the "fails repo-wide" caveat and the note that its `FilterVisibleUserPicks` declaration had the wrong parameter order. Both became false with the deletion. The caveat itself stays, because `cmd/` and `scripts/` still break; ticket 05 owns it.
  - The MCP spec's note ([spec.md](../../mcp-server/spec.md), Further Notes) now says to define the club data port where it is consumed, and that the package it warned against was deleted here (from the Standards review).
- **Checks.** `scripts/check.sh --staged` passes. `go build ./...` now fails only in `cmd/` and `scripts/`.
- **Mutations.** None, so no mutations file. The change deletes code that never compiled into the binary, and no behaviour changed. The Spec review confirmed this.
- **Code review.** Standards found no violations. Spec found nothing missing or wrong. It confirmed that nothing referenced the package and that there are no rules to guard. It rated "removing the guard loses nothing" as partly true; see open decision 2.

**Deploy notes.** Nothing reaches ops. The deleted package was never part of the binary, and there are no collections, indexes, endpoints, `.env` settings or startup steps to change. Nothing new fails or is exposed.

**Open decisions.**

1. **Ticket 05's last criterion is half done.** "The 'fails repo-wide' caveat and the interface parameter-order note are removed from `CLAUDE.md`": the parameter-order note went here. Options: strike that half of the criterion in 05, or leave it and note that it is already met.
2. **`check.sh` no longer looks at imports in `cmd/` and `scripts/`.** The removed guard was a `git grep`, so it also scanned the CLI tools, which `check.sh` never compiles. A CLI tool importing the deleted package would now pass the check and fail the first time someone runs it. This is the general "the check doesn't compile `cmd/` or `scripts/`" gap that ticket 05 already owns, so I added no replacement guard.

**Open decisions settled 2026-12-17** (grilling; the owner said yes to all):

1. Ticket 05 now asks only for removing the "fails repo-wide" caveat. Its paragraph and criterion about the parameter-order note are gone.
2. The gap is accepted. Until ticket 05 makes `check.sh` build the whole module, nothing checks imports in `cmd/` and `scripts/`. No stopgap guard.
3. No GLOSSARY.md or ADR changes. The rule that a port is defined where it is consumed already lives in CODING_STANDARDS.
