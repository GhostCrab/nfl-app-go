# 04: `get_club_picks` and `get_standings`

**What to build:** An agent can call two more tools:

- `get_club_picks(week?)` returns other club members' picks for a week, but **only** what the website would show this member at this moment. It goes through the same visibility filter the site uses, so no agent-specific rule can drift from it.
- `get_standings` returns the club's scores for the current season.

Getting the visibility rule wrong would leak picks before their deadline. Review with that in mind.

See [spec.md](../spec.md): Tools (`get_club_picks`, `get_standings`), Rules → Visibility. Uses glossary term **Club Member**.

**Blocked by:** 02 (Tracer bullet), 05 (Mongo test harness)

**Status:** ready-for-agent

- [ ] The port exposes "other members' picks for a week as seen by member X", and the real adapter implements it with the handler-facing visibility service's filter, with arguments in the service's actual order (season, week, then viewing member)
- [ ] `get_club_picks` never returns a pick that the port's visibility filter withheld. Seam 1 tests use a fake filter that hides some picks and assert they're absent
- [ ] The member's own picks aren't duplicated into `get_club_picks` output (they come from `get_my_picks`)
- [ ] `get_standings` returns current-season club scores from the in-memory parlay scorer, not a per-call Mongo query
- [ ] Both tools are annotated read-only, declare output schemas, and always include a text summary
- [ ] A week outside the current season returns a clear error
- [ ] `scripts/smoke.sh` calls both new tools (add them to its read-tool loop)
- [ ] Seam 3: tests over the `database/mongotest` harness cover the real adapter's standings and club-picks read paths against seeded games and picks (pattern: `mcpserver/service_club_data_test.go`)
