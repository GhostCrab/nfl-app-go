# What ESPN sends when a team scores, and what our dashboard could show

From the four recorded games: HOU @ PHI (Thursday Dec 24), GB @ CHI, BUF @ DEN and LAR @ SEA (Friday Dec 25, 2026). They hold 737 plays, including 15 touchdowns, 14 field goals and 9 turnovers.

**In short:** ESPN describes nearly every play in plain words, in the response the app already reads every 5 seconds. We throw that away. Showing it needs no new requests. We also found a bug: about half the time our page says RED ZONE, nobody is in the red zone.

## Was it all recorded?

Yes. Every game ran from at least 16 minutes before its first play to 15 minutes after the final, and the recorder never restarted. ESPN timed out 26 times in 26,000 requests. The longest gap on either feed was 14 seconds. Our page's live connection never dropped.

## What we learned

**1. The delay is ESPN's, not ours.** Seconds from the snap until the score shows (typical / worst):

| | Touchdown | Field goal |
|---|---|---|
| ESPN's scoreboard, which the app reads | 52 / 82 | 29 / 35 |
| ESPN's per-game feed, which it doesn't | 58 / 92 | 36 / 49 |
| Our page | 54 / 81 | 28 / 38 |

Our page showed all 617 score and clock changes, typically within a second of the recorder seeing them and never more than 7 seconds later. Polling faster could save a few seconds out of 30 to 50.

**2. Touchdowns arrive in two steps.** 14 of 15 showed 6 points first, then the extra point or two-point try, typically 20 seconds later and once 136. The other was a failed two-point try. ESPN names both steps. GB @ CHI, second quarter:

| After the snap | ESPN's last play | Our page |
|---|---|---|
| 46 s | "J.Love pass deep right to M.Golden for 22 yards, TOUCHDOWN." | GB 6, CHI 7, RED ZONE |
| 66 s | "(Trey Smack Kick)", type Extra Point Good | GB 6, CHI 7 |
| 78 s | "Official Timeout at 05:00." | GB 7, CHI 7, RED ZONE |

**3. The score and its description don't always arrive together.** Of 29 scores, 14 came with their description, 8 came 8 to 12 seconds after it, and 4 came before it. The other 3, all field goals, never got one: a timeout replaced the kick as the last play. ESPN also sends a result for the drive (`TD`, `FG`, `INT`, `FUMBLE`), and that named all 29 scores. It missed 2 of the 9 turnovers, both fumbled punts. Between the two signals, every score and turnover was covered.

**4. RED ZONE stays on after every score.** ESPN leaves its red-zone flag on through the ad break, and we repeat it. Our page said RED ZONE for 140 minutes over the four games. For 73 of those there was no down to play. It happened after all 29 scores, even a 57-yard field goal, and typically lasted 2 minutes.

**5. After a score, the clock stops and the down goes blank.** The clock stays at the time of the score. The down and distance come back about 3½ minutes later, after the ads and the kickoff. In between ESPN often names only a team, so our page shows a lone "GB". ESPN never dropped the block of live details during play, which was an open question before recording.

**6. Scores do get taken back.** It happened twice:

- **GB @ CHI, third quarter:** Chicago's field goal tied the game at 10. A penalty wiped it out, and 64 seconds later the score went back to 10-7. ESPN's text said "NULLIFIED by Penalty". Our page just dropped the 3 points.
- **HOU @ PHI, halftime:** the score went from 10-7 to 7-7 and back within 10 seconds. That was a glitch at ESPN.

Descriptions get corrected too. One interception was first returned 14 yards from the 8, then 17 yards from the 4, within 30 seconds. One incomplete pass became a 27-yard catch after a review.

**7. Turnovers look like nothing on our page.** Only the team and the down change. ESPN says "INTERCEPTED by D.Thieneman" at that same moment.

**8. The end of a quarter isn't labelled.** Halftime shows "Q2 Halftime". Other quarters show "Q1 0:00" with the next down.

**9. The per-game feed isn't worth it.** It was typically 10 seconds *behind* the scoreboard, and first for only 36 of 707 plays. It is an extra request per live game per poll, and grows to about 660 KB before compression. The scoreboard covers every game in one request, though about 4% of plays never appeared there as the last play. The per-game feed's one real advantage is the full play-by-play.

Not seen in these games: overtime, a delay, a postponement, a safety, or a defensive or kick-return touchdown.

## What we'll build (owner, 2026-12-26)

A phone has no room for a line of play text: it made a list of five live games a third taller. Instead a short **Play Label** (GLOSSARY.md) goes in the strip that already sits under each live game and each live pick.

| Moment | Label | Stays until |
|---|---|---|
| Touchdown, field goal, safety | **Touchdown GB**, **Field goal PHI**, **Safety DEN** | the kickoff has been played |
| Interception, lost fumble | **Interception SEA**, **Fumble recovery DEN** | the next play |
| Missed or blocked field goal | **Missed field goal HOU** | the next play |
| Score taken back | **Field goal wiped out**, **Touchdown wiped out** | the next play |

- **Which team:** a turnover names the team that ends up with the ball, a score the team that scored, and a miss the team that kicked.
- **Where it goes:** straight after the clock. After a score or a wiped-out score it takes the place of the down. After a turnover or a miss the new down follows it. The down drops its team name when the label already gives it.
- **Through the ad break:** a timeout doesn't replace the label. An extra point or two-point try doesn't change it.
- **Missing descriptions:** when ESPN never describes a score, its result for the drive and the score itself supply the label.
- **Nothing is deduced (owner, 2026-12-27):** when ESPN doesn't report a play, the strip doesn't work out what happened. A label comes from ESPN's last play or its result for the drive, and holds until ESPN reports something else.
- **Score taken back:** labelled only when ESPN's text says why. A score that dips and returns, like the halftime glitch, gets no label.
- **Look:** bold, in the strip's normal text colour. Colour stays reserved for red zone, trending over and pick results.
- **No all caps in the strip:** "Red zone", "trending over", "trending under", "Over". The rest of the page stays as it is.
- **Red zone:** shown only when there is a down to play and the drive hasn't already ended in a score. On these games that removes all 73 wrong minutes, and another 3½ where ESPN sent a made-up down.
- **Quarter breaks:** "End of Q1" in place of "Q1 0:00", with the next down still shown. Halftime stays as it is.

Checked with mocked-up pages at phone width, using the site's own styles: the game list stays the same height for every label. On a pick panel, a fumble recovery or missed field goal takes a second line on a spread pick until the next play. Nothing takes a third.

An ordinary play shows no text. Not building for now: play descriptions, drive summaries, chance of winning, timeouts left, or labels for agents. The polling rate and the per-game feed stay as they are.

## Added after the spec (owner request, 2026-12-27)

- **Halftime reads "Halftime".** The quarter is gone from beside it, in the game's strip and in each pick's.

## Looking closer

On the Pi, from the repo folder. The first command takes about 45 seconds:

```
python3 scripts/live_recorder/analyze_live.py overview
python3 scripts/live_recorder/analyze_live.py plays --game 401873141
python3 scripts/live_recorder/analyze_live.py moment --game 401873141 --play 4018731411751
```
