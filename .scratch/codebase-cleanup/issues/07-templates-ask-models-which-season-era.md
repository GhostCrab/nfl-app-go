# 07: Templates ask models which scoring era a season is in

**What to build:** No template knows a season by its year. Two templates decide daily-parlay versus legacy display with a literal `ge … 2025`, a second copy of `models.IsModernSeason`:

- `templates/dashboard.html` (`{{if ge $season 2025}}`, the user picks block)
- `templates/pick-picker.html` (`{{if ge .CurrentSeason 2025}}`, the picker's day sections)

Give the templates an `isModernSeason` func in `templates/template_funcs.go` that calls `models.IsModernSeason`, and use it in both places. Then add a guard to `scripts/check.sh` that fails on a four-digit season year in a template's code. Ticket 01 moved the navigation bounds to server data, and this ticket removes the last literals, so the guard can stand. It keeps the next season rule out of the templates, where ticket 01's first search missed them. Comments (`{{/* … */}}`) that name eras in prose, such as "LEGACY: 2023-2024", may stay; the guard skips them.

**Blocked by:** 01

**Status:** ready-for-agent

- [ ] `isModernSeason` is a template func backed by `models.IsModernSeason`
- [ ] Neither template compares a season with a year literal
- [ ] `scripts/check.sh` fails when a template's code (outside `{{/* */}}` comments) holds a season year such as `2025`, and says where
- [ ] The guard is shown to fail on a reintroduced literal and pass on the cleaned templates
- [ ] `scripts/smoke.sh` still renders the dashboard and analytics pages for a legacy and a modern season
