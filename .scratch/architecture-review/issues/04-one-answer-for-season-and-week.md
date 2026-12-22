# 04: One answer for which season and week a page shows

**What's wrong:** The dashboard, `/api/games`, the pick form and odds details each default and check the season and week differently. Two use the calendar year instead of `CURRENT_SEASON`, and three accept any season. `/?season=2024` with no week works out a week past 100 and shows an empty dashboard (read, not reproduced). `/submit-picks` stores an empty week for a made-up season.

**What to build:** Every page resolves them the way analytics does (`analytics.ParseMoment`).

**Blocked by:** club-picks 01

**Status:** needs-triage

- [ ] A past season with no week opens on its last week
- [ ] An unknown season or week falls back the same way on every page, and a pick submission refuses it
- [ ] "18 weeks" is written in one place
