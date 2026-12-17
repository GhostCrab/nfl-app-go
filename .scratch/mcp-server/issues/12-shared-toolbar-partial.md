# 12: One shared toolbar partial

**What to build:** The signed-in navigation toolbar (`<mat-toolbar>`: brand, nav links, the member's name linking to `/account`, Logout) is copied into four templates: [dashboard.html](../../../templates/dashboard.html), [analytics_htmx.html](../../../templates/analytics_htmx.html), [odds_details.html](../../../templates/odds_details.html) and [account.html](../../../templates/account.html). Ticket 09 had to make the same edit in three of them to link the member's name. Move it into one partial under `templates/partials/`, taking the active page as data, so the next change to the navigation is one edit.

Found in ticket 09's Standards review (Duplicated Code / Shotgun Surgery). The copies differ slightly: which link is active, whether the theme toggle shows, the odds link for one member. The partial has to keep each page's current behaviour.

**Blocked by:** None (can start immediately)

**Status:** needs-triage

- [ ] The four pages render the toolbar from one partial
- [ ] Each page still marks its own link active, and the account page still shows no theme toggle
- [ ] Manual check by the owner: the toolbar looks unchanged on each page, on desktop and in the iOS standalone layout
