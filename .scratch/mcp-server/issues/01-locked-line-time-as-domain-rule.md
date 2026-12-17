# 01: Locked Line time becomes a domain rule

**What to build:** "When does week N's Locked Line take effect?" is answered by one pure domain function in the models layer, computed from that week's scheduled games. The background updater uses it instead of its own private method, so the MCP tools (ticket 03, ticket 06) can report line lock status without depending on the background updater. Behaviour is unchanged: lines lock Wednesday 10 PM PT before the week's first game, or Tuesday 11:59 PM PT when the week opens on a Wednesday.

Prefactor for [spec.md](../spec.md). Uses the **Locked Line** term from the glossary.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] A pure function in the models layer returns a week's line lock time (and "no games → no lock") from the season's games
- [ ] The background updater's odds-update cutoff uses that function. Its own copy of the rule is gone
- [ ] The existing odds-cutoff test cases (normal weeks, Wednesday opener, Thanksgiving Eve, lock always precedes first kickoff) pass against the new function
- [ ] A "has week N's line locked as of time T" helper exists for callers that need a yes/no
- [ ] `go build -o nfl-app .` and `go test ./models/... ./services/...` pass
