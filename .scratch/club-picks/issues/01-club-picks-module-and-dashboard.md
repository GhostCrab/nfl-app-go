# 01: Club picks module, used by the dashboard page

**What to build:** The club picks module from [the spec](../spec.md), with the dashboard page as its first caller. The page no longer loads, filters, fills in, scores or groups picks itself. Admin Mode on the dashboard shows every pick.

The Reveal Time rules move behind the module as plain functions of a game and a moment. The models-layer `PickVisibilityService`, its debug clock and the random in-progress games it invents go, once the old filter that wraps them takes an injected clock. The old filter stays, over the same rules, until tickets 03 and 04 move its other callers.

Replaces codebase-cleanup [06](../../codebase-cleanup/issues/06-disambiguate-pick-visibility-service.md) and [08](../../codebase-cleanup/issues/08-handler-test-seam.md).

**Blocked by:** mcp-server 14

**Status:** ready-for-agent

- [x] A Visitor and another member see a pick only from its Reveal Time; its owner always sees it. Tested for each weekday (Tuesday at the posted start time), Thanksgiving, a game under way, and a postponed game before and after its Reveal Time
- [x] `/?admin=true` shows every pick to the admin. It does nothing for any other member or a Visitor, and the admin's plain dashboard hides picks as for any member
- [x] When picks can't be judged, the page shows no picks (tested with a failing game read)
- [x] Every club member has a section and a Club Score, including those with no picks that week
- [x] Hidden counts include Tuesday, and the page chooses the season's day list from the season, not from which counts are above zero
- [x] No production code invents game state or offers a way to set the clock on the running app
- [x] The dashboard ignores a requested season outside the first season with data through `CURRENT_SEASON`, and renders both bounds (from codebase-cleanup 08); a mutation bypassing `models.IsSeasonWithData` is guarded
- [x] CLAUDE.md ("Pick visibility") and CODING_STANDARDS ("Visibility and access", the pinned-clock rule) describe the new module

## Comments

**What was built (2026-12-21).** `services.ClubPicks` ([club_picks.go](../../../services/club_picks.go)), built by `NewPickServices` and returned as `PickServices.ClubPicks`. The dashboard is its first caller. The Reveal Time rules are plain functions in [reveal_time.go](../../../services/reveal_time.go), and `services.PickVisibilityService` now judges by them too, on a clock given at construction. The models-layer service, its debug clock and its invented games are deleted, along with the unused code in `DatabaseGameService` that made games look live.

**Shared pieces for 02 to 04.**
- **Viewer**: `services.Viewer`, whose zero value is a Visitor. A handler calls `viewerFromRequest(r)` ([viewer.go](../../../handlers/viewer.go)), which reads the signed-in user and `?admin=true`; `/events` can use it unchanged. `/mcp` calls `services.MemberViewer(id)`, never in Admin Mode. Viewers are comparable, so one can key a map of connections to renders. `viewer.Is(memberID)` answers "is this section mine".
- **Week read**: `ClubPicks.Week(ctx, viewer, season, week)` returns a `ClubWeek`; its `Members` are the `[]*models.UserPicks` the templates already take.
- **Season read**: `ClubPicks.Season(ctx, viewer, season)` returns visible picks as stored, for analytics. No caller yet.
- **Revealed between**: `ClubPicks.RevealedBetween(ctx, season, from, to)` returns the weeks with a Reveal Time after `from` and up to `to`, in one read. Pass the last check's `to` as the next `from`. No caller yet.
- **Handler test harness**: `newClubSite(t, now)` in [club_site_mongo_test.go](../../../handlers/club_site_mongo_test.go), with `seedMember`, `seedGames`, `seedPicks`, `dashboard(t)`, `get(handler, url, id)` and `signedInAs`. The pick form and grading harnesses now sit on it; 02 can add an `events(t)` beside `dashboard(t)`.
- **Hidden days**: `models.HiddenPickDays(season)`, which templates call as `hiddenPickDays`.

**For 04.** `NewDashboardHandler` still takes the old filter and never uses it.

**Mutations.** [01-club-picks-module-and-dashboard.mutations](01-club-picks-module-and-dashboard.mutations): all 45 guarded. `reveal-clock.mutations` is removed: its mutation called the clock setter, which no longer exists. Its test stays.

**Checked.** `scripts/smoke.sh` passed. As a Visitor against the dev database, weeks in 2023, 2024 and 2026 each showed seven sections and seven Club Scores, and `?admin=true` changed nothing. The admin's view was checked in handler tests, not in a browser.

**Between tickets.**
- An Admin Mode page's live stream is still an ordinary viewer's until 02, so a live update can put a section back to its hidden form until the next load. It shows less, never more.
- The Reveal Time refresh now sends nothing if its filter fails. It used to carry on with every pick, though it has never rendered.

**Deploy notes.** No new collections, endpoints, `.env` settings or startup steps. New failure: if picks can't be judged, the dashboard says "Picks can't be shown right now" and the same for scores. It fails closed. Demo mode, which has no picks, keeps the text it had before.

**Decided without asking.**
- A pick on a game its week doesn't have is shown to nobody, its owner and Admin Mode included, as before; it isn't counted as hidden either.
- A game with no posted start time keeps its picks hidden until Kickoff.
- The old "Monday games reveal on Sunday" rule for seasons before 2025 is gone. Those games are all long past, so nothing changes on screen.
- Tuesday is listed last among the hidden days, since a Tuesday game closes its week. Seasons before 2025 also count Tuesday and Wednesday.
- Visitors see members in name order. Members with no picks used to come last.
- When picks can't be judged, Club Scores show a message rather than a zero for everyone.
- Every clock is set at construction, the pick form's and the analytics page's included, so no `SetClock` is left. Demo mode and `MOCK_UPDATER_ENABLED` still invent games: both are switched on deliberately, and demo mode has no picks.

**Open club-rule questions.** None.

**Review fixes (2026-12-21).**
- Demo mode says "Please log in to see picks" again and shows no Club Scores. "Can't be shown right now" is only for picks that can't be judged.
- The Odds Details link asks `User.IsAdmin` instead of comparing the member ID. The same members see it.
- Mutations added for both, and for the Club Scores message.
- Tests trimmed: a game moved to a new day is now tested only through live updates (03), and a postponed game's Reveal Time only in the Reveal Time table.
