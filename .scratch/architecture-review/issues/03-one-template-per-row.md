# 03: One template per pick row and per game row

**What's wrong:** `pick-item-update` and `unified-pick-item` in `templates/dashboard.html` are 194-line twins, and so are the `game-grid` row and `game-row-update` in `templates/partials/games.html`. They differ only in `hx-swap-oob`, so every change to a row is made twice.

**What to build:** Page and live updates render the same template, using the `UseOOBSwap` flag `user-picks-block` already takes.

**Blocked by:** club-picks 03

**Status:** needs-triage

- [ ] Each row has one template
- [ ] Void rendering is still tested on the page and in live updates
- [ ] Only live updates set `UseOOBSwap`
