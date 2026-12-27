# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

NFL Parlay Club — a server-rendered Go web app (MongoDB + HTMX + SSE) for a pick'em pool with **daily parlay scoring**: each game day's picks must form a winning parlay independently, rather than scoring a week as a whole. Module name is `nfl-app-go`; `go.mod` targets Go 1.25.

## Working constraints

These come from the project owner and override default instincts:

- **HTMX is the bible.** Follow [htmx.org/docs](https://htmx.org/docs/), the [SSE extension](https://htmx.org/extensions/sse/), and [hx-swap-oob](https://htmx.org/attributes/hx-swap-oob/). Review the SSE docs before changing real-time behavior.
- **Minimal JavaScript.** Server-side rendering and HTMX attributes over custom JS.
- **The owner runs the app and owns the port.** To verify it starts, run `scripts/smoke.sh`: it boots the app on a spare port against the dev database (a copy of ops on port 27018; `scripts/refresh_dev_db.sh` re-copies it), checks the logs, calls `/mcp`, and stops. `SMOKE_SERVE=1` leaves it running for a browser or agent test once it prints `serving http://…`: wait for that line before sending requests, and rerun it to restart after a template edit (`SMOKE_DEV_ACCESS=0` to require real sign-in). `.env` points a plain `go run .` at the ops database, so start every run of your own through the smoke script. The owner tests actual functionality.
- **The owner decides club rules; you decide the code, in view.** The owner is an experienced programmer who doesn't read this codebase. Club rules are what a club member can do, see or score, and when: making and changing picks, seeing others' picks, grading, scoring, reminders, and what the admin can override. [GLOSSARY.md](GLOSSARY.md) defines them. Ask the owner about a decision only when its answer would change a glossary entry or something a member would notice in how the pool plays. Settle every other decision yourself and list it in the ticket's Comments under "Decided without asking", one line each on the behavior it gives, so the owner can spot anything out of spec.
- **Search the whole codebase, unrestricted.** `git grep -n --untracked "pattern"` from the repo root, no path narrowing (no `-- '*.go'`) on the first pass: templates hold domain logic too, in inline JS (season and week navigation) and `{{if}}` branches on the season. It reads tracked and new files alike and skips ignored ones: the `backups/` dumps and build binaries.

## Commands

```bash
go build -o nfl-app .          # build the server (the root package only)
go run .                       # run; requires MongoDB + .env
air                            # hot reload (builds to ./tmp/main, watches go/html/tmpl)
scripts/check.sh               # THE check: build, all tests, gofmt on changed files, guards
scripts/race.sh                # race detector, in Docker; run after changing SSE, timers or other concurrent code
go test ./models/ -run TestCurrentWeekRollsForwardWhenAWeekFinishes -v   # single test
```

**Database-backed tests** use [database/mongotest/](database/mongotest/): `mongotest.New(t)` gives a test its own throwaway database. Build real repositories and services over it and seed hand-built fixtures. `scripts/check.sh` runs them against the local test Mongo and prints a `NOTE` when it is down; starting it is in the README's "Running tests".

`scripts/check.sh` is the source of truth for what "passing" means. The pre-commit hook runs it on staged files once a clone has `git config core.hooksPath .githooks`. Review standards live in [CODING_STANDARDS.md](CODING_STANDARDS.md).

**Each CLI tool is its own package under `cmd/`**, built and run by path: `go run ./cmd/manual_backup`, `go build -o scripts/restore_backup ./cmd/restore_backup`. Run one against the dev database with `DB_PORT=27018 DEVEL_DB_PORT=27018 go run ./cmd/<tool>`, and check that its log names port 27018. Without those overrides `.env` points it at ops, where `import_legacy` writes without asking: runs against ops are the owner's. `scripts/` holds only shell and Python.

`go build ./...` succeeds, so a failure is yours. `scripts/check.sh` doesn't compile `cmd/` yet (codebase-cleanup ticket 05), so run `go build ./...` yourself after changing a tool or anything a tool calls. `go vet ./...` emits pre-existing warnings (unkeyed `primitive.E` literals, IPv6 address formats in `email_service.go`); don't read those as regressions.

## Architecture

### Startup and wiring

[main.go](main.go) is the single composition root: it loads config, connects Mongo, constructs every repository/service/handler, registers routes, and starts background goroutines. There is no DI container, and handlers receive concrete `*services.X` types.

Two things about this wiring are easy to break:

1. **Order-dependent two-phase construction.** `services.NewPickServices` ([services/pick_wiring.go](services/pick_wiring.go)) builds the pick service, parlay service, `MemoryParlayScorer` and `ClubPicks`, most of which refer to each other. `main` and every test harness call it, so wire a new pick-related service there. `main` then warms the scorer (`InitializeClubScores`), builds the handlers (`sseHandler.SetServices(...)`), and only then calls `SetBroadcaster` on the pick and parlay services, since the broadcaster is the SSE handler.
2. **Graceful degradation to demo mode.** If the Mongo connection fails in production, `main` exits so systemd retries it (after a reboot the app can start before Mongo). In development it parses templates, spins up `services.NewDemoGameService()`, serves only `/` and `/games`, and returns. Demo mode has no picks, auth, or parlay scoring. Changes to the normal path often need a matching look at this early-return block.

Templates are parsed once at startup from `templates/*.html` plus `templates/partials/*.html`, with helpers from [templates/template_funcs.go](templates/template_funcs.go). Because they're parsed at boot, template edits need a restart (`air` handles this — it watches `.html`).

Config is centralized in [config/config.go](config/config.go) (`.env` via godotenv) and exposed to consumers through `To*Config()` adapter methods rather than passing `*Config` around.

### Data model: one document per user-week

The central collection is `weekly_picks`, and the shape drives much of the code. One `WeeklyPicks` document per `(user_id, season, week)` holds all of that user's picks as an **embedded `[]Pick` array** — picks are not their own collection. See [models/pick.go](models/pick.go).

Consequences worth knowing before you touch pick code:

- A `Pick` carries denormalized `UserID`/`Season`/`Week` copied down from its parent document, plus `bson:"-"` display fields (`TeamName`, `PickDescription`) that services populate at read time via `EnrichPickWithGameData`. A pick read straight from Mongo is not display-ready.
- Pick writes rewrite the whole week document (`UpdateUserPicksForScheduledGames` upserts it once, so one change-stream event). It holds the Kickoff lock (`models.Game.PastKickoff`): picks on games past Kickoff are ignored and returned, and their stored picks stay. The admin's Admin Correction goes through `CorrectUserPicks` instead (CODING_STANDARDS, "Pick writes").
- `TeamID` is overloaded: a real ESPN team ID means a spread pick, while **98/99 mean under/over**. `DeterminePickTypeFromLegacyTeamID` is the one place that decodes this. New code maps team abbreviations through `models.ESPNTeamID` / `models.TeamAbbreviation` ([models/team_id.go](models/team_id.go), which accepts WAS and WSH), not the older private copies in `services` and `handlers`.
- A pick records `source` (`web` from the site, `agent` from `/mcp`). Picks stored before it existed have none, so read it through `Pick.MadeBy()`. It is stored only: `json:"-"`, never rendered or returned to other members.
- `LegacyPick` is a separate flat shape used only by the legacy importer.

### Scoring: two eras

`models.IsModernSeason(season)` (`season >= 2025`, in [models/game.go](models/game.go)) forks the scoring model, and both paths are live because historical seasons are queryable:

- **Modern (2025+): daily parlays.** Each Game Day scores independently via `CalculateDailyParlayPoints`. Pages and MCP group picks by the game's *Pacific-timezone date* (`GroupPicksByDay`), but club scores (`ParlayService.CalculateUserDailyParlayScores`) group by Pacific *weekday name* and drop Tuesday games: ticket 16. Rules: minimum 2 picks for the day, any loss zeroes the day, any pending pick zeroes the day, pushes neither score nor fail but do count toward the 2-pick minimum, a void pick (its game postponed or cancelled) scores like a push, and points equal the number of winning picks.
- **Legacy: three categories.** `ParlayCategory` splits a week into `regular` (Sat/Sun/Mon), `bonus_thursday`, and `bonus_friday` (2024+), scored by `CalculateParlayPoints` with the same win/loss/push logic. `ParlayScore` persists these as `regular_points` / `bonus_thursday_points` / `bonus_friday_points`.

`MemoryParlayScorer` ([services/memory_parlay_scorer.go](services/memory_parlay_scorer.go)) keeps every season's club scores in memory, so showing them never recalculates them (a live update with picks or scores still reads the week's picks from Mongo, once per distinct viewer: `sendClubWeek`); `InitializeClubScores` warms it at boot. Score mutations should go through the scorer so in-memory and broadcast state stay aligned.

