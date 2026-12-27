# Coding Standards

Judgement calls a reviewer applies to a diff. Mechanical rules (build, tests, gofmt, doc links resolve, paths named in agent docs exist) are enforced by `scripts/check.sh` and are not repeated here.

## Front end

- **HTMX first.** Interactivity is server-rendered HTML plus HTMX attributes (`hx-get`, `hx-swap`, `hx-swap-oob`, `sse-swap`), following htmx.org/docs and its SSE extension. Custom JavaScript appears only where no HTMX attribute can do the job, and the diff should say why.
- **`UseOOBSwap` comes only from SSE.** Shared templates rendered by both page handlers and the SSE handler emit `hx-swap-oob` only when the data sets `UseOOBSwap`, and only the SSE path sets it. A page handler that sets it empties the picks container on week switches.
- **SSE event names are a two-sided contract.** A renamed or new event changes the broadcaster and every `sse-swap` consumer in the same diff.

## Domain and services

- **Glossary language.** Identifiers, tool descriptions, and user-facing text use the terms in `GLOSSARY.md` (Club Member, Pick, Spread Pick, Over/Under Pick, Game Day, Daily Parlay, Locked Line, Pick Alert) and not the words it lists under _Avoid_.
- **A function does what its name says.** A stub that returns its input unchanged, or a comment saying the real version comes later, is a defect. A member-facing email is rendered by a function the tests call, and the test checks that the member's name and every field appear and no `{{` is left.
- **New logic lives in a specialized service, `models`, or the consuming package.** `PickService` grows only by delegation.
- **Ports are defined where they are consumed**, as a narrow interface in the package that uses them, with an adapter over concrete services.
- **Prefactors fit their consumers.** A function built for a later ticket takes the types that ticket's package already holds (its ports, such as `mcpserver.ClubData`), and not only what today's caller has.
- **Club member IDs start at 0.** The seeded members are 0–6, so 0 is a real member. Represent "no member" with its own flag or -1, and validate an ID with `>= 0`.
- **Weeks come from the schedule index** (`models.CurrentWeek`, `GetNFLWeekForDate`). Game Days are Pacific-time dates. Calendar arithmetic for weeks is a defect.
- **Score changes go through `MemoryParlayScorer`**, so in-memory, broadcast, and stored scores stay aligned.
- **Pick writes go through `UpdateUserPicksForScheduledGames`** (or a method built on it), so the change stream fans the write out to dashboards. The pick service enforces Kickoff itself: it reads the week's game states fresh, ignores incoming picks on games past Kickoff, leaves their stored picks as they were, and returns those games. Callers don't filter. An Admin Correction goes through `CorrectUserPicks`, and only the admin branch of the site's pick submission calls it.
- **Kickoff is judged only through `models.Game.PastKickoff`**, the game's reported state. A `game.Date` comparison means the posted start time, which only Reveal Time, Game Day grouping and Pick Alert use. A pick lock, a disabled form control or an "unstarted games" count keyed off `game.Date` is a defect.
- **Live display reports what ESPN reports.** A label or status comes from a field ESPN sent, and holds until ESPN sends something else. A play ESPN never reported is an accepted gap, so a finding about one asks for no code.

## Visibility and access

- **Other members' picks are read through `services.ClubPicks`**, for a `services.Viewer`, before reaching any page, live update, API, or MCP tool. A live update carrying picks goes through `SSEHandler.sendClubWeek`, never `BroadcastToAllClients`. Picks stay hidden until their Reveal Time, and none are sent when they can't be judged. Keep that to the simple rules in place: never trade app integrity or simplicity for pick secrecy. Unlikely cases (a moved, postponed or cancelled game, or a hint about who picked a game) get a best effort, not extra machinery. Tests of a path that shows picks must fail when its read gets the wrong week, the wrong viewer or the wrong "now".
- **If picks can't be judged, show none.** An error from `ClubPicks` never falls back to unfiltered picks.
- **Admin Mode comes only from `services.ViewerFor`**, given the request's authenticated user. Never compare a member ID to decide it: `models.User.IsAdmin` does.
- **Logs carry no secret**: no password, token or link that signs someone in or sets a password. An error from another system can quote what we sent it, so log its code, not its words.
- **Acting member comes from the authenticated identity**, never from a request parameter, except in explicit admin flows on the website.

