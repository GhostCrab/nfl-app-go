# 01: Club picks module, used by the dashboard page

**What to build:** The club picks module from [the spec](../spec.md), with the dashboard page as its first caller. The page no longer loads, filters, fills in, scores or groups picks itself. Admin Mode on the dashboard shows every pick.

The Reveal Time rules move behind the module as plain functions of a game and a moment. The models-layer `PickVisibilityService`, its debug clock and the random in-progress games it invents go, once the old filter that wraps them takes an injected clock. The old filter stays, over the same rules, until tickets 03 and 04 move its other callers.

Replaces codebase-cleanup [06](../../codebase-cleanup/issues/06-disambiguate-pick-visibility-service.md) and [08](../../codebase-cleanup/issues/08-handler-test-seam.md).

**Blocked by:** mcp-server 14

**Status:** ready-for-agent

- [ ] A Visitor and another member see a pick only from its Reveal Time; its owner always sees it. Tested for each weekday (Tuesday at the posted start time), Thanksgiving, a game under way, and a postponed game before and after its Reveal Time
- [ ] `/?admin=true` shows every pick to the admin. It does nothing for any other member or a Visitor, and the admin's plain dashboard hides picks as for any member
- [ ] When picks can't be judged, the page shows no picks (tested with a failing game read)
- [ ] Every club member has a section and a Club Score, including those with no picks that week
- [ ] Hidden counts include Tuesday, and the page chooses the season's day list from the season, not from which counts are above zero
- [ ] No production code invents game state or offers a way to set the clock on the running app
- [ ] The dashboard ignores a requested season outside the first season with data through `CURRENT_SEASON`, and renders both bounds (from codebase-cleanup 08); a mutation bypassing `models.IsSeasonWithData` is guarded
- [ ] CLAUDE.md ("Pick visibility") and CODING_STANDARDS ("Visibility and access", the pinned-clock rule) describe the new module
