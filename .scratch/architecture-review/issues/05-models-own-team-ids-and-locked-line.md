# 05: Models own team ids and Locked Line time; delete unused modules

**What's wrong:** Six private copies of the team id map disagree with `models/team_id.go` on WAS. `OddsDetailHandler.calculateLockTime` always says Wednesday 10 PM, so odds details shows the Locked Line about 22 hours late in a week that opens on a Wednesday. Several modules are never used but look live.

**What to build:** Callers use `models.ESPNTeamID`, `models.TeamAbbreviation` and `models.LockedLineTime`. Delete, after checking again for callers:

- `services/analytics_service.go`, `services/team_service.go`, `services/demo_user_repository.go`
- `handlers/dashboard_handler.go` with `/api/dashboard`, and the empty `handlers/utils.go`
- `DatabaseGameService.makeGameLive`, `ResultCalculationService.ValidatePickAgainstGame`, `Game.FormatSpread`, and template functions no template calls

**Blocked by:** club-picks 04

**Status:** needs-triage

- [ ] One team id map is left
- [ ] Odds details shows the right lock time for a week that opens on a Wednesday
- [ ] The app starts and `scripts/smoke.sh` passes with the unused modules gone
