# 15: Flex games with no time yet land on the wrong Game Day

**What's wrong:** Late in the season the NFL leaves some games' times unset until it decides which to flex into prime time. ESPN lists such a game as `STATUS_SCHEDULED` with a placeholder start of 05:00 UTC on its date, `competitions[0].timeValid: false`, `competitions[0].status.isTBDFlex: true`, and detail "1/10 - TBD" / shortDetail "TBD" (seen on 2026 weeks 17 and 18, fetched 2026-12-17; a real one is in [scheduled_tbd_flex_2026.json](../../../services/testdata/espn/scheduled_tbd_flex_2026.json)). `ESPNCompetition` decodes neither field today. [espn.go](../../../services/espn.go) stores that placeholder as the posted start time. 05:00 UTC is 9 PM PT the evening before (10 PM in PDT), so until ESPN sets the time:

- the game sits on the previous Game Day, and a pick on it is grouped into that day's Daily Parlay (`GroupPicksByDay`);
- the schedule shows a 9 PM kickoff the night before;
- Reveal Time, Pick Alert and the week's Locked Line read the wrong posted start time, and `LockedLineTime` could be pulled earlier if a TBD game sorts first.

Once ESPN sets the real time, the pick moves to the right Game Day (ticket 13: picks follow the game), so the wrong grouping is temporary. It still shows members a wrong date and could score a day wrongly if the time were never set before the day is scored.

**What to find out and build:** Decide how the app represents "date known, time not set": for example, keep the date and mark the time unknown so it shows "TBD", groups on the game's date (not the placeholder's Pacific date), and is left out of anything that needs a real kickoff time. Whether a TBD game can be picked, and on which Game Day, is a club rule for the owner if the answer isn't "its date's Game Day, as normal".

Found while researching ticket 13.

**Blocked by:** None (can start immediately)

**Status:** needs-triage

- [ ] A TBD game shows its date with "TBD" rather than a 9 PM time the night before
- [ ] A pick on a TBD game is grouped into its date's Game Day
- [ ] Reveal Time, Pick Alert and the Locked Line are unaffected by a placeholder time (unit tests)
