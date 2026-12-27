# What CLAUDE.md should carry

Report for [ticket 01](issues/01-investigate-what-claude-md-should-carry.md), 2026-12-27, against commit `038b894`. The owner accepted all of it the same day, and it was applied in tickets [02](issues/02-limit-claude-md-size.md), [03](issues/03-replace-claude-md.md) and [04](issues/04-tidy-the-other-agent-docs.md). Line numbers and sizes below are the old file's.

## Recommendation

**Cut CLAUDE.md from 19.3 KB to about 5.4 KB, and let `scripts/check.sh` keep it there.** The full replacement is written, and is now [CLAUDE.md](../../CLAUDE.md).

- **Most of the file repeats something an agent reads anyway.** The "Pick visibility", "Real-time" and "Auth" sections restate comments in the code they describe. An agent changing that code opens those files first.
- **Thirteen of its lines say something wrong or misleading today** ([list](#statements-that-are-wrong)). All of them describe how the code is built. None of your working rules has gone stale.
- **No new documents are needed.** The last retro suggested moving two sections to a new `docs/agents/live-updates.md`. That would be a second copy of the code comments, and it would go stale the same way.
- **What stays** is what an agent can't find by looking: your rules, the danger of touching the live database, the commands, and one line per area on what isn't obvious there.

The saving per session is modest: roughly 3,500 of the 57,000 tokens a session opens with, about 6%. The stronger reasons are that wrong statements mislead, and that your rules are easier to follow in a short file.

### What you need to decide

1. Replace CLAUDE.md with the draft? I recommend yes.
2. Which guard against regrowth? I recommend a size limit in `check.sh` plus one rule for tickets ([options](#keeping-it-small)).
3. Which follow-on tickets to file? There are [three](#follow-on-tickets).

## What the evidence shows

I went through 31 past session logs (2026-12-16 to 12-27), all 38 commits to CLAUDE.md in that time, the resolved tickets, and the code.

**Tickets caused the growth, not retros.** The ticket for this work assumed retros. These are the 36 commits since the file was 14.0 KB (`b0e5c8d`), each counted by how much it changed the file's size:

| Commits | Made it longer by | Made it shorter by | Net |
|---|---|---|---|
| 13 retros | 2.2 KB | 1.7 KB | +0.5 KB |
| 23 others: tickets, and fixes without one | 5.5 KB | 0.7 KB | +4.9 KB |

A ticket that changes some code also updates the paragraph describing it, and the paragraph gets longer each time. The change-stream paragraph was edited in five commits and never got shorter.

**Most sessions don't need most sections.** "Changed" means code the section describes changed during the session. "Looked" means it only searched or read there, which overstates need, since one broad search counts.

| Section | Size | Changed | Looked | Neither |
|---|---|---|---|---|
| Startup and wiring | 1.8 KB | 13 | 6 | 12 |
| Data model | 1.7 KB | 5 | 14 | 12 |
| Scoring | 1.8 KB | 7 | 13 | 11 |
| Week resolution | 0.6 KB | 0 | 14 | 17 |
| Pick visibility | 1.9 KB | 3 | 12 | 16 |
| Real-time | 2.8 KB | 5 | 7 | 19 |
| Background work | 1.5 KB | 5 | 9 | 17 |
| Auth and routing | 1.5 KB | 13 | 10 | 8 |
| Auth, without `/mcp` | 0.8 KB | 2 | 7 | 22 |
| Season rollover | 0.5 KB | 1 | 4 | 26 |

**Pointers work when they name the moment to use them.** All 21 sessions started with `/implement` opened `ticket-workflow.md` in their first tool call, though a memory note names it too. `CODING_STANDARDS.md`, whose pointer gives no moment, was open before the first code edit in 16 of 25 sessions. `domain.md`, also without one, was opened in 3 of 31. The draft gives every pointer a moment.

**Short rules with a reason change behaviour.** Before the search rule named `git grep`, 3 of 204 searches used it. Afterwards 366 of 414 did. No logged command has started the app with `go run .`, which would reach ops.

**Rules a script can check belong in the script.** CLAUDE.md already called certain functions "the one place" to decode under/over picks and Washington's two abbreviations. The analytics tickets broke both, and only review caught it. `check.sh` has blocked the common forms since.

**Descriptions of code go stale.** Past sessions found several more wrong statements: a link to a deleted test, how pick writes work, how days are grouped for scoring, the live-update event table, two line counts, and grading left out of the change-stream paragraph.

**Files that load themselves aren't reliable enough here.** Claude Code can load a folder's own CLAUDE.md when a file in that folder is opened. I tested it with temporary marker files, since deleted. It worked for the Read tool and for a plain `head` or `sed` on one file. It didn't for piped, chained or two-file commands, or `git grep`, which is how sessions here mostly read code. Of the 4 sessions that changed live-update code, 2 would have loaded such a file before their first edit; for pick code, 2 of 6.

**No paid trials were run.** The logs and the code settled every verdict. The one thing they can't show is how well agents do with the short file. The first few tickets after the change will show that for free.

## Verdict on every part

Line numbers are CLAUDE.md's. "Stay, shorter" means the draft has a trimmed version. "In comments" means the code comment at that place already says it.

### Opening, constraints and commands

| Line | Part | Bytes | Verdict | Why |
|---|---|---|---|---|
| 3 | "This file provides guidance" | 102 | Delete | Changes nothing an agent does |
| 11, 44, 57 | Lead-in sentences | 166 | Line 11 stays, the others go | Line 11 says your rules override an agent's defaults. The other two introduce lists that go |
| 7 | What the app is | 279 | Stay, shorter | Every session needs the one-line picture. `go.mod` holds the module name and Go version |
| 13 | HTMX is the bible | 244 | Stay | Your rule; 13 sessions changed templates |
| 14 | Minimal JavaScript | 83 | Stay, merged with 13 | Same rule |
| 15 | You run the app; smoke script | 651 | Stay, shorter | Added after a session's test run connected to ops. The options are in the script's header |
| 16 | You decide club rules | 684 | Stay, shorter | Added when you were being asked about code design. Used at step 3 of every ticket |
| 17 | Search the whole codebase | 370 | Stay, shorter | Added after a narrowed search missed season numbers in templates |
| 22–24 | `go build`, `go run .`, `air` | 222 | Delete | In the README. Agents shouldn't use `go run .`, and the README's version of it needs a warning (ticket 3 below) |
| 25, 27 | `check.sh`, a single test | 178 | Stay | Used in almost every session |
| 26 | `race.sh` | 114 | Stay | Only 2 sessions ran it, and nothing else says when to |
| 30 | Database-backed tests | 351 | Stay, shorter | The skipped-tests `NOTE` matters. The rest is in CODING_STANDARDS and the README |
| 32 | What passing means, the hook, standards | 236 | Stay, shorter | The hook set-up is in the header of `check.sh` |
| 34 | CLI tools, dev database command | 466 | Stay, shorter | The ops danger has to be seen before a tool is run |
| 36 | `go build ./...`, `go vet` warnings | 360 | Check | [codebase-cleanup 05](../codebase-cleanup/issues/05-make-whole-module-build-clean.md) adds the build to `check.sh`, and that line goes then. The line on old `go vet` warnings stays |

### Startup and wiring

| Line | Part | Bytes | Verdict | Why |
|---|---|---|---|---|
| 42 | `main.go` wires everything | 257 | Stay, shorter | Useful as a map. Its second sentence is wrong |
| 46 | Construction order | 541 | Delete | In comments in `services/pick_wiring.go`. Ticket mcp-server 14 removed the hand-wiring this warned about |
| 47 | Demo mode | 422 | Stay, shorter | The smoke script checks that it starts, but nothing says that a change to the main pages may be needed there too |
| 49 | Templates are parsed at start | 279 | Move | To the smoke script's header: "rerun after a template edit" |
| 51 | Config adapters | 184 | Delete | Wrong, and plain from `config/` |

### Data model and scoring

| Line | Part | Bytes | Verdict | Why |
|---|---|---|---|---|
| 55 | One document per member and week | 280 | Stay, shorter | It shapes all pick code |
| 59 | Fields filled in at read time | 277 | Stay, shorter | The warning is useful; the detail is partly wrong and is in comments |
| 60 | Pick writes | 369 | Stay, shorter | The function to save through has to be named: the lower-level one saves picks after Kickoff without complaint. The rest is in comments and CODING_STANDARDS |
| 61 | 98/99 and team abbreviations | 388 | Stay, shorter, and check | `scripts/check_team_codes.py` blocks `TeamID == 98` but misses `teamID == 98`, and doesn't notice use of the old team lists. Ticket 2 below widens it |
| 62 | Pick `source` | 223 | Delete | In comments in `models/pick.go`; 1 session looked |
| 63 | `LegacyPick` | 73 | Delete | Wrong: nothing uses the type |
| 67 | Two scoring eras | 178 | Stay, shorter | An agent could take the old path for dead code |
| 69 | Modern scoring rules | 598 | Delete, except one fact | The rules are in the glossary and comments. The weekday grouping moves to a comment (below) |
| 70 | Legacy categories | 307 | Delete | Wrong, and the code shows it |
| 72 | `MemoryParlayScorer` | 428 | Stay, shorter | That scores live only in memory isn't obvious. CODING_STANDARDS has the rule |
| 74 | `PickService` is the god object | 218 | Delete | CODING_STANDARDS has the rule |
| 78 | Weeks come from the schedule | 577 | Stay, shorter | One line does it. `models/schedule.go` explains the rest at length, and its tests guard it |

### Pick visibility

| Line | Part | Bytes | Verdict | Why |
|---|---|---|---|---|
| 82 | `ClubPicks` answers who sees what | 246 | Stay, shorter | A new page could otherwise read picks unfiltered |
| 84 | `Viewer` | 313 | Delete | In comments in `services/viewer.go` and `handlers/viewer.go` |
| 85 | `Week`, `Season`, `RevealedBetween` | 326 | Delete | In comments on each function |
| 86 | An error comes with no picks | 130 | Delete | In comments, and in CODING_STANDARDS |
| 87 | Where the rules are | 149 | Delete | One file away; the glossary has the times |
| 88 | The clock | 119 | Delete | In comments on `NewPickServices`, and in CODING_STANDARDS |
| 90 | Who reads through it | 343 | Delete | A list of callers, which a search gives |
| 92 | A member's own picks | 213 | Delete | In comments on `ClubPicks` |

### Real-time

| Line | Part | Bytes | Verdict | Why |
|---|---|---|---|---|
| 96 | How the live stream works | 1,304 | Stay as one line | Each fact is in comments in `handlers/sse_handler.go`. A test covers event names |
| 98 | Renaming an event; newlines | 131 | Check (exists), and move | `handlers/sse_event_contract_test.go` fails on a one-sided rename. The newline reason moves to a comment |
| 100 | `UseOOBSwap` | 488 | Stay, shorter | It catches people editing pages, who may never open the live-update code |
| 102 | Change stream and grading | 844 | Stay, shorter | Added after a session couldn't find where grading happens. The rest is in comments |

### Background work, auth, seasons and docs

| Line | Part | Bytes | Verdict | Why |
|---|---|---|---|---|
| 106 | "All optional via env flags" | 55 | Delete | Wrong |
| 108 | ESPN polling intervals | 588 | Delete | The function lists them |
| 109 | Play Labels carried between polls | 327 | Stay, shorter | That a poll replaces the whole `status` isn't obvious. The rest is in comments |
| 110 | Mock updater | 126 | Delete | README's settings table |
| 111 | Backups | 138 | Delete | README, "Backup Management" |
| 112 | Pick reminders | 95 | Delete | In comments; the glossary defines Pick Alert |
| 113 | Pruning agent hosts | 189 | Delete | In comments, and in the README |
| 117 | Cookie and route guards | 404 | Stay, shorter | Partly wrong; `main.go` lists the routes |
| 119 | Password reset | 373 | Delete | In comments in `handlers/auth.go` and `services/auth_service.go` |
| 121 | `/mcp` sign-in | 720 | Stay, shorter | Added because the cookie text misled anyone new to `/mcp`. README, ADRs 0001 and 0002 and the spec have the rest |
| 125 | Season rollover | 465 | Stay, shorter | "Build season lists from `SeasonsWithData`" stays. The README has the steps |
| 131 | Ticket workflow pointer | 184 | Stay | Opened every time |
| 135, 139 | Issue tracker, triage labels | 285 | Stay, merged | Each opened in 13 sessions, mostly when filing a ticket |
| 143 | Domain docs | 115 | Stay, reworded | Rarely opened; it now says when |

## Statements that are wrong

| Line | CLAUDE.md says | The code |
|---|---|---|
| 23 | `go run .` requires MongoDB | In development without it, the app starts in demo mode, as line 47 says |
| 42 | Handlers receive concrete service types | Five handlers take the `services.GameService` interface |
| 51 | Config is never passed around whole | The live-update and game display handlers each hold the whole config |
| 59 | `EnrichPickWithGameData` fills in the display fields | Only for a member's own week. Picks shown to others get them from `describePick` |
| 60 | Pick writes ignore picks on games past Kickoff | Also on games off the board. CODING_STANDARDS leaves that out too |
| 61 | One function decodes 98/99 | `models/pick.go` has two, and older code compares the numbers directly in five other Go files |
| 63 | The legacy importer uses `LegacyPick` | Nothing uses it |
| 69 | MCP groups days with `GroupPicksByDay`, and `CalculateUserDailyParlayScores` drops Tuesday games | MCP has its own `gamesByPacificDate`, with the same result. Tuesday is dropped one step later, in `calculateModernSeasonParlayScore` |
| 70 | Old seasons: Thursday, Friday from 2024, and Sat/Sun/Mon, all stored | Thursday counts as a bonus only in week 1 and Thanksgiving week, and Friday only in Thanksgiving week, 2023 included. Every other game is regular. Scores aren't stored |
| 78 | `GetNFLWeekForDate` is in `models/schedule.go` | It's in `models/pick.go` |
| 92 | Scoring reads picks through `PickService.GetUserPicksForWeek` | Club Scores read them through `ParlayService`'s own function. The comment on `ClubPicks` makes the same mistake |
| 106 | Every background job can be switched off by a setting | Pick reminders, the change stream, the reveal timer and the agent-host cleanup have no switch. Reminders stop only when email isn't set up |
| 117 | The `/api` subrouter needs sign-in | True but misleading: it holds only `/api/me`. `/api/games` and `/api/dashboard` are open to visitors, and `/api/login` is public |

I checked the other claims against the code and found nothing else wrong. Two reviewers then checked again and found four of the entries above, so a small one may still be missing.

Three code comments share these mistakes: `models/pick.go` (`ParlayBonusFriday`) and `models/parlay_score.go` on line 70's, and `services/club_picks.go` on line 92's.

## Repeated facts, and the one place for each

| Fact | Also said in | Keep it in |
|---|---|---|
| Daily Parlay rules, Void, Push | Glossary, code comments | Glossary |
| Reveal Time and who sees what | Glossary, CODING_STANDARDS, comments | Glossary for the rule, `services/club_picks.go` for how |
| Pick writes and the Kickoff lock | CODING_STANDARDS, comments | CODING_STANDARDS |
| HTMX first, little JavaScript | CODING_STANDARDS | Both: you set it, and the reviewer applies it |
| `UseOOBSwap` | CODING_STANDARDS, template comments | CODING_STANDARDS, plus the draft's one line |
| Event names match on both sides | CODING_STANDARDS, the contract test | The test |
| Scores go through the scorer | CODING_STANDARDS | CODING_STANDARDS, which wrongly says scores are stored |
| New logic stays out of `PickService` | CODING_STANDARDS | CODING_STANDARDS |
| Weeks come from the schedule | CODING_STANDARDS, comments | `models/schedule.go`, plus the draft's one line |
| Fixed clock, no debug time | CODING_STANDARDS, comments | CODING_STANDARDS |
| Smoke script options | Its header | Its header |
| Test Mongo | README, CODING_STANDARDS, the harness | README |
| Backups, mock updater, settings | README | README |
| Season rollover steps | README, `models/season.go` | README |
| `/mcp` sign-in design | README, ADRs, the spec | README and ADRs |
| Password reset | Comments | Comments |
| "Decided without asking" | `ticket-workflow.md`, a memory note | CLAUDE.md, since it applies outside tickets too |

## What moves, and the risk if it's missed

Four facts aren't written where an agent would meet them, so they move. No new file is needed.

| Fact | New place | Pointer line in the draft, word for word | If an agent misses it |
|---|---|---|---|
| Rerun the smoke script after a template edit, and wait for its `serving` line | Header of `scripts/smoke.sh` | "Start the app only with `scripts/smoke.sh`, which uses dev and a spare port; its header lists the options" | It tests the old page, or its first requests fail. Costs minutes |
| Club Scores group games by weekday name and drop Tuesday games ([mcp-server 16](../mcp-server/issues/16-daily-parlay-scoring-groups-by-weekday.md)) | Comment on `calculateModernSeasonParlayScore` | Table row "Scoring", start at "`services/parlay_service.go`" | It assumes scores and pages group days alike, and may repeat the known Tuesday mistake |
| A live message can't contain line breaks | Comment on `compactHTMLForSSE` | Table row "Live updates", start at "`handlers/sse_handler.go`" | A new message sent around that function arrives cut off. Unlikely, since both send paths already use it |
| `go build ./...` covers `cmd/` | `scripts/check.sh`, through codebase-cleanup 05 | "`go build ./...` # run after changing cmd/ or what it calls: check.sh doesn't build cmd/ yet", until that ticket is done | A CLI tool stops building unnoticed until a deploy |

The two comments depend on one sentence in the draft: "Most of the detail is in the comments at each starting point, so read them before changing anything there." If an agent skips it, this is what stands behind the costliest mistakes:

- **Hidden picks shown early**: tests cover the pages, live updates and MCP tools that exist. On a new page only the reviewer would catch it, so the draft names the one way to read picks.
- **A dropped live update**: the contract test, for event names. A wrong swap flag is caught only for the rows that have tests.
- **Picks changed after Kickoff**: the save function holds the lock, and the draft names it.
- **Writes to the live database**: nothing catches this one, so that rule stays in CLAUDE.md.

## Keeping it small

| Option | What it costs | Would it have worked? |
|---|---|---|
| **A. Size limit in `check.sh`** | About ten lines of script. An agent at the limit may cut a useful line to make room, so only you raise the limit | Yes: it stops every kind of commit |
| **B. Tickets only correct CLAUDE.md** | One sentence in `ticket-workflow.md`. Relies on agents following it | Mostly: commits outside retros made up 4.9 of the 5.4 KB of growth |
| C. A retro addition names what it replaces | One sentence, plus some friction at each retro | Barely: retros grew the file by only 0.5 KB |
| D. An audit like this every month or so | A session each time | It cleans up after the growth and doesn't prevent it |

**I recommend A and B.** The limit would be 7,000 bytes, about 1,600 above the draft. The sentence for B: "Change CLAUDE.md only to correct a line your change made false. A new fact about the code goes in a comment where the code is."

## The other files agents load

| File | Size | When it loads | Verdict |
|---|---|---|---|
| Memory index | 2.1 KB | Every session | Keep. Two notes are out of date: the live recorder note says Play Labels are still to be built, and the hidden picks note quotes a CODING_STANDARDS sentence that has gone |
| `CODING_STANDARDS.md` | 8.8 KB | 20 of 31 sessions, 32 of 61 subagents | Keep. It is the right home for review rules. The event-name rule can go, since a test covers it |
| `ticket-workflow.md` | 5.7 KB | Every ticket | Keep. It's followed closely |
| `issue-tracker.md` | 1.8 KB | 13 sessions | Keep |
| `triage-labels.md` | 1.2 KB | 13 sessions | Cut to the five labels and their meanings. Its table maps each label to itself |
| `domain.md` | 2.0 KB | 3 sessions | Cut by about half. Much of it describes repos with several glossaries, which this isn't |
| `implementer-brief.md` | 1.7 KB | Parallel tickets only | Keep |

Nothing in this report moves text into CODING_STANDARDS or the workflow file, since ticket sessions load those nearly as often.

## Size after the changes

| | Now | After |
|---|---|---|
| CLAUDE.md | 19,335 bytes | 5,382 bytes (the draft, measured) |
| Tokens, estimated at 4 bytes each | about 4,800 | about 1,300 |

Subagents load it too, so the 31 sessions loaded it up to 92 times.

## Seen on the way

Not part of this investigation. Ticket 04 corrected the README, and [ticket 05](issues/05-stop-logging-the-default-password.md) covers the password:

- **The app writes "Default password for all users: password123" to its log at every start**, on the live site too (`main.go`, three places). That breaks the rule that logs carry no secret, and it matters if any member still has the password they started with.
- **The README has three problems.** Its development set-up says `go run main.go` without warning that a `.env` like yours points that at the live database. It asks for Go 1.21, and it lists a `picks` collection where the app uses `weekly_picks`.

## Follow-on tickets

Smallest useful first:

1. **Stop the growth.** Add the size limit to `check.sh`, set at today's 19,335 bytes, and the ticket rule to `ticket-workflow.md`. Useful even if you reject the rest.
2. **Replace CLAUDE.md with the draft.** Move the three facts above that go into comments and the smoke script's header, correct the three wrong code comments, delete the unused `LegacyPick`, widen the 98/99 check, and lower the limit to 7,000 bytes. If codebase-cleanup 05 is done first, the `go build ./...` line goes too.
3. **Tidy the other docs.** Shorten `triage-labels.md` and `domain.md`. In CODING_STANDARDS, drop the event-name rule and correct the two rules noted above. Correct the two memory notes. In the README, fix the errors listed above.

If you'd rather keep CLAUDE.md as it is, a ticket correcting the thirteen wrong lines is still worth doing.
