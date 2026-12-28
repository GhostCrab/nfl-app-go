# 05: Stop logging the default password

**What to build:** The app no longer writes the seeded members' default password to its log. `main.go` logs "Default password for all users: password123" at every start with a database, in three places (behind the proxy, with TLS and plain), the live site's included. CODING_STANDARDS says logs carry no secret.

**Blocked by:** None (can start immediately)

**Status:** resolved

- [x] No start of the app logs a password
- [x] A developer can still find the seeded members' password, in the README's local set-up
- [x] A small tool under `cmd/` lists the members who still have the default password, by name only. Passwords are stored as bcrypt hashes, so a database query can't answer it. It only reads, and the Deploy notes give the owner the command to run on ops

## Notes

- Found during [ticket 01](01-investigate-what-claude-md-should-carry.md). The owner asked for the ticket on 2026-12-27.
- Taking the line out doesn't protect a member who still has that password, and old logs keep it. The remedy for them is a password reset.

## Comments

### 2026-12-28: built

- **The log.** The three lines in `main.go` are gone. `scripts/smoke.sh` now fails if the password shows up in the log of any start it makes.
- **A second leak, found in review.** When `.env` couldn't be parsed, the warning quoted the file, `DB_PASSWORD` and `JWT_SECRET` included. It now says only that the file isn't valid, and what to look for. A missing `.env` is still named.
- **README.** "Local Development Setup" says how to sign in locally, and "Security Considerations" names the new tool.
- **The tool.** `go run ./cmd/default_passwords` prints how many members still have the default password, on which port, then their names. On dev it lists all 7, as it should: dev keeps the seeded members.

**Rules guarded:** 6 of 6, in `05-stop-logging-the-default-password.mutations`. Seams added beyond the acceptance list: what `config.Load` logs, and what the seeder logs.

**Not guarded by a Go test:** the password line coming back to `main.go`, since no test runs `main`. Smoke covers the plain start and the two without a database. The starts behind the proxy and with TLS were checked by reading them.

**Deploy notes**

- No new collections, endpoints, settings or startup steps. The tool isn't installed on the Pi.
- A broken `.env` behaves as before, apart from the warning's words.
- To list the live club's members, run this from the repo on the owner's machine. It only reads, and can be run before deploying. The output must say port 27017.
  - PowerShell: `$env:DEVEL_DB_PORT='27017'; go run ./cmd/default_passwords; Remove-Item Env:DEVEL_DB_PORT` (without the last part, later runs in that window reach ops too)
  - Git Bash: `DEVEL_DB_PORT=27017 go run ./cmd/default_passwords`
- Each member it lists needs a reset: enter their email on the site's "forgot password" page, and they get a link that works for 24 hours. The old password works until they use it.
- Old logs on the Pi keep the line.

**Decided without asking**

- The tool checks every member, not only the seeded ones.
- The tool prints its own connection lines (host, port, database user) as the other tools do, but writes nothing to the site's log file.
- A `DB_PASSWORD` with a bad `%` escape can still put three of its characters in a connection error. Accepted.
- `services/demo_user_repository.go` still has the password in it. Nothing uses that file, so it was left alone.

**Open decisions:** none.
