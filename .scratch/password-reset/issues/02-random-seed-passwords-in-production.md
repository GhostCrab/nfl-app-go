# 02: Seed members with a random password in production

**What to build:** When the app starts and a seeded member is missing from the database, it creates them with `DefaultPassword`. In production it gives each new member their own random password instead, which nobody is told. They get in through "forgot password". Members already in the database are untouched.

**Blocked by:** None (can start immediately)

**Status:** resolved

- [x] The default password is seeded only when `ENVIRONMENT=development` is set explicitly, the rule `LogResetLinks` in `config/config.go` already follows. Any other start seeds random passwords, a different one per member
- [x] The random password is never logged, stored in the clear or returned
- [x] A member seeded that way can set a password through "forgot password" and sign in
- [x] A smoke start still seeds the default password, so local sign-in works as the README says
- [x] README: "Database Setup" and "To sign in locally" say which password a seeded member gets, and that without email set up nobody can sign in to a newly seeded production database

## Notes

- From the retro of agent-docs ticket 05. The owner agreed to it on 2026-12-28.
- It matters only when the live site starts on a database with a seeded member missing, such as a new or emptied one. It changes nothing for the members there now.
- The seeder is `services/user_seeder.go`. `cmd/default_passwords` lists who still has the default.

## Comments

### 2026-12-28: built

- **The seeder.** `services.NewUserSeeder` takes an option, `SeedDefaultPassword`. Without it, each member it creates gets 26 random characters of their own. Only the bcrypt hash is kept.
- **The setting.** `config.Load` turns the option on only when `ENVIRONMENT=development` is set explicitly. `LogResetLinks` now reads the same value.
- **README.** "Database Setup" and "To sign in locally" say which password a new member gets and what a production database without email means. The prerequisites and the sample `.env` no longer call email simply optional. The `air` command now sets `ENVIRONMENT=development`, as `go run .` did.

**Seams.** Seam 3 for the seeder and the "forgot password" route, and a unit test of the config setting. Added: a hook in `services/export_test.go` that records the passwords given out. Bcrypt salts its hashes, so the stored ones can't show whether two members got the same password.

**Rules guarded:** 9 of 9, in `02-random-seed-passwords-in-production.mutations`.

**Not guarded by a test**

- `main.go` handing the setting to the seeder, since no test runs `main`. It was checked by reading, by the author and the reviewer.
- A smoke start seeding the default password, as a whole. Smoke sets `ENVIRONMENT=development` and passes, but dev already has the members, so it created nobody. The config and seeder tests cover the two halves.
- Taking out the seeder's skip for existing members. It changes nothing stored, because the database refuses a second member with the same ID. The mutation overwrites the member's password instead.

**Deploy notes**

- No new collections, endpoints, settings or startup steps. Members already in the database are untouched, so on the live site nothing changes.
- On a new or emptied production database, nobody can sign in until email works. This fails closed. Before, anyone could sign in as any member with the public default password.
- If the live `.env` loses its `ENVIRONMENT` line, new members still get random passwords. This fails closed too.

**Decided without asking**

- A member added to the seeder's list later gets a random password on the live site, and the app doesn't tell them. Someone has to point them to "forgot password".
- The log line for a created member is the same as before. It doesn't say which kind of password they got.
- A local start without `ENVIRONMENT=development` seeds random passwords, though the app otherwise treats a missing setting as development.

**Open decisions:** none.
