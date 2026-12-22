# 01: Aggregate the recordings and report what they show

**What to build:** The aggregation script designed in [the spec](../spec.md) ("Aggregating it"), run over the four recorded games, and a short report to the owner on what ESPN sends when a team scores and how the dashboard could show it.

The recordings are on the Pi in `/var/lib/nfl-live-recorder`. Run the script there and bring back only its output. The `dashboard` files hold club members' names and picks: keep them on the Pi, out of git and out of the report.

**Blocked by:** the games themselves. Start after LAR @ SEA ends on Friday 2026-12-25, about 9 PM Pacific.

**Status:** ready-for-agent

- [ ] First, confirm all four games were recorded from before their first play to after the final, and list any gaps (`journalctl -u nfl-live-recorder`, and the errors saved in the recordings)
- [ ] The script reduces the polls to changes, buckets them by distance from each play, takes the field census, lists the oddities, and shows any one moment close up on request
- [ ] Its overview of all four games is short enough for an agent to read whole
- [ ] Its tests use hand-built data, like `record_live_test.py`
- [ ] The report answers each question under "For the agent who reads it" in the spec, with real examples
- [ ] The report recommends dashboard changes, and the owner chooses which become tickets. No dashboard code changes in this ticket
- [ ] Once the owner is done with it, the recorder is removed with `sudo scripts/live_recorder/install.sh --remove`, which the owner runs. The recordings stay
