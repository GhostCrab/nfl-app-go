# 10: Site pick submission can overwrite a pick on a started game

**What's wrong:** `PickService.UpdateUserPicksForScheduledGames` treats the game of every incoming pick as replaceable, whether or not that game is still scheduled. The site's submission handler passes along whatever the form posts. Today only the form itself stops a club member from changing a locked pick, because it disables started games. A hand-crafted POST to `/submit-picks` with a pick on a game that has kicked off would replace the stored pick on that game, and could change its result.

The MCP path is not affected: `mcpserver.ServiceClubData.ReplaceScheduledPicks` drops picks on games that are no longer scheduled before it writes (ticket 06, open decision 5).

**Status:** needs-triage

- [ ] Decide where the kickoff lock belongs for the site: in the submission handler, or in `UpdateUserPicksForScheduledGames` itself, so every caller gets it and the MCP adapter's filter can go
- [ ] A submission carrying a pick on a started game leaves the stored pick on that game as it was
- [ ] Admin edits (`isAdminMode`) are considered explicitly: today they can correct locked picks, which may be intended
