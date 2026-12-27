# 04: Tidy the other agent docs and the README

**What to build:** The other docs agents load say only what applies to this repo, and nothing out of date. See [the report](../report.md), "The other files agents load" and "Seen on the way".

**Blocked by:** 01

**Status:** resolved

- [x] `triage-labels.md` and `domain.md` lose what doesn't apply here
- [x] CODING_STANDARDS loses the event-name rule, which a test covers, and its two wrong rules are corrected
- [x] The README names the right Go version and collections, and warns that running the app uses the database in `.env`
- [x] The two out-of-date memory notes are corrected

## Comments

### 2026-12-27: built

- **`triage-labels.md` and `domain.md`** keep only what applies to this repo.
- **CODING_STANDARDS** says picks on games Off the board are ignored too, and that scores aren't stored.
- **README** warns that `go run .` and `air` change live data when `.env` names the live database.
- **Memory notes**, outside git: Play Labels are built, and the quote from CODING_STANDARDS that no longer exists is gone.

**Deploy notes:** nothing reaches ops.

**Open decisions:** none.
