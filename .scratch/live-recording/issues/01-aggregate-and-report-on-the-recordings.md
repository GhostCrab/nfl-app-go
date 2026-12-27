# 01: Aggregate the recordings and report what they show

**What to build:** The aggregation script designed in [the spec](../spec.md) ("Aggregating it"), run over the four recorded games, and a short report to the owner on what ESPN sends when a team scores and how the dashboard could show it.

The recordings are on the Pi in `/var/lib/nfl-live-recorder`. Run the script there and bring back only its output. The `dashboard` files hold club members' names and picks: keep them on the Pi, out of git and out of the report.

**Blocked by:** the games themselves. Start after LAR @ SEA ends on Friday 2026-12-25, about 9 PM Pacific.

**Status:** ready-for-human

- [x] First, confirm all four games were recorded from before their first play to after the final, and list any gaps (`journalctl -u nfl-live-recorder`, and the errors saved in the recordings)
- [x] The script reduces the polls to changes, buckets them by distance from each play, takes the field census, lists the oddities, and shows any one moment close up on request
- [x] Its overview of all four games is short enough for an agent to read whole
- [x] Its tests use hand-built data, like `record_live_test.py`
- [x] The report answers each question under "For the agent who reads it" in the spec, with real examples
- [x] The report recommends dashboard changes, and the owner chooses which become tickets. No dashboard code changes in this ticket
- [ ] Once the owner is done with it, the recorder is removed with `sudo scripts/live_recorder/install.sh --remove`, which the owner runs. The recordings stay

## Comments

**2026-12-26.** Built and reported. The owner has since chosen what to build: see "What we'll build" in [the report](../report.md). What is left is theirs: removing the recorder.

**Built:** `scripts/live_recorder/analyze_live.py` (`overview`, `plays`, `fields`, `moment`) and its tests, which `scripts/check.sh` now runs beside the recorder's. It was run on the Pi from a temporary folder, since removed. All four games were recorded whole; the longest gap on either feed was 14 seconds.

**Rules shown guarded:** 27, by breaking `analyze_live.py` one way at a time and running its tests. `scripts/mutate.sh` runs only Go tests, so there is no mutations file.

**Deploy notes:** nothing reaches the app. The script only reads the recordings, and keeps its reduced form in `/tmp/nfl-live-analysis`, which holds no member's name or picks.

**Decided without asking:**

- The buckets count how many plays each feed shows *by* 10 s, 30 s, 1, 2 and 3 minutes, for touchdowns, field goals and turnovers. Quarter breaks are listed one by one instead.
- `moment` shows the per-game feed's plays only. `--raw detail` prints the whole response.
- The census counts a field as filled in by share of changed answers, not of time. The output says so.
- "No down" means no down and distance. ESPN often names a team alone after a score, which does not count.