`PickService` is the god object and delegates to `ParlayService` and `ResultCalculationService` through the fields `NewPickServices` fills in. New scoring logic belongs in the specialized service, not in `PickService`.

### Week resolution: schedule index, not arithmetic

Don't compute an NFL week from the calendar. At boot, `main` calls `models.RegisterScheduleFromPtrs(currentSeason, games)` to index real kickoff times, and `models.CurrentWeek` / `GetNFLWeekForDate` ([models/schedule.go](models/schedule.go)) resolve weeks from that index. `nflWeekFromCalendar` is only a fallback for seasons with no indexed schedule — openers and holiday games move year to year, which is what the calendar heuristic gets wrong. [models/schedule_test.go](models/schedule_test.go) pins this behavior (Wednesday openers, midweek holiday games, week rollover).

### Pick visibility

Other members' picks are hidden until each game's Reveal Time (GLOSSARY.md). `services.ClubPicks` ([services/club_picks.go](services/club_picks.go)) answers which of them a viewer may see. `NewPickServices` builds it, as `PickServices.ClubPicks`.

- **A `services.Viewer`** ([services/viewer.go](services/viewer.go)) is a member, a Visitor (the zero value) or the admin in Admin Mode. Handlers get one from `viewerFromRequest` ([handlers/viewer.go](handlers/viewer.go)); code that has only a member ID uses `services.MemberViewer`, which is never in Admin Mode.
- **`Week`** returns an entry for every club member, picks or not: the visible picks ready to display, hidden counts by day (`models.HiddenPickDays`), Game Day groups and Club Score points. **`Season`** returns a season's visible picks as stored. **`RevealedBetween`** returns the weeks with a Reveal Time between two moments.
- **An error comes with no picks**, and a caller that gets one shows none. A pick whose game is unknown is withheld from everyone.
- **The rules** are plain functions of a game and a moment in [services/reveal_time.go](services/reveal_time.go), evaluated in `America/Los_Angeles`.
- **The clock** is the `now` given to `NewPickServices`, fixed at construction. Nothing on the running app can move it.

