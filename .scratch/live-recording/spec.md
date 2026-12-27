# Live recording: what ESPN says during a game, and what our dashboard showed

Status: ready-for-agent

## Why

When a team scores, the dashboard shows a new number and little else. Before designing something better, record what ESPN sends in the seconds around each score, and what our page showed at the same moments. An agent then reads the recording and proposes dashboard changes.

## Decisions (owner, 2026-12-21)

- The recorder is a separate script and service on the Pi. It shares nothing with the app, needs no app deploy, and can't break the dashboard.
- It saves ESPN's scoreboard and its per-game feed every 4 seconds, from 15 minutes before each game until 15 minutes after the final, and slows down when ESPN returns errors. The app's own polling is unchanged.
- It saves what a **Visitor**'s dashboard gets over the same time: the page once per connection, and every live update.
- It covers week 16's Thursday and Friday games: 401873140 HOU @ PHI, 401873141 GB @ CHI, 401873142 BUF @ DEN, 401873143 LAR @ SEA.
- This step ends at the recording and a timeline of each game. Dashboard changes are designed after the owner has seen it.

## Where things are

- [record_live.py](../../scripts/live_recorder/record_live.py): the recorder, its source check and the summary. Its header describes the file format.
- [install.sh](../../scripts/live_recorder/install.sh): installs it as the `nfl-live-recorder` service, or removes it with `--remove`.
- [record_live_test.py](../../scripts/live_recorder/record_live_test.py): plays a made-up game to it. `scripts/check.sh` runs it when the recorder changes.
- [analyze_live.py](../../scripts/live_recorder/analyze_live.py): reduces the recordings to one short page, with close-ups on request. Its header lists the commands.
- [report.md](report.md): what the four games showed, and the dashboard changes it recommends.
- Recordings: `/var/lib/nfl-live-recorder` on the Pi, readable only by the owner's account.

After **Reveal Time** the `dashboard` files hold club members' names and picks. Keep them on the Pi and out of git, and use only hand-built data in fixtures.

## Known before recording (2026-12-21)

- The app polls the scoreboard every 5 seconds while a game is live. ESPN lets the scoreboard be cached for 4 seconds and the per-game feed for 2.
- `services/espn.go` decodes the scoreboard's last play (text, points, yards) and discards it.
- The app stores a game's clock, down and possession only when the scoreboard has a `situation` block. Whether ESPN drops that block after a score isn't known.
- The per-game feed has every play with a real-world timestamp, drives, scoring plays and win probability. The app doesn't use it.

## For the agent who reads it

On the Pi, one game's timeline:

```
python3 /usr/local/lib/nfl-live-recorder/record_live.py summary --dir /var/lib/nfl-live-recorder --game 401873140
```

Questions to answer from it:

- How long after a play does each feed show the score, and how long until our page does?
- Does the score move in steps (6, then 7), and what does the last play say at each step?
- What happens to the clock, down and possession after a score, at quarter breaks and at halftime?
- Do scores or plays get corrected or taken back, for example after a review?
- Which feed is good enough to tell a member what just happened, and is the per-game feed worth its extra requests?

Recommend dashboard changes with real examples from the recording, and bring them to the owner before building.

## Aggregating it (built in [ticket 01](issues/01-aggregate-and-report-on-the-recordings.md))

The raw recording is far too big to read: a game is about 3,000 polls, and one copy of the game feed holds about 19,000 values, nearly all unchanged from the poll before. Build this script against the real recordings, once they exist. The owner chose not to rehearse on other games: the raw data is kept, so any analysis can be run later.

1. **Changes only.** Reduce the polls to the fields that changed, with the time and the feed.
2. **Buckets by distance from a play, not clock time.** Set each play's start to zero: before, 0–10 s, 10–30 s, 30–60 s, 1–2 min, 2–3 min. Stack plays of one kind (touchdowns, field goals, turnovers, quarter breaks) and give the typical and worst delay per feed.
3. **Field census.** For every field ESPN sends: how often it is filled in, how often it changes, a few example values, and whether that differs just after a score. This finds useful fields nobody thought to look for.
4. **Oddities.** Scores that went backwards, plays reworded or removed, a missing clock, feeds that disagree, times our page lagged.
5. **Close-ups on request.** One command for everything around one moment, down to the raw response. `summary` in `record_live.py` is the start of this, and is probably too long to read whole for four games.

An agent starts from one short page over all four games, then opens only the moments that matter. The script counts; the agent judges.
