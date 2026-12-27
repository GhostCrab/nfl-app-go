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

**Status:** resolved

**Labels**

- [x] Each row of the report's label table appears with the right team, and stays exactly as long as the table says
- [x] A score's label survives a timeout, the ad break, the extra point or two-point try, and a quarter break. It goes once the kickoff has been played
- [x] A score is labelled when its description comes before the score, with it, after it, or never. When it never comes, the drive's result and the score supply the label
- [x] A fumbled punt is labelled, though ESPN calls that drive's result `PUNT`
- [x] A defensive or kick-return touchdown names the team that scored. None was recorded, so test it with hand-built data
- [x] A score taken back is labelled only when ESPN's text says why. The halftime glitch in HOU @ PHI shows no "wiped out"
- [x] ESPN rewording a play changes no label, unless the play itself changed
- [x] A label outlives an app restart, and a missed update doesn't leave an old one stuck
- [x] A game that isn't live shows no label

**The rest of the strip**

- [x] "Red zone" shows only with a down to play, and not once the drive has ended in a touchdown or field goal
- [x] After a score the strip never shows a lone team name, or the made-up down ESPN sent for GB @ CHI
- [x] A quarter break says "End of Q1", with the next down still shown. Halftime reads as it does today
- [x] The over/under projection at a quarter break is the same number as before this change. It is worked out from the clock's text, which this ticket changes
- [x] "Red zone", "trending over", "trending under" and "Over" replace the all-caps forms in the strip, and nothing outside it changes
- [x] Labels are bold in the strip's normal text colour, in both themes

**Everywhere it shows**

- [x] The game list and the pick panels show the same thing on a page load and after a live update, for the member, other members and a Visitor. Labels add no way to see a hidden Pick
- [x] A label appearing or going reaches open pages by itself, without waiting for the score or clock to change
- [x] At 390px wide, the game list is no taller than today for any label, and no strip goes past two lines

**One template per row** (closes [architecture-review 03](../../architecture-review/issues/03-one-template-per-row.md))

- [x] A pick row and a game row each have one template, strip included, used by both the page and live updates
- [x] Only live updates set `UseOOBSwap`
- [x] Void rendering is still tested on the page and in live updates
- [x] architecture-review 03 is marked resolved, pointing here

**Tests**

- [x] The recorded sequences below are replayed through the app's normal update path, and what the page shows is checked at each step
- [x] The full check, `scripts/race.sh` and `scripts/smoke.sh` pass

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

## Comments

**2026-12-27.** Built in two commits: the row templates first, with nothing visible changing (6,080 renderings before and after were identical), then the labels.

**Built:**

- `services/play_labels.go` works out a live game's label on each update, from ESPN's last play, its result for the drive, the score, and the game as stored before. The label is stored in the game's live details, so it outlives a restart, goes with them when the game ends, and reaches open pages as a clock change does.
- `models/play_label.go` says what the strip shows: the label's text, "End of Q1", the down beside a label, and the red zone.
- One template per pick row and per game row, used by the page and live updates. This closes architecture-review 03.

**Tests:** the recorded sequences, plus a reworded interception and two quarter breaks, go through the update cycle one response at a time, each with a new updater as after a restart. The game's strip and both picks' strips are read after each, as the member, another member and a Visitor. Plays the recordings lacked are hand-built with the names ESPN used for them in its public 2026 play-by-play. A test through the real change stream shows that a label alone reaches every open page. Seams added beyond the acceptance list: none.

**Checked by hand:** all four recorded games replayed whole label every score, turnover and miss. At 390px, in headless Chrome with the longest names, every label leaves the game list at or under an ordinary play's two lines, no strip passes two, and labels are bold in the strip's own colour in both themes.

**Rules shown guarded:** [02-play-labels-in-the-live-strip.mutations](02-play-labels-in-the-live-strip.mutations), all of them.

**Deploy notes:** no new collection, index, setting, endpoint or startup step. Live games gain a few stored fields, which older code ignores. The stylesheet changes, so a browser holding the old one shows labels unbolded until it refetches. If ESPN's names for plays change, labels go missing and nothing else breaks.

**Owner's decision during the build (2026-12-27):** if ESPN doesn't report it, don't infer what happened. The review had led to checks that worked out a missed play from the down and who had the ball; they were removed. So when a timeout replaces a play ESPN never reported, the earlier label can stay until the next play.

**Decided without asking:**

- While a score or a wiped-out score takes the down's place, "Red zone" doesn't show, as in the ticket's table.
- "End of Q1" lasts the whole break, also once ESPN shows Q2 15:00. The fourth quarter reads "End of Q4" at 0:00.
- A score just before halftime keeps its label through halftime, until the kickoff.
- A penalty counts as the next play after a turnover or a miss, but not between a score and its kickoff.
- Sack-fumbles, muffed punts and fumbled kickoffs read "Fumble recovery". ESPN has its own names for the first two, and reports the third as the drive's result.
- A blocked field goal reads "Missed field goal". A blocked punt gets no label.
- If ESPN left out a live game's details, its label would go with its clock and down, as those do today. It never did in the recordings.

**Settled with the owner (2026-12-27):**

- A score, turnover or miss that ESPN reports only as the drive's result keeps its label. That is reporting, not inferring.
- A score is "wiped out" only if it had been labelled. A touchdown nullified before that shows nothing, though ESPN reports it (about 1 game in 4).
- A turnover on downs gets no label (about 1.2 a game). The glossary now says so.
- A timeout never replaces the field position or a label. Confirmed as built: in the four recorded games 107 timeouts and warnings kept the down on show, and the other 18 followed a score and kept its label. The strip doesn't mention the timeout itself; the owner is fine with it being shown in addition, but doesn't need it.

**Retro (2026-12-27):** four changes. Reviewers are told that live display reports only what ESPN reports. The workflow asks for a pass over every "Decided without asking" line before saying nothing is open. The four recorded games are a test (`services/testdata/espn/live/four_games.jsonl.gz`, with every label change listed beside it). A mutations file can name its own tests on a `# run:` line.