The dashboard page, the live updates, analytics and `/mcp` all read other members' picks through `ClubPicks`. Analytics is the same page for everyone, so it reads as a Visitor. `/mcp` reads as the agent's member. `VisibilityTimerService` asks it every minute which weeks had a Reveal Time since its last check, and sends those weeks' sections.

A member's own picks are a different question. `PickService.GetUserPicksForWeek` answers it for the pick form, reminders and scoring, and `/mcp` reads its member's week from the repository. Neither hides anything.

### Real-time: SSE + out-of-band swaps

[handlers/sse_handler.go](handlers/sse_handler.go) is the only broadcast path. It keeps a client registry, a heartbeat, and renders **HTML fragments** (not JSON) that HTMX swaps in. Each connection has a `services.Viewer`, from `viewerFromRequest` (the dashboard opens its stream with `?admin=true` in Admin Mode), and its own message numbers from 1: `SSEClient.send` is the only way to send, and a message dropped on a full buffer uses up its number, so the page sees the gap and refetches once. `BroadcastToAllClients` ignores the viewer, so it never carries picks. Every event with picks or Club Scores goes through `sendClubWeek`, which reads the week from `ClubPicks` and renders it once per viewer, and sends a viewer nothing if their picks can't be judged. Ids that differ by week (`user-picks-*`, `club-scores-*`) carry the season and week, so a page showing another week ignores the update. Event names are a contract with the templates' `sse-swap` attributes, pinned by [handlers/sse_event_contract_test.go](handlers/sse_event_contract_test.go): every event the server sends needs a listener in [templates/dashboard.html](templates/dashboard.html), or the browser drops it and the page goes stale. Find the events with `git grep -n --untracked "BroadcastToAllClients(\|\.send(\|sendClubWeek("`.

Renaming an event means editing both sides. Fragments pass through `compactHTMLForSSE` because SSE frames can't carry raw newlines.

