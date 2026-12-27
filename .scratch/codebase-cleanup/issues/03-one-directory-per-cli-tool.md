# 03: One directory per CLI tool

**What to build:** Every standalone CLI tool builds on its own, and building the whole module no longer trips over them.

Eight single-file `package main` tools currently sit flat in two directories (`cmd/` and `scripts/`), several per directory. Go treats each directory as one package, so `main`, `getEnv`, and `getEnvWithDevelOverride` are redeclared and neither directory compiles. Give each tool its own package directory so it builds by path with no file-list juggling.

This is not a pure file move: `deploy.sh` builds two of these tools by explicit file path during deployment, and the README documents the same paths for manual backup and restore. Both must move in lockstep or production deployment breaks silently at the next deploy.

One tool (`import_legacy`) also passes the wrong number of arguments to its service constructor and will not compile even once isolated; fix the call while it is in front of you.

While reorganizing, flag any tool that is dead weight (there is at least one colour-output demo and one one-off odds admin tool) and propose deleting it rather than carrying it forward. Deleting is a separate decision — surface it, don't action it here.

**Blocked by:** None (can start immediately)

**Status:** resolved

- [x] Each tool lives in its own package directory and builds by path
- [x] No duplicate `main` or helper declarations remain in either directory
- [x] `import_legacy` compiles against the current service constructor signature
- [x] `deploy.sh` builds the backup and restore tools from their new paths
- [x] README's backup, restore, and script-building instructions match the new paths
- [x] Candidates for deletion are listed in a comment on this ticket, not deleted

## Comments

**Built (Claude, 2026-12-27).**

- **Layout.** Every Go tool is now `cmd/<tool>/main.go`: `clear_database`, `color_demo`, `fix_indexes`, `force_update_odds`, `full_database_refresh`, `import_legacy`, `manual_backup`, `restore_backup`. Each builds with `go build ./cmd/<tool>`, and `go build ./...` succeeds. `scripts/` keeps only shell and Python.
- **No copied helpers.** `clear_database`, `fix_indexes`, `import_legacy` and `full_database_refresh` each carried their own `getEnv` and `getEnvWithDevelOverride`. They now call `config.Load`, as the other database tools already did. It reads the same variables with the same defaults and the same development port override.
- **`import_legacy`** passes the result service its constructor needs, wired as in `full_database_refresh`, so it grades the picks it imports.
- **`deploy.sh`** builds the two tools from `./cmd/`. A missing tool now stops the deploy before anything is copied. Before, a file check skipped it silently, which would have left the old binary on ops.
- **Docs.** README's backup, restore, build and legacy-import paths. CLAUDE.md's "fails repo-wide" caveat became false, so it now says how to build the tools and that running them is the owner's. `scripts/check.sh` no longer says `cmd/` and `scripts/` are broken. Ticket 05 and the backup ticket name the new paths.
- **Verified.**
  - All eight tools build by path; the two deploy tools also cross-build for the Pi (linux/arm64) with `deploy.sh`'s flags.
  - `deploy.sh`'s own build step, run alone, builds both tools, and exits 1 before the copy step when a tool is missing. The full deploy was not run.
  - `import_legacy`, run against a throwaway database on the local test Mongo: 272 games and 126 weeks of picks for 2023, all 419 picks graded. With `CURRENT_SEASON` unset it exits and imports nothing. The other tools were built, not run.
- **Mutations.** None, so no mutations file: no rule in a tested package was added. The Spec review confirmed this.
- **Code review.** Standards found no hard violations; I applied its wording fixes, the loop in `deploy.sh`, and a comment on why `CURRENT_SEASON` is read directly. Spec found nothing missing or wrong.

**Candidates for deletion** (nothing deleted; the owner decides):

1. **`color_demo`**: prints terminal colours. Nothing uses it.
2. **`fix_indexes`**: drops the old `id_1` index on `games`. A one-off from August 2025, and nothing creates that index any more.
3. **`clear_database`**: deletes every game and pick with no prompt, and `.env` points it at ops. `full_database_refresh` contains the same step.
4. **`full_database_refresh`**: the same delete, then a re-import from `legacy-dbs/`, which stops at 2025. Run against ops today, it would lose the 2026 season's picks for good, short of a backup, and restoring backups is itself broken ([backup ticket 01](../../backup-restore/issues/01-backups-lose-bson-types.md)).
5. **`force_update_odds`**: the one-off repair for 2026 week 2. It deliberately bypasses the Locked Line. It is a dry run unless given `-apply`, so it is the safest of these to keep.

Keep `manual_backup` and `restore_backup` (deployed) and `import_legacy` (skips seasons already stored).

**Deploy notes.**

- The next deploy builds both backup tools from the new paths and installs them where they were, `/opt/nfl-app/scripts/`. The commands run on ops don't change.
- No collections, indexes, endpoints, startup steps or `.env` settings change. The server's own code is untouched.
- New failure: a missing backup tool stops the deploy before the copy step, leaving the running app as it was.
- The four tools that moved to `config.Load` also refuse a config the server would refuse (for example the default `JWT_SECRET` in production). They exit before connecting.

**Decided without asking.**

- Tools go under `cmd/`, not `scripts/<tool>/`, because the README builds binaries to `scripts/restore_backup`, which would collide with a directory of that name.
- `import_legacy` and `full_database_refresh` still stop when `CURRENT_SEASON` is unset, as settled in ticket 01, instead of taking `config`'s default season.
- `import_legacy` creates its indexes before that check, as it always has; it writes no games or picks.
- The result-service wiring stays repeated in the two import tools. Building it inside `NewLegacyImportService` would change a constructor that a test relies on.
- `scripts/check.sh` still doesn't compile `cmd/`: ticket 05.

**Open decisions.** Which of the five candidates to delete. None is a club rule, and nothing here changes what a member sees.

**Open decisions settled 2026-12-27** (the owner said yes):

1. Deleted `color_demo`, `fix_indexes`, `clear_database` and `full_database_refresh`. `force_update_odds` stays, since a week's odds could need repairing again. `cmd/` now holds it, `import_legacy`, `manual_backup` and `restore_backup`.
2. No tool now re-imports a season whose picks are already stored: `import_legacy` skips it.
3. No GLOSSARY.md or ADR changes. No club rule was open.
