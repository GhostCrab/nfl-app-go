# 02: Limit the size of CLAUDE.md

**What to build:** `scripts/check.sh` fails when CLAUDE.md is over its limit, and the ticket workflow says a ticket changes CLAUDE.md only to correct a line it made false. See [the report](../report.md), "Keeping it small".

**Blocked by:** 01

**Status:** resolved

- [x] The check fails over the limit and names the size, the limit and what to do instead
- [x] The pre-commit hook measures the staged file, not the one on disk
- [x] `docs/agents/ticket-workflow.md` carries the rule

## Comments

### 2026-12-27: built

- **The limit** is a step in `scripts/check.sh`. With 1,700 bytes added on disk only, the plain run failed and named both sizes, while the `--staged` run still passed on the staged file.
- **The rule** is in `docs/agents/ticket-workflow.md`. It was built with ticket 03, so the limit starts at 7,000 bytes and never stood at the old size.

**Deploy notes:** nothing reaches ops.

**Open decisions:** none.
