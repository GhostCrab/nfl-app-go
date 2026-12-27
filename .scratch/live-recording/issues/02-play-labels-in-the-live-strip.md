# 02: Play Labels in the live strip

**What to build:** The strip under each live game, and under each visible live Pick, says what just happened with a **Play Label** (GLOSSARY.md): "Touchdown GB", "Interception SEA", "Missed field goal HOU", "Field goal wiped out". It says "Red zone" only when a team really is in the red zone, says "End of Q1" at a quarter break, and has no all caps.

The rules and the owner's decisions are in ["What we'll build" in the report](../report.md#what-well-build-owner-2026-12-26). The rest of the report shows what ESPN sends, with real examples. Don't reopen those decisions.

| Moment | The strip under a game |
|---|---|
| Ordinary play | Q1 6:45 \|\| HOU 1st & 10 at PHI 39 \|\| trending under (0) |
| Red zone | Q2 3:28 \|\| BUF 3rd & Goal at DEN 5 \|\| trending under (14) \|\| Red zone |
| Touchdown | Q2 5:00 \|\| **Touchdown GB** \|\| trending under (34) |
| Interception | Q2 8:05 \|\| **Interception SEA** \|\| 1st & 10 at SEA 41 \|\| trending under (22) |
| Fumble | Q3 11:20 \|\| **Fumble recovery DEN** \|\| 1st & 10 at DEN 26 \|\| trending under (29) |
| Missed field goal | Q4 14:12 \|\| **Missed field goal HOU** \|\| PHI 1st & 10 at PHI 44 \|\| trending under (27) |
| Score taken back | Q3 6:55 \|\| **Field goal wiped out** \|\| trending under (27) |
| End of a quarter | End of Q3 \|\| BUF 1st & 10 at DEN 13 \|\| trending under (25) \|\| Red zone |

A pick's strip has the same parts in its own order (clock before quarter, red zone before trending), and shows trending only on an Over/Under Pick, as today.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

**Labels**

- [ ] Each row of the report's label table appears with the right team, and stays exactly as long as the table says
- [ ] A score's label survives a timeout, the ad break, the extra point or two-point try, and a quarter break. It goes once the kickoff has been played
- [ ] A score is labelled when its description comes before the score, with it, after it, or never. When it never comes, the drive's result and the score supply the label
- [ ] A fumbled punt is labelled, though ESPN calls that drive's result `PUNT`
- [ ] A defensive or kick-return touchdown names the team that scored. None was recorded, so test it with hand-built data
- [ ] A score taken back is labelled only when ESPN's text says why. The halftime glitch in HOU @ PHI shows no "wiped out"
- [ ] ESPN rewording a play changes no label, unless the play itself changed
- [ ] A label outlives an app restart, and a missed update doesn't leave an old one stuck
- [ ] A game that isn't live shows no label

**The rest of the strip**

- [ ] "Red zone" shows only with a down to play, and not once the drive has ended in a touchdown or field goal
- [ ] After a score the strip never shows a lone team name, or the made-up down ESPN sent for GB @ CHI
- [ ] A quarter break says "End of Q1", with the next down still shown. Halftime reads as it does today
- [ ] The over/under projection at a quarter break is the same number as before this change. It is worked out from the clock's text, which this ticket changes
- [ ] "Red zone", "trending over", "trending under" and "Over" replace the all-caps forms in the strip, and nothing outside it changes
- [ ] Labels are bold in the strip's normal text colour, in both themes

**Everywhere it shows**

- [ ] The game list and the pick panels show the same thing on a page load and after a live update, for the member, other members and a Visitor. Labels add no way to see a hidden Pick
- [ ] A label appearing or going reaches open pages by itself, without waiting for the score or clock to change
- [ ] At 390px wide, the game list is no taller than today for any label, and no strip goes past two lines

**One template per row** (closes [architecture-review 03](../../architecture-review/issues/03-one-template-per-row.md))

- [ ] A pick row and a game row each have one template, strip included, used by both the page and live updates
- [ ] Only live updates set `UseOOBSwap`
- [ ] Void rendering is still tested on the page and in live updates
- [ ] architecture-review 03 is marked resolved, pointing here

**Tests**

- [ ] The recorded sequences below are replayed through the app's normal update path, and what the page shows is checked at each step
- [ ] The full check, `scripts/race.sh` and `scripts/smoke.sh` pass

## Notes for the implementer

**Do first, as its own commit:** the row templates. The pick row and the game row each exist twice, once for page load and once for live updates, strip included. Merge each pair with nothing visible changing, and only then add the labels.

**Remember across updates:** ESPN replaces its last play within about 20 seconds, while a score's label lasts for minutes. So the label depends on what was stored before as well as on the new response. An update rewrites a game's live details whole, which would wipe a label kept there.

**Real sequences to replay.** ESPN's scoreboard responses are public, so trimmed copies can go in test data. Keep only the game's own event and the fields the app reads. The recordings are on the Pi; `scripts/live_recorder/analyze_live.py` finds the moments, and `moment ... --raw scoreboard` prints a response. Take nothing from the `dashboard` recordings, which hold members' names and picks.

| Game | Play | Why |
|---|---|---|
| 401873141 | 4018731411751 | Touchdown, then the extra point, then a timeout |
| 401873141 | 401873141798 | Description 8 s before the score; extra point 136 s later; a made-up down afterwards |
| 401873140 | 4018731401270 | Score 12 s before its description |
| 401873140 | 4018731402783 | Field goal ESPN never described |
| 401873142 | 4018731423408 | Two-point try that succeeds |
| 401873141 | 4018731412671 | Field goal wiped out by a penalty |
| 401873140 | 4018731402101 | Field goal at the end of the half, then the halftime glitch |
| 401873143 | 4018731431298 | Interception |
| 401873142 | 4018731422494 | Fumble ESPN never described as the last play |
| 401873140 | 4018731401413 | Fumbled punt |
| 401873140 | 4018731401524 | Missed field goal |

**Not in this ticket:** play descriptions, drive summaries, chance of winning, timeouts left, labels for agents, or any change to how often the app asks ESPN.
