# 02: The live stream knows its viewers

**What to build:** Each `/events` connection carries a viewer (from ticket 01) and its own message numbers.

Do both halves of the member 0 fix here, in one commit: `HandleDatabaseChange` skips `UserID` 0, and `Handle` gives a Visitor `UserID` 0. Broadcasting member 0's saves while Visitors count as member 0 would send that member's hidden picks to every Visitor.

**Blocked by:** 01

**Status:** ready-for-agent

- [ ] A Visitor's connection is a Visitor, and never receives member 0's hidden picks when member 0 saves
- [ ] Member 0's saved picks reach member 0's open dashboard and, once revealed, everyone's
- [ ] The dashboard in Admin Mode opens its stream in Admin Mode; asking for that without being the admin gives the ordinary viewer
- [ ] With several connections open, each one receives consecutive numbers across saves, broadcasts and heartbeats
- [ ] A message dropped because a connection's buffer is full still leaves a gap in that connection's numbers, so its page refetches
- [ ] After a real gap the page refetches once and then carries on from the number it received
