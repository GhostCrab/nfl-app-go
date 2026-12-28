# 02: Seed members with a random password in production

**What to build:** When the app starts and a seeded member is missing from the database, it creates them with `DefaultPassword`. In production it gives each new member their own random password instead, which nobody is told. They get in through "forgot password". Members already in the database are untouched.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] The default password is seeded only when `ENVIRONMENT=development` is set explicitly, the rule `LogResetLinks` in `config/config.go` already follows. Any other start seeds random passwords, a different one per member
- [ ] The random password is never logged, stored in the clear or returned
- [ ] A member seeded that way can set a password through "forgot password" and sign in
- [ ] A smoke start still seeds the default password, so local sign-in works as the README says
- [ ] README: "Database Setup" and "To sign in locally" say which password a seeded member gets, and that without email set up nobody can sign in to a newly seeded production database

## Notes

- From the retro of agent-docs ticket 05. The owner agreed to it on 2026-12-28.
- It matters only when the live site starts on a database with a seeded member missing, such as a new or emptied one. It changes nothing for the members there now.
- The seeder is `services/user_seeder.go`. `cmd/default_passwords` lists who still has the default.