## Docs

- **A deleted or renamed path leaves no mention in current docs**: CLAUDE.md, CODING_STANDARDS, GLOSSARY, `docs/`, and specs still in use, such as one CLAUDE.md links as current design. `scripts/check.sh` checks backticked paths in the always-loaded docs. The reviewer covers specs and prose mentions. Resolved tickets' Comments are history and stay as written.

## Tests

- **Tests assert observable behaviour** at the agreed seams: tool results, HTTP responses, stored documents. They avoid internal call order or private structs.
- **The seams.** Tickets name where a test sits, and a test sits at the seam its ticket names:
  - **Unit**: a pure function in `models` or `services` called directly, table-driven, in the style of `models/schedule_test.go`. ESPN conversion tests decode the real events in `services/testdata/espn/`.
  - **Seam 1, the MCP protocol boundary**: the SDK's in-memory client against the MCP server, over a fake `mcpserver.ClubData` seeded with games, picks and a fixed "now".
  - **Seam 2, the HTTP auth boundary**: `httptest` against the real router and handlers, with faked token, client and user stores.
  - **Seam 3, the test harness**: real services and repositories over a `mongotest` database. Handler tests over real templates sit here too, built from `clubSite` (`handlers/club_site_mongo_test.go`). ESPN stands in as an `httptest` server (`services/update_cycle_test.go`). Tests in `services` that need the harness are `package services_test`, since `mongotest` imports `config`, which imports `services`. They reach unexported code through hooks in `services/export_test.go`.
- **Time-dependent tests fix "now" in `America/Los_Angeles`**, in the style of `models/schedule_test.go`. Use a table when cases differ only in their inputs, and a named test per scenario when the setup or assertions differ. Agent token and code expiry is the exception: the MCP SDK checks token expiry against the real clock, so the sign-in server's test clock starts at the real time and moves forward from there.
- **Database-backed tests use the test harness** (its own prefixed throwaway database) and never contact ESPN or the ops database.
- **A write that clears a field is tested at Seam 3.** Mongo's `$set` leaves an `omitempty` field's old value in place, and a fake store hides that.
- **A rule that reads what a database change contains is tested through the real watcher** at least once (`handlers/watched_changes_mongo_test.go`), since a hand-built `ChangeEvent` can carry fields the watcher never sends.
- **Each rule a change adds is guarded by a test.** `scripts/mutate.sh` breaks the rule and reports `guarded` when a test fails. `did not build` is inconclusive; reword the mutation until it compiles. An `unguarded` rule gets a test that catches it, or goes in the ticket's Open decisions as a mutation no test can catch because it doesn't change behaviour, with the reasoning.
- **Schedule rules are tested against irregular weeks**: a Wednesday opener, a game moved later within its week (the 2020 PIT–BAL Wednesday game), and a week whose Game Days span a Wednesday. A regular Thursday-to-Monday week hides rules that key off a week's first game.
- **Fixture games carry a line.** A completed game without `Odds` grades pending, and a pending pick zeroes a Daily Parlay. A scheduled game without one is Off the board once its week's Locked Line has passed by the real clock, so its picks are refused. Give every fixture game a line, except one a test leaves without on purpose. A re-score test keeps one game of its category unfinished, or `checkAndTriggerScoring` re-scores the week on its own and the test can't tell whether the change under test did it.
- **The clock is set at construction.** `services.NewPickServices`, the pick form and the analytics page take a `now`: `time.Now` in `main`, a fixed moment in tests. A test that needs time to pass hands in a function reading a variable it changes. Production code has no way to set the clock, and only demo mode and `MOCK_UPDATER_ENABLED` invent a game's state, so a test that wants a game under way stores it that way.
