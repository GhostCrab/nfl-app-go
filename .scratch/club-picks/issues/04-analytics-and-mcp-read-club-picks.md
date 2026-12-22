# 04: Analytics and /mcp read club picks

**What to build:** Analytics and `/mcp` read other members' picks through the club picks module, and the old filter is deleted. Nothing a member or their agent sees changes.

**Blocked by:** 01, 03

**Status:** ready-for-agent

- [ ] `get_club_picks` returns the same picks and hidden counts as the dashboard shows that member, tested at the same moment over the same data
- [ ] An agent acting for the admin sees what an ordinary member sees
- [ ] Analytics reads as a Visitor and shows no pick before its Reveal Time
- [ ] `services.PickVisibilityService` and `FilterVisibleUserPicks` are gone from the code, CLAUDE.md, CODING_STANDARDS and the mcp-server spec
- [ ] The full check and `scripts/smoke.sh` pass
