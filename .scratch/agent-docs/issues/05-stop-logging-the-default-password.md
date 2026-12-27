# 05: Stop logging the default password

**What to build:** The app no longer writes the seeded members' default password to its log. `main.go` logs "Default password for all users: password123" at every start with a database, in three places (behind the proxy, with TLS and plain), the live site's included. CODING_STANDARDS says logs carry no secret.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] No start of the app logs a password
- [ ] A developer can still find the seeded members' password, in the README's local set-up
- [ ] A small tool under `cmd/` lists the members who still have the default password, by name only. Passwords are stored as bcrypt hashes, so a database query can't answer it. It only reads, and the Deploy notes give the owner the command to run on ops

## Notes

- Found during [ticket 01](01-investigate-what-claude-md-should-carry.md). The owner asked for the ticket on 2026-12-27.
- Taking the line out doesn't protect a member who still has that password, and old logs keep it. The remedy for them is a password reset.
