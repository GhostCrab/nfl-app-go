# 03: Replace CLAUDE.md with the short version

**What to build:** CLAUDE.md becomes the draft from ticket 01, and the facts it drops that lived nowhere else move to where the code is. See [the report](../report.md), "What moves".

**Blocked by:** 01

**Status:** resolved

- [x] CLAUDE.md is the draft, and the limit is 7,000 bytes
- [x] The three moved facts are in the smoke script's header and two code comments
- [x] The three wrong code comments are corrected
- [x] The unused `LegacyPick` is deleted
- [x] The 98/99 check catches `teamID`, `team_id` and `team-id` as well as `TeamID`, and calls to the older team lists

## Comments

### 2026-12-27: built

- **CLAUDE.md** went from 19,335 to 5,382 bytes.
- **The app behaves as before.** The Go changes are comments and the deleted type, which nothing used. The full check and the smoke test pass.
- **The team ID check** was run on sample lines: it catches the new spellings and calls to the four older list functions, and leaves tests, `models` and CSS widths alone.

**Deploy notes:** nothing changes on ops, so this needs no deploy of its own.

**Decided without asking**

- Changing any line that calls an older team list now fails the check until that line uses `models`. The lists themselves are [architecture-review 05](../../architecture-review/issues/05-models-own-team-ids-and-locked-line.md)'s to remove.

**Open decisions:** none.
