# 04: Analytics and /mcp read club picks

**What to build:** Analytics and `/mcp` read other members' picks through the club picks module, and the old filter is deleted. Nothing a member or their agent sees changes.

**Blocked by:** 01, 03

**Status:** ready-for-agent

- [x] `get_club_picks` returns the same picks and hidden counts as the dashboard shows that member, tested at the same moment over the same data
- [x] An agent acting for the admin sees what an ordinary member sees
- [x] Analytics reads as a Visitor and shows no pick before its Reveal Time
- [x] `services.PickVisibilityService` and `FilterVisibleUserPicks` are gone from the code, CLAUDE.md, CODING_STANDARDS and the mcp-server spec
- [x] The full check and `scripts/smoke.sh` pass

## Comments

**What was built (2026-12-21).** Analytics reads `ClubPicks.Season` as a Visitor, and `get_club_picks` reads `ClubPicks.Week` as the agent's member. `services.PickVisibilityService` and `PickService.GetPicksForAnalytics` are deleted. `AnalyticsService`, which nothing calls, is no longer built or handed to two handlers that never used it. Its file is left for [architecture-review 05](../../architecture-review/issues/05-models-own-team-ids-and-locked-line.md) to delete.

**The spec's claim.** Nothing outside `services` reads other members' picks unfiltered, but some code still could, so the spec now says "no code does" rather than "has no way to". Every exported way left to read picks:

| Way | Who calls it | Why it is safe |
|---|---|---|
| `ClubPicks.Week`, `ClubPicks.Season` | dashboard, live updates, `/mcp`; analytics | judged for the viewer; an error comes with no picks |
| `PickService.GetUserPicksForWeek` | the pick form; reminders and scoring, inside `services` | unfiltered. The form asks for the signed-in member, or for the one the admin is correcting in Admin Mode |
| `ServiceClubData.MemberPicks` | the `/mcp` tools | unfiltered. Every tool passes the agent's own member |
| `MongoWeeklyPicksRepository.FindByUserAndWeek` | `services`; `ServiceClubData.MemberPicks` | as above |
| `MongoWeeklyPicksRepository.FindAllByWeek`, `FindBySeason`, `FindByUserAndSeason` | `services` only | `main` and the `/mcp` adapter hold the repository but don't call these |
| `AnalyticsService.GetUserPerformanceStats` | nobody | figures from one member's picks, unfiltered. The app no longer builds the service |

`MemoryParlayScorer` and the parlay services return points, not picks. `BackupService` writes picks to disk and serves nothing.

**Before and after, on the dev database.** The app was run before and after the change, and its answers compared byte for byte: all 171 identical.
- Analytics: weeks 1 to 18 and Season Final of 2023 to 2026, each in two sort orders. That covers last season's records going into week 1, and seasons before 2025. Weeks past the current one show the current week.
- `get_club_picks`: weeks 1 to 18 of 2026 as member 0, with 21 picks hidden in weeks 16 to 18.
- Not compared on real data: other members' agents, and other moments. The new test compares the tool with the dashboard for four members, the admin included, at three moments.

**Mutations.** [04-analytics-and-mcp-read-club-picks.mutations](04-analytics-and-mcp-read-club-picks.mutations): all 11 guarded. Four that broke the deleted code are removed: one from 02's file, three from analytics-page 01's.

**Deploy notes.** No new collections, endpoints, `.env` settings or startup steps. If picks can't be judged, analytics answers with an error page and `get_club_picks` with a tool error, as before.

**Decided without asking.**
- An agent and the dashboard now count hidden picks the same way in every case. The old filter counted a pick stored twice as one; the site doesn't store one twice.

**Open club-rule questions.** None.

**Review fixes (2026-12-21).** The test comparing `get_club_picks` with the dashboard now uses two moments, Friday with picks hidden and Monday night with all shown, and no longer also loads the admin's page in Admin Mode. The mutation that puts the admin's agent in Admin Mode still covers that.