**The `UseOOBSwap` flag.** Shared templates like `user-picks-block` are rendered both by normal navigation and by SSE. The template emits `hx-swap-oob="true"` only when the data dict sets `UseOOBSwap` (true from the SSE handler, false/absent from page handlers). Getting this backwards empties the picks container during week switching, because OOB markup collides with the `dashboard-content` swap target. See the comment at [templates/dashboard.html:196](templates/dashboard.html#L196).

Changes also arrive from Mongo itself: `services.ChangeStreamWatcher` watches collections and routes events to `sseHandler.HandleDatabaseChange`, so a write from any process — including the background updater or a CLI script — fans out to connected browsers. It is also where grading fires: when a game's state changes, `HandleDatabaseChange` grades its picks (`ProcessGameCompletion`, which voids them when the game is postponed or cancelled) or resets them to pending, and re-scores the week. A new state or start time can reveal a game's picks or hide them again, so either one sends the week's picks sections; a new score or clock sends only the rows on that game. Grading writes results alone, never the whole `picks` list, and `HandleDatabaseChange` skips such an update: a message per graded pick would show who picked a hidden game.

### Background work

All started from `main` and all optional via env flags:

- **`BackgroundUpdater`** (`BACKGROUND_UPDATER_ENABLED`) polls ESPN on an *adaptive* interval chosen by `getIntelligentUpdateInterval`: 5s with live games, 10s within 15 min of kickoff, 30s pre-game, 15s when a game should have started but hasn't, 2 min on game day and in-season, 30 min off-season, with a 30-min full sync. It also enriches odds and triggers parlay scoring when a week or category completes. Odds stop updating once the week's Locked Line takes effect (`models.LockedLineTime` / `models.IsLineLocked`, pinned by [models/locked_line_test.go](models/locked_line_test.go)).
  Each update replaces a live game's `status` whole, so `labelPlays` ([services/play_labels.go](services/play_labels.go)) carries the Play Label (GLOSSARY.md) on from the stored one. Read it through `Game.PlayLabel`. A new kind of play goes in the tests beside it: ESPN's own names for plays and drive results are listed there.
- **`MockBackgroundUpdater`** (`MOCK_UPDATER_ENABLED`) fabricates game updates every 10s for testing the live UI without ESPN.
- **`BackupService`** (`BACKUP_ENABLED`) dumps `weekly_picks` and `games` nightly at `BACKUP_TIME` with `BACKUP_RETENTION_DAYS` retention.
- **`PickReminderService`** emails users missing picks — 12 PM PT weekdays, 8 AM PT weekends.
- **`agentauth.MongoStore.PruneUnusedClientsEvery`** (always on) deletes registered agent hosts more than a day old that never got a connection, hourly, since `/register` is open to anyone.

### Auth and routing

JWT in an `auth_token` cookie, verified by [middleware/auth.go](middleware/auth.go). Routes are `gorilla/mux`, and the distinction matters: `OptionalAuth` wraps public pages that merely personalize when signed in (`/`, `/games`, `/events`, `/analytics`, `/odds-details`), while `RequireAuth` guards `/pick-picker`, `/submit-picks`, and the `/api` subrouter. Users are seeded on first run by `UserSeeder`.

A password reset raises the member's `SessionVersion`, which each session token carries, so sessions from before it are refused. Agent connections are untouched. The reset link goes only to the member's inbox, and to the log when `ENVIRONMENT=development` is set explicitly, as the smoke script does. A failed send is only logged: the page gives the same answer either way.

`/mcp` ([mcpserver/](mcpserver/)) serves club members' agents and authenticates separately: an OAuth access token rather than the cookie, with each MCP session acting as one club member. The app issues those tokens itself ([agentauth/](agentauth/)) through the site's login page and a consent screen at `/authorize`, which bounces through the site to reach the Strict cookie ([ADR 0002](docs/adr/0002-strict-session-cookie-with-same-site-bounce-for-agent-sign-in.md)). `agentauth` also serves the member's account page, `/account`, where they see and revoke their agent connections. `MCP_DEV_ACCESS` stands in for sign-in locally. Design and remaining tickets: [.scratch/mcp-server/spec.md](.scratch/mcp-server/spec.md).

## Season rollover

Rolling to a new season is a `.env` change: set `CURRENT_SEASON`. Every list of seasons comes from `models.SeasonsWithData` ([models/season.go](models/season.go)), which runs from `FirstSeasonWithData` through the configured season, so the new year joins legacy imports, club-score initialization, and the season dropdown and arrow navigation with no Go edit. Build any new season list from it. The README's "Annual Season Updates" section has the deploy checklist.

## Agent skills

### Ticket workflow

Working a `.scratch/` ticket (`/implement <ticket>`): follow [docs/agents/ticket-workflow.md](docs/agents/ticket-workflow.md), including its step marker and per-step commits on `main`.

### Issue tracker

Issues and specs live as markdown files under `.scratch/<feature-slug>/` in this repo. See [docs/agents/issue-tracker.md](docs/agents/issue-tracker.md).

### Triage labels

The five canonical triage roles, used verbatim as `Status:` values. See [docs/agents/triage-labels.md](docs/agents/triage-labels.md).

### Domain docs

Single-context: `GLOSSARY.md` and `docs/adr/` at the repo root. See [docs/agents/domain.md](docs/agents/domain.md).
