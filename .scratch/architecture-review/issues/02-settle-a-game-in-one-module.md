# 02: Settle a finished game in one module

**What's wrong:** Grading runs inside the live-update handler (`handleGameCompletion`), and only when a change event says a game's state changed. Found by reading, not reproduced:

- `ChangeStreamWatcher` reopens after a disconnect without a resume token, and the updater starts before the watcher does. A game that finishes in either gap stays ungraded, and a pending pick zeroes its Daily Parlay.
- A final score corrected later, a game first stored as final, or a grading error is never graded again.
- `ResultCalculationService.ProcessGameCompletion`, used by the legacy import, never voids picks. `PickService`'s copy does.
- The updater also re-scores settled weeks and categories, which the handler already does.
- The updater starts a new update each tick without waiting for the last. Two overlapping would write the same maps unsynchronised, which can crash Go.

**What to build:** One module grades, voids or resets a game's picks and re-scores the week. It is safe to run twice. The change stream, a catch-up at startup and after reconnecting, and the import all call it, and live updates only announce the result.

**Blocked by:** 01

**Status:** needs-triage

- [ ] A game that finished while the app was down is graded at startup
- [ ] A corrected final score re-grades its picks
- [ ] Running it twice changes nothing the second time
- [ ] Two updates never run at once
