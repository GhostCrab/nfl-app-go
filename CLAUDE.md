# CLAUDE.md

NFL Parlay Club: a server-rendered Go web app (MongoDB, HTMX, SSE) for a pick'em pool. Each Game Day's picks must win together as a **Daily Parlay**. `GLOSSARY.md` defines the club's terms and rules.

## Working constraints

These come from the project owner and override default instincts:

- **HTMX is the bible.** Follow [htmx.org/docs](https://htmx.org/docs/) and [hx-swap-oob](https://htmx.org/attributes/hx-swap-oob/), and review the [SSE extension](https://htmx.org/extensions/sse/) before changing live updates. Write custom JavaScript only where no HTMX attribute can do the job.
- **Run the app and the CLI tools against the dev database only.** Dev is port 27018; 27017 on the same host is ops, the live club's data. `DEVEL_DB_PORT=27018` in `.env` sends local runs to dev. Start the app only with `scripts/smoke.sh`, which also uses a spare port and turns email off; its header lists the options, such as `SMOKE_SERVE=1` to leave it up for a browser. Run a CLI tool with `go run ./cmd/<tool>` and check that its log names port 27018. Runs against ops are the owner's, and so is trying out the features.
- **The owner decides club rules; you decide the code, in view.** The owner is an experienced programmer who doesn't read this codebase. Club rules are what a club member can do, see or score, and when, and what the admin can override. Ask only when the answer would change a `GLOSSARY.md` entry or something a member would notice in how the pool plays. Settle everything else yourself and list it under "Decided without asking" in the ticket's Comments, one line each on the behavior it gives, so the owner can spot anything out of spec.
- **Search the whole codebase.** `git grep -n --untracked "pattern"` from the repo root, with no path or file type on the first pass: templates hold domain logic too, in inline JS and `{{if}}` branches on the season.

## Commands

```bash
scripts/check.sh    # what "passing" means: build, all tests, gofmt, guards; the pre-commit hook runs it
scripts/race.sh     # race detector; run after changing SSE, timers or other concurrent code
go build ./...      # run after changing cmd/ or what it calls: check.sh doesn't build cmd/ yet
go vet ./...        # its unkeyed-field and IPv6 warnings are old, not yours
go test ./models/ -run TestCurrentWeekRollsForwardWhenAWeekFinishes -v   # one test
```

`check.sh` prints a `NOTE` when it skipped the database-backed tests because the test Mongo is down: README, "Running tests".

## Where things are

`main.go` wires everything. Services that deal with picks are built together in `services/pick_wiring.go`, which the test harnesses call too. Most of the detail is in the comments at each starting point, so read them before changing anything there.

| Changing | Start at | What you wouldn't guess |
|---|---|---|
| Stored picks | `models/pick.go` | One `weekly_picks` document per member and week holds all their picks. A pick read straight from Mongo isn't ready to display. Save a member's picks only through `PickService.UpdateUserPicksForScheduledGames`, which holds the Kickoff lock. |
| Team IDs | `models/team_id.go`, `models/pick.go` | A pick's team ID of 98 or 99 means under or over. Use the functions in these two files: older copies of the team list survive elsewhere, and one calls itself definitive. |
| Other members' picks | `services/club_picks.go` | The only way to read them, on any page, live update or tool. |
| Grading | `gradeGame` in `handlers/sse_handler.go` | It runs when a stored game's `state` changes, whichever process wrote it, a CLI tool included. The change stream carries the write here, which grades the picks, re-scores the week and updates open dashboards. An Admin Correction grades its own picks as it saves them. |
| Scoring | `services/parlay_service.go` | `models.IsModernSeason` splits two sets of rules, and both are live, since members open past seasons. Club Scores are kept only in memory and rebuilt at start. |
| Live updates | `handlers/sse_handler.go` | Sends HTML, not JSON, from templates the pages share. Only it sets `UseOOBSwap`: a page that does empties the picks on a week switch. |
| Weeks | `models/schedule.go` | Weeks come from the games' posted start times, never from calendar arithmetic. |
| ESPN polling | `services/background_updater.go` | Each poll replaces a live game's whole `status`, so anything kept there must be carried over. |
| Seasons | `models/season.go` | Build any list of seasons from `SeasonsWithData`. |
| Sign-in | `middleware/auth.go` | An agent calls `/mcp` with a token from the app's own OAuth server, `agentauth/`, not with the site's cookie. Read `.scratch/mcp-server/spec.md` before changing either, and ADR 0002 before touching the cookie's settings. |
| Pages `/` and `/games` | `main.go` | Without a database, development serves them from a separate block near the top, with no picks or sign-in. A change to what they need may belong there too. |

## Docs to read when

- **Working a `.scratch/` ticket** (`/implement <ticket>`): follow `docs/agents/ticket-workflow.md`, including its step marker and per-step commits on `main`.
- **Writing or reviewing code**: `CODING_STANDARDS.md`.
- **Creating or triaging an issue or spec**: `docs/agents/issue-tracker.md`, and `docs/agents/triage-labels.md` for `Status:` values.
- **Naming a domain concept, or changing a recorded decision**: `docs/agents/domain.md`, `GLOSSARY.md` and `docs/adr/`.
