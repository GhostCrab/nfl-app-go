#!/usr/bin/env python3
"""Reduce the live recordings to something an agent can read whole.

  analyze_live.py overview                        one short page over every recorded game
  analyze_live.py plays   --game ID               each score, turnover and correction, one line each
  analyze_live.py fields  [--feed F] [--match S]  the field census: what ESPN fills in and changes
  analyze_live.py moment  --game ID --play ID     everything that changed around one play
  analyze_live.py moment  --game ID --at UTC      ... or around one time (2026-12-25T01:33:45Z)
             [--before 30] [--after 180] [--all] [--raw scoreboard|detail]

All take --dir (default /var/lib/nfl-live-recorder). Start with the overview, and
open only the moments that matter. The script counts; the reader judges.

The first command reads every poll, under a minute on the Pi, and keeps
the reduced form in --work; later commands reuse it. A changed script or
recording is read again.

Of our dashboard it keeps only the game rows, which name no club member. The
`dashboard` recordings do hold members' names and picks: keep those on the Pi.
See .scratch/live-recording/spec.md.
"""
import argparse
import bisect
import concurrent.futures
import hashlib
import json
import os
import pickle
import re
import statistics
import sys
import tempfile
from collections import defaultdict
from datetime import timedelta

import record_live as rl

FEEDS = ("scoreboard", "detail")
SAMPLE = 10  # the census counts filled fields in one of this many changed game feeds
AFTER_SCORE = 180  # seconds that count as "just after a score"
BUCKETS = (10, 30, 60, 120, 180)


# --- changes only ------------------------------------------------------------


def keyed(items):
    """A list as a dict, by each item's own id where it has one, so that adding
    an item at the front does not look like a change to all the others."""
    for name in ("id", "playId"):
        ids = [x.get(name) if isinstance(x, dict) else None for x in items]
        if ids and None not in ids and len(set(ids)) == len(ids):
            return {f"[{i}]": x for i, x in zip(ids, items)}
    return {f"[{i}]": x for i, x in enumerate(items)}


def children(value):
    return keyed(value) if isinstance(value, list) else value


def differences(old, new, path=()):
    """Every (path, old, new) that differs, as deep as both sides go. Equal
    branches are skipped by one comparison, which is what makes this fast."""
    if old == new:
        return
    if (isinstance(old, dict) and isinstance(new, dict)) or (isinstance(old, list) and isinstance(new, list)):
        a, b = children(old), children(new)
        for key in list(a) + [k for k in b if k not in a]:
            yield from differences(a.get(key), b.get(key), path + (key,))
    else:
        yield path, old, new


def leaves(value, path=()):
    """Every field with something in it."""
    if isinstance(value, (dict, list)):
        for key, child in children(value).items():
            yield from leaves(child, path + (key,))
    elif value is not None and value != "":
        yield path, value


def pattern(path):
    """A path with ids and positions taken out: drives[].plays[].text"""
    return ".".join("[]" if p.startswith("[") else p for p in path).replace(".[]", "[]")


class Census:
    """How often each field is filled in, how often it changes, and examples."""

    def __init__(self):
        self.samples = []  # times the filled fields were counted
        self.filled = defaultdict(list)  # pattern -> those times it had a value
        self.changed = defaultdict(list)  # pattern -> times it changed
        self.examples = defaultdict(dict)  # pattern -> a few values, in order

    def example(self, name, value):
        seen = self.examples[name]
        if len(seen) < 4 and value not in (None, "") and not isinstance(value, (dict, list)):
            seen[str(value)[:60]] = None

    def sample(self, at, body):
        self.samples.append(at)
        found = set()
        for path, value in leaves(body):
            name = pattern(path)
            found.add(name)
            self.example(name, value)
        for name in found:
            self.filled[name].append(at)

    def change(self, at, path, new):
        name = pattern(path)
        times = self.changed[name]
        if not times or times[-1] != at:
            times.append(at)
        self.example(name, new)


# --- reading each source -----------------------------------------------------


class Polls:
    """When one feed was asked, and what went wrong."""

    def __init__(self):
        self.good, self.errors, self.ms = [], [], []

    def heard(self, record):
        at = rl.parse_time(record["at"])
        if "error" in record:
            self.errors.append((at, record["error"]))
        else:
            self.good.append(at)
            self.ms.append(record.get("ms", 0))
        return at

    def gap(self, since, until):
        """The longest time without a good answer, and when it began. One that
        starts before `until` counts whole, however long after it ends."""
        times = [t for t in self.good if t >= since]
        return max((((b - a).total_seconds(), a) for a, b in zip(times, times[1:]) if a <= until), default=(0, since))

    def was_watching(self, at):
        """Whether the answer before the one at `at` was recent, so that what is
        new at `at` really appeared then, and not during an outage."""
        i = bisect.bisect_left(self.good, at)
        return i > 0 and (at - self.good[i - 1]).total_seconds() <= 60


def read_board(folder, games):
    """The scoreboard: for each game its polls' views and field changes."""
    out = {g: {"name": g, "views": [], "changes": [], "census": Census()} for g in games}
    polls, last = Polls(), {}
    for record in rl.read_log(os.path.join(folder, "scoreboard")):
        at = polls.heard(record)
        for event in record.get("body", {}).get("events", []):
            game = out.get(event["id"])
            if game is None or event == last.get(event["id"]):
                continue
            game["name"] = event.get("shortName", event["id"])
            view = rl.board_view(event)
            situation = event["competitions"][0].get("situation") or {}
            view.update(state=event["status"]["type"].get("state"), play=(situation.get("lastPlay") or {}).get("id"),
                        result=((situation.get("lastPlay") or {}).get("drive") or {}).get("result"), red=bool(situation.get("isRedZone")))
            if not game["views"] or game["views"][-1][1] != view:
                game["views"].append((at, view))
            if event["id"] in last:
                for path, old, new in differences(last[event["id"]], event):
                    game["changes"].append((at, ".".join(path), brief(old), brief(new)))
                    game["census"].change(at, path, new)
            if view["state"] == "in":
                game["census"].sample(at, event)
            last[event["id"]] = event
    return {"polls": polls, "games": out}


def drives_by_id(body):
    """The feed with its drives as one dict. A finished drive moves from
    `current` to `previous`, which is not news about its plays."""
    drives = body.get("drives") or {}
    merged = {}
    for drive in (drives.get("previous") or []) + [drives.get("current") or {}]:
        if drive.get("id"):
            merged[f"[{drive['id']}]"] = drive
    return {**body, "drives": merged}


def score_of(play):
    return f"{play.get('awayScore')}-{play.get('homeScore')}"


def read_detail(folder, game_id):
    """The game feed: its plays, each with every form it took, and the census."""
    polls, census = Polls(), Census()
    plays, scores, last, polled, size = {}, [], None, 0, 0
    for record in rl.read_log(os.path.join(folder, f"detail-{game_id}")):
        at = polls.heard(record)
        if "body" not in record:
            continue
        body = drives_by_id(record["body"])
        here = {p["id"]: p for d in body["drives"].values() for p in d.get("plays") or []}
        for play_id, play in here.items():
            form = (play.get("type", {}).get("text") or "", play.get("text") or "", score_of(play))
            known = plays.setdefault(play_id, {"forms": [], "gone": []})
            if not known["forms"] or known["forms"][-1][1] != form:
                known["forms"].append((at, form))
            if known["gone"] and known["gone"][-1][1] is None:
                known["gone"][-1] = (known["gone"][-1][0], at)
            known["play"] = {k: play.get(k) for k in ("id", "sequenceNumber", "wallclock", "scoringPlay", "isTurnover", "period", "clock", "start", "end")}
        for play_id, known in plays.items():
            if play_id not in here and (not known["gone"] or known["gone"][-1][1]):
                known["gone"].append((at, None))
        competition = ((body.get("header") or {}).get("competitions") or [{}])[0]
        sides = {c.get("homeAway"): c.get("score") for c in competition.get("competitors") or []}
        view = f"{sides.get('away')}-{sides.get('home')}"
        if sides.get("away") is not None and (not scores or scores[-1][1] != view):
            scores.append((at, view))
        if last is not None:
            for path, _, new in differences(last, body):
                census.change(at, path, new)
        if polled % SAMPLE == 0 and ((competition.get("status") or {}).get("type") or {}).get("state") == "in":
            census.sample(at, body)
            size = max(size, len(json.dumps(record["body"], separators=(",", ":"))))
        polled += 1
        last = body
    return {"polls": polls, "census": census, "plays": plays, "scores": scores, "size": size}


def read_dashboard(folder, games):
    """What our page showed in each game's own row. Members' picks are left out."""
    rows = {g: [] for g in games}
    messages, connects, closes = [], [], []
    for record in rl.read_log(os.path.join(folder, "dashboard")):
        at, kind = rl.parse_time(record["at"]), record.get("kind")
        if kind == "page":
            connects.append(at)
        elif kind == "closed":
            closes.append((at, record.get("error", "stream ended")))
        else:
            messages.append(at)
        if record.get("event") != "game-state-update":
            continue
        data = record.get("data", "")
        for game in games:
            if f'id="game-{game}"' in data:
                rows[game].append((at, page_row(data, game)))
    return {"rows": {g: list(rl.changes(r)) for g, r in rows.items()}, "messages": messages, "connects": connects, "closes": closes}


def page_row(data, game):
    def shown(prefix):
        found = re.search(rf'id="{prefix}-{game}"[^>]*>(.*?)</span>', data, re.S)
        return rl.visible_text(found.group(1)) if found else None

    return {"score": rl.dashboard_view(data, game), "clock": shown("game-time"), "ball": shown("possession"),
            "red": "RED ZONE" in data, "text": rl.visible_text(data)}


def brief(value):
    text = value if isinstance(value, str) else json.dumps(value, separators=(",", ":"))
    return text if len(text) <= 160 else text[:157] + "..."


def recorded_games(folder):
    return sorted(name.removeprefix("detail-") for name in os.listdir(folder) if name.startswith("detail-"))


def load(folder, work):
    """Everything above, for every game, from --work when it is up to date."""
    sources = sorted((os.path.join(root, f), os.path.getsize(os.path.join(root, f))) for root, _, files in os.walk(folder) for f in files)
    code = b"".join(open(m, "rb").read() for m in (__file__, rl.__file__))
    key = hashlib.sha256(repr(sources).encode() + code).hexdigest()[:16]
    kept = os.path.join(work, f"reduced-{key}.pickle")
    if os.path.exists(kept):
        with open(kept, "rb") as f:
            return pickle.load(f)
    games = recorded_games(folder)
    # One process short of the Pi's four, at low priority: the app runs there too.
    with concurrent.futures.ProcessPoolExecutor(3, initializer=getattr(os, "nice", int), initargs=(10,)) as pool:
        board = pool.submit(read_board, folder, games)
        details = {g: pool.submit(read_detail, folder, g) for g in games}
        page = pool.submit(read_dashboard, folder, games)
        data = {"board": board.result(), "detail": {g: d.result() for g, d in details.items()}, "page": page.result()}
    os.makedirs(work, mode=0o700, exist_ok=True)
    with open(kept + ".part", "wb") as f:
        pickle.dump(data, f)
    os.replace(kept + ".part", kept)
    return data


# --- one game, lined up ------------------------------------------------------


def kind_of(play_type, turnover):
    text = play_type.lower()
    if "touchdown" in text:
        return "Touchdown"
    if "field goal good" in text:
        return "Field goal"
    if "field goal" in text:
        return "Missed field goal"
    if "safety" in text:
        return "Safety"
    if turnover or "interception" in text or "(opponent)" in text:
        return "Turnover"
    for word, kind in (("punt", "Punt"), ("kickoff", "Kickoff"), ("timeout", "Timeout"), ("two-minute", "Timeout"), ("end ", "Quarter or half ends"), ("penalty", "Penalty")):
        if word in text:
            return kind
    return "Other play"


# Fields that repeat another one, or that no dashboard would show: `moment` leaves them out.
REPEATS = re.compile(r"competitions\.\[\d+\]\.(status|leaders)|status\.(clock|type\.(id|shortDetail|description|completed))|linescores|links|yardLine|"
                     r"shortDown|possessionText|athletesInvolved|lastPlay\.(id|start|end|team|type\.(id|abbreviation)|drive\.(id|start|end|timeElapsed))|"
                     r"probability\.(away|tie|seconds)|weather|tuneInPrompt")

SCORES = ("Touchdown", "Field goal", "Safety")
# What ESPN calls the drive's result after each. Without this, a play it never
# named would be credited with a later drive's result.
RESULTS = {"Touchdown": ("TD",), "Field goal": ("FG",), "Turnover": ("INT", "FUMBLE")}


class Play:
    """One play and when each feed first showed it, in seconds from its start."""

    def __init__(self, game, known):
        raw, forms = known["play"], known["forms"]
        self.game, self.id, self.forms = game, raw["id"], forms
        self.type, self.text, self.after = forms[-1][1]
        self.kind = kind_of(self.type, raw.get("isTurnover"))
        self.began = rl.parse_time(raw["wallclock"]) if raw.get("wallclock") else None
        self.order = int(raw.get("sequenceNumber") or 0)
        self.when = f"Q{(raw.get('period') or {}).get('number')} {(raw.get('clock') or {}).get('displayValue')}"
        self.gone = known["gone"]
        self.before = None  # the score going in, set by Game

    def since(self, at):
        return None if at is None or self.began is None else (at - self.began).total_seconds()


class Game:
    def __init__(self, data, game_id):
        self.id = game_id
        board, detail = data["board"]["games"][game_id], data["detail"][game_id]
        self.name, self.views, self.changes = board["name"], board["views"], board["changes"]
        self.board_census, self.detail_census = board["census"], detail["census"]
        self.polls, self.feed_scores, self.size = detail["polls"], detail["scores"], detail["size"]
        self.page = data["page"]["rows"][game_id]
        self.plays = sorted((Play(self, known) for known in detail["plays"].values()), key=lambda p: p.order)
        score = "0-0"
        for play in self.plays:
            play.before = score
            if not any(end is None for _, end in play.gone):
                score = play.after
        live = [at for at, v in self.views if v["state"] == "in"]
        final = [at for at, v in self.views if v["state"] == "post"]
        self.began, self.ended = (live or [None])[0], (final or [None])[0]
        self.timed = [p for p in self.plays if p.began and self.polls.was_watching(p.forms[0][0])]
        first = {}
        for at, view in self.views:
            first.setdefault(view["play"], at)
        for play in self.timed:
            play.feed = play.since(play.forms[0][0])
            play.board = play.since(first.get(play.id))
            changed = play.after != play.before
            play.board_moved = play.since(self.moved(self.views, play)) if changed else None
            play.page_moved = play.since(self.moved(self.page, play)) if changed else None
            play.result = play.since(next((at for (_, a), (at, b) in zip(self.views, self.views[1:]) if at >= play.began and b["result"] != a["result"] and b["result"] in RESULTS.get(play.kind, ())), None))
            play.board_settled = play.since(self.reached(self.views, play)) if changed else None

    def scoring(self):
        return [p for p in self.timed if p.after != p.before and p.kind in SCORES]

    def moved(self, rows, play):
        """When these rows first left the score the play started from."""
        near = [(at, v) for at, v in rows if at >= play.began - timedelta(seconds=5)]
        return next((at for at, v in near if v["score"] not in (None, play.before)), None)

    def reached(self, rows, play):
        return next((at for at, v in rows if at >= play.began and v["score"] == play.after), None)


def at_time(rows, at):
    """The row in force at a moment, from rows of (time, view)."""
    i = bisect.bisect_right(rows, at, key=lambda r: r[0])
    return rows[i - 1][1] if i else None


def scored_lately(games):
    """The windows just after each score reached the scoreboard."""
    return [(p.game.id, p.began + timedelta(seconds=p.board_moved)) for g in games for p in g.scoring() if p.board_moved is not None]


# --- the overview ------------------------------------------------------------


def spread(values):
    """Typical and worst, e.g. "31 / 55"."""
    values = [v for v in values if v is not None]
    return f"{statistics.median(values):.0f} / {max(values):.0f}" if values else "-"


def table(head, rows):
    return ["| " + " | ".join(head) + " |", "|" + "---|" * len(head)] + ["| " + " | ".join(str(c) for c in r) + " |" for r in rows] + [""]


def coverage(data, games):
    out = ["## Was everything recorded?", ""]
    rows = []
    board = data["board"]["polls"]
    for g in games:
        first, last = g.plays[0] if g.plays else None, g.ended
        since, until = g.began or board.good[0], g.ended or board.good[-1]
        lead = (first.began - g.polls.good[0]).total_seconds() / 60 if first and first.began else None
        tail = (g.polls.good[-1] - last).total_seconds() / 60 if last else None
        board_gap, feed_gap = board.gap(since, until), g.polls.gap(since, until)
        rows.append([f"{g.name} ({g.id})", "?" if lead is None else f"{lead:.0f} min before", "no final seen" if tail is None else f"{tail:.0f} min after",
                     len(g.plays), f"{board_gap[0]:.0f}s at {rl.local(board_gap[1])}", f"{feed_gap[0]:.0f}s at {rl.local(feed_gap[1])}", len(g.polls.errors)])
    out += table(["Game", "First poll, from the first play", "Last poll, from the final", "Plays", "Longest scoreboard gap in play", "Longest game feed gap in play", "Game feed errors"], rows)
    page = data["page"]
    out += [f"Scoreboard: {len(board.good)} answers, {len(board.errors)} errors. Our page: {len(page['messages'])} live messages over {len(page['connects'])} connection(s); lost: "
            + ("; ".join(f"{rl.local(at)} {why}" for at, why in page["closes"]) or "never") + ".", ""]
    return out


def delays(games):
    plays = [p for g in games for p in g.timed]
    out = ["## Seconds from a play's start until it shows (typical / worst)", "", "A play's start is ESPN's own timestamp for it. We polled every 4 seconds.", ""]
    rows = []
    for kind in sorted({p.kind for p in plays}, key=lambda k: (k not in SCORES, k)):
        of = [p for p in plays if p.kind == kind]
        rows.append([kind, len(of), spread(p.feed for p in of), spread(p.board for p in of), sum(p.board is None for p in of),
                     spread(p.board_moved for p in of), spread(p.board_settled for p in of), spread(p.page_moved for p in of)])
    out += table(["Play", "Count", "Game feed has it", "Scoreboard's last play is it", "Never on the scoreboard", "Scoreboard score moves", "Scoreboard score settles", "Our page's score moves"], rows)
    both = [p for p in plays if p.board is not None]
    lead = [p.feed - p.board for p in both]
    out += [f"Of {len(both)} plays on both feeds, the scoreboard was first (by over 2 s) for {sum(d > 2 for d in lead)} and the game feed for {sum(d < -2 for d in lead)}; the scoreboard's typical lead was {statistics.median(lead):.0f} s." if both else "", ""]
    return out


def buckets(games):
    """What each feed says at the end of each stretch after a play began."""
    out = ["## After a score or turnover, how many show it by then", ""]
    head = ["Play", "Signal"] + [f"{b} s" if b < 60 else f"{b // 60} min" for b in BUCKETS]
    rows = []
    signals = (("game feed has the play", lambda p: p.feed), ("scoreboard's last play is it", lambda p: p.board),
               ("scoreboard names the drive's result", lambda p: p.result), ("scoreboard's score moved", lambda p: p.board_moved), ("our page's score moved", lambda p: p.page_moved))
    for kind in ("Touchdown", "Field goal", "Turnover"):
        of = [p for g in games for p in g.timed if p.kind == kind and (kind == "Turnover" or p.after != p.before)]
        if not of:
            continue
        for name, when in signals:
            if kind == "Turnover" and name.endswith("score moved"):
                continue
            rows.append([kind, name] + [f"{sum(when(p) is not None and when(p) <= b for p in of)} of {len(of)}" for b in BUCKETS])
        for name, source, holds in (("scoreboard gives a down", "views", has_down), ("our page shows a down", "page", has_down),
                                    ("scoreboard says red zone", "views", lambda v: v["red"]), ("our page says RED ZONE", "page", lambda v: v["red"])):
            states = [[at_time(getattr(p.game, source), p.began + timedelta(seconds=b)) for p in of] for b in BUCKETS]
            rows.append([kind, name] + [f"{sum(bool(v) and holds(v) for v in s)} of {len(of)}" for s in states])
    return out + table(head, rows)


def steps(games):
    """The forms each scoring play took on the scoreboard."""
    out = ["## Does a score move in steps?", ""]
    for g in games:
        for p in g.scoring():
            path = [p.before]
            for at, v in g.views:
                if p.board_moved is None or not p.board_moved <= p.since(at) <= max(AFTER_SCORE, p.board_settled or 0):
                    continue
                if v["score"] != path[-1]:
                    path.append(v["score"])
            if len(path) > 2 and p.before not in path[1:]:  # else it was taken back: see the oddities
                gap = f", {p.board_settled - p.board_moved:.0f} s apart" if p.board_settled is not None else ""
                out.append(f"- {g.name} {p.when} {p.type}: {' > '.join(path)}{gap}")
    return out + ([""] if len(out) > 2 else ["None did.", ""])


def has_down(view):
    """Whether a row gives a down to play. After a score ESPN often names only
    the team, which is not a ball position."""
    return "&" in (view.get("ball") or "")


def spells(rows, holds, until):
    """How long each unbroken run of rows for which `holds` lasted."""
    found, since = [], None
    for at, view in rows:
        if holds(view) and since is None:
            since = at
        elif not holds(view) and since is not None:
            found.append((since, (at - since).total_seconds()))
            since = None
    if since is not None and until and until > since:
        found.append((since, (until - since).total_seconds()))
    return found


def breaks(games):
    out = ["## Kickoff, quarter breaks, halftime and the final, as our page showed them", ""]
    for g in games:
        last = None
        for at, v in g.views:
            if (v["status"], v["period"]) == last or v["state"] == "pre":
                continue
            last = (v["status"], v["period"])
            if v["status"] == "STATUS_IN_PROGRESS" and v["period"] in (2, 4):
                continue
            page = at_time(g.page, at + timedelta(seconds=30)) or {}
            out.append(f"- {g.name} {rl.local(at)} {rl.board_line({**v, 'last': (v.get('last') or '')[:70]})}. **Page 30 s later:** {page.get('clock') or 'no clock'}, {page.get('ball') or 'no ball position'}{', RED ZONE' if page.get('red') else ''}")
    return out + [""]


def number(score):
    return [int(x) if x.isdigit() else 0 for x in score.split("-")]


def fell(rows):
    """Times a score went down on either side."""
    found, last = [], None
    for at, score in rows:
        if score is None or "None" in score:
            continue
        if last and any(b < a for a, b in zip(number(last), number(score))):
            found.append((at, last, score))
        last = score
    return found


def corrections(g):
    """Plays whose type or score changed, or that vanished. Rewording is only counted."""
    big, reworded = [], 0
    for p in g.plays:
        for (_, old), (at, new) in zip(p.forms, p.forms[1:]):
            if old[0] != new[0] or old[2] != new[2]:
                big.append((at, p, f"{old[0]} {old[2]} became {new[0]} {new[2]}"))
            else:
                reworded += 1
        for at, back in p.gone:
            big.append((at, p, "removed" + (f", back after {(back - at).total_seconds():.0f} s" if back else " for good")))
    return sorted(big, key=lambda c: c[0]), reworded


def oddities(games):
    out = ["## Oddities", ""]
    for g in games:
        out.append(f"**{g.name}**")
        out.append("")
        for name, rows in (("scoreboard", [(a, v["score"]) for a, v in g.views]), ("game feed", g.feed_scores), ("our page", [(a, v["score"]) for a, v in g.page])):
            out += [f"- {name} score went down at {rl.local(at)}: {a} to {b}" for at, a, b in fell(rows)]
        big, reworded = corrections(g)
        after_try = [c for c in big if "Touchdown" in c[1].type and "removed" not in c[2] and c[2].split(" became ")[0].split(" ")[:-1] == c[2].split(" became ")[1].split(" ")[:-1]]
        rest = [c for c in big if c not in after_try]
        out.append(f"- plays edited after they appeared: {len(after_try)} touchdowns given their extra point, {reworded} reworded, {len(rest)} retyped, rescored or removed")
        out += [f"  - {rl.local(at)} {p.when} play {p.id}: {what}. {p.text[:90]}" for at, p, what in rest[:8]]
        out += [f"  - and {len(rest) - 8} more: `plays --game {g.id}`"] if len(rest) > 8 else []
        for name, holds in (("no situation block", lambda v: v["status"] == "STATUS_IN_PROGRESS" and not v["situation"]), ("no down", lambda v: v["status"] == "STATUS_IN_PROGRESS" and not has_down(v))):
            found = spells(g.views, holds, g.ended)
            out.append(f"- scoreboard with {name} while in progress: {len(found)} times, {spread(s for _, s in found)} s" if found else f"- scoreboard never lacked it in progress: {name}")
        apart = disagreements(g)
        out.append(f"- the two feeds' scores differed {len(apart)} times, {spread(s for _, s in apart)} s")
        lag, never = page_lag(g)
        out.append(f"- our page after the scoreboard changed clock or score: {spread(lag)} s; {never} of {len(lag) + never} changes never shown")
        red, idle = (sum(s for _, s in spells(g.page, holds, g.ended)) for holds in (lambda v: v["red"], lambda v: v["red"] and not has_down(v)))
        out.append(f"- our page said RED ZONE for {red / 60:.0f} min, {idle / 60:.0f} of them with no down to play")
        out.append("")
    return out


def disagreements(g):
    times = sorted({at for at, _ in g.views} | {at for at, _ in g.feed_scores})
    rows = [(at, {"apart": bool(a and b and a["score"] != b)}) for at in times for a, b in [(at_time(g.views, at), at_time(g.feed_scores, at))]]
    return spells(rows, lambda v: v["apart"], g.ended)


def page_lag(g):
    """Seconds until our page showed each new score and clock, and how many it never did."""
    lag, never, last = [], 0, None
    # In these recordings our page wrote "Q2 Halftime" as soon as the second quarter's clock read 0:00.
    page = [(t, (r["score"], (r["clock"] or "").replace("Halftime", "0:00"))) for t, r in g.page]
    for at, v in g.views:
        want = (v["score"], f"{ {5: 'OT', 6: '2OT'}.get(v['period'], 'Q' + str(v['period'])) } {v['clock']}")
        if v["status"] != "STATUS_IN_PROGRESS" or want == last:
            continue
        last = want
        if at_time(page, at) == want:  # our app polls on its own clock, and can be ahead of the recorder
            lag.append(0)
            continue
        shown = next((t for t, r in page if t >= at and r == want), None)
        if shown is None or (shown - at).total_seconds() > 120:
            never += 1
        else:
            lag.append((shown - at).total_seconds())
    return lag, never


def cost(data, games):
    ms = {"Scoreboard": data["board"]["polls"].ms, "Game feed": [m for g in games for m in g.polls.ms]}
    out = ["## What the feeds cost", ""]
    out += [f"- {name}: {spread(m)} ms an answer (typical / worst)" for name, m in ms.items() if m]
    return out + [f"- The game feed grows to {max((g.size for g in games), default=0) / 1000:.0f} KB before compression, one request per live game per poll. The scoreboard covers every game in one request.", ""]


# --- the census --------------------------------------------------------------


def census(games, feed):
    """[(pattern, % filled, % filled after a score, changes, lift, examples)].
    Filled is a share of the answers that differed from the one before, not of time.
    Lift is how much more often a field changes just after a score than at any
    other time: 1 is no different."""
    windows = defaultdict(list)
    for game_id, at in scored_lately(games):
        windows[game_id].append(at)

    def near(game, at):
        return any(0 <= (at - w).total_seconds() <= AFTER_SCORE for w in windows[game.id])

    totals = {"samples": 0, "near": 0, "live": 0.0, "live_near": 0.0}
    rows = defaultdict(lambda: {"filled": 0, "filled_near": 0, "changed": 0, "changed_near": 0, "examples": {}})
    for g in games:
        c = g.board_census if feed == "scoreboard" else g.detail_census
        totals["samples"] += len(c.samples)
        totals["near"] += sum(near(g, at) for at in c.samples)
        until = g.ended or max(g.polls.good)  # a recording can stop before the final
        if g.began:
            totals["live"] += (until - g.began).total_seconds()
            totals["live_near"] += AFTER_SCORE * len(windows[g.id])
        for name, times in c.filled.items():
            rows[name]["filled"] += len(times)
            rows[name]["filled_near"] += sum(near(g, at) for at in times)
        for name, times in c.changed.items():
            live = [at for at in times if g.began and g.began <= at <= until]
            rows[name]["changed"] += len(live)
            rows[name]["changed_near"] += sum(near(g, at) for at in live)
        for name, seen in c.examples.items():
            rows[name]["examples"].update(seen)
    out = []
    for name, r in rows.items():
        far, far_time = r["changed"] - r["changed_near"], totals["live"] - totals["live_near"]
        lift = (r["changed_near"] / totals["live_near"]) / (far / far_time) if far and far_time > 0 and totals["live_near"] else None
        out.append((name, 100 * r["filled"] / max(1, totals["samples"]), 100 * r["filled_near"] / max(1, totals["near"]), r["changed"], lift, list(r["examples"])[:4]))
    return sorted(out, key=lambda r: -r[3])


def census_table(rows):
    clean = lambda v: v.replace("|", "/").replace("\n", " ")
    return table(["Field", "Filled in", "Just after a score", "Times changed", "Change rate after a score", "Examples"],
                 [[f"`{n}`", f"{f:.0f}%", f"{fn:.0f}%", c, "-" if lift is None else f"{lift:.1f}x", "; ".join(clean(e) for e in ex)] for n, f, fn, c, lift, ex in rows])


def fields_in_brief(games):
    out = ["## Fields that move (all of them: `fields`)", ""]
    for feed, top in (("scoreboard", 24), ("detail", 24)):
        rows = census(games, feed)
        moving = [r for r in rows if r[3]]
        shown = [r for r in moving if r[5] and not re.search(r"links|logos|headshot|\$ref|guid|uid|(^|\.)id$|news|standings|lastModified", r[0])][:top]
        out += [f"**{feed}**: {len(rows)} fields, {len(moving)} ever changed during play. The {len(shown)} that changed most:", ""] + census_table(shown)
    return out


def overview(data):
    games = [Game(data, g) for g in data["detail"]]
    unusable = [g for g in games if not (g.polls.good and g.views and g.plays)]
    games = sorted((g for g in games if g not in unusable), key=lambda g: g.polls.good[0])
    out = ["# Live recordings: " + ", ".join(g.name for g in games), "", "Times are Pacific.", ""]
    out += [f"**{g.name} ({g.id}) is left out: a feed has no answers, or it has no plays.**\n" for g in unusable]
    if not games:
        return "\n".join(out)
    for part in (coverage(data, games), delays(games), buckets(games), steps(games), breaks(games), oddities(games), cost(data, games), fields_in_brief(games)):
        out += part
    return "\n".join(out)


# --- close-ups ---------------------------------------------------------------


def plays(data, game_id):
    g = Game(data, game_id)
    out = [f"# {g.name}: scores and turnovers", "", "Seconds from the play's start: game feed / scoreboard's last play / scoreboard score / our page's score.", ""]
    secs = lambda v: "-" if v is None else f"{v:.0f}"
    for p in g.timed:
        if p.kind in SCORES or p.kind in ("Turnover", "Missed field goal"):
            out.append(f"- `{p.id}` {rl.local(p.began)} {p.when} {p.type}, {p.before} to {p.after}: {secs(p.feed)} / {secs(p.board)} / {secs(p.board_moved)} / {secs(p.page_moved)}. {p.text}")
    big, _ = corrections(g)
    out += ["", "## Retyped, rescored or removed", ""]
    out += [f"- `{p.id}` {rl.local(at)} {p.when}: {what}. {p.text}" for at, p, what in big]
    return "\n".join(out)


def moment(data, game_id, at, before, after, every_field=False):
    """Everything that changed on any feed around one time, oldest first."""
    g = Game(data, game_id)
    lines = [(t, f"scoreboard `{path}`: {old} > {new}") for t, path, old, new in g.changes if every_field or not REPEATS.search(path)]
    for p in g.plays:
        for i, (t, (kind, text, score)) in enumerate(p.forms):
            lines.append((t, f"game feed play {p.id} {'appeared' if i == 0 else 'edited'}: {kind}, {score}: {text}"))
        lines += [(t, f"game feed play {p.id} removed") for t, _ in p.gone]
    lines += [(t, f"our page: {row['text']}") for t, row in g.page]
    near = sorted(line for line in lines if -before <= (line[0] - at).total_seconds() <= after)
    return "\n".join([f"# {g.name}, around {rl.local(at)} Pacific", ""] + [f"- {rl.gap(at, t)} {text}" for t, text in near])


def raw(folder, game_id, feed, at):
    """The response in force at one time, as ESPN sent it."""
    found = None
    for record in rl.read_log(os.path.join(folder, "scoreboard" if feed == "scoreboard" else f"detail-{game_id}")):
        if rl.parse_time(record["at"]) > at and found is not None:
            break
        if "body" in record:
            found = record
    if found is None:
        return "Nothing recorded there."
    body = found["body"]
    if feed == "scoreboard":
        body = next((e for e in body["events"] if e["id"] == game_id), None)
    return f"Answered {found['at']}\n" + json.dumps(body, indent=1)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(dest="command", required=True)
    parts = {name: commands.add_parser(name) for name in ("overview", "plays", "fields", "moment")}
    for command in parts.values():
        command.add_argument("--dir", default="/var/lib/nfl-live-recorder")
        command.add_argument("--work", default=os.path.join(tempfile.gettempdir(), "nfl-live-analysis"))
    for name in ("plays", "moment"):
        parts[name].add_argument("--game", required=True)
    parts["fields"].add_argument("--feed", choices=FEEDS, default="scoreboard")
    parts["fields"].add_argument("--match", default="", help="only fields whose name has this in it")
    where = parts["moment"].add_mutually_exclusive_group(required=True)
    where.add_argument("--play")
    where.add_argument("--at")
    parts["moment"].add_argument("--before", type=float, default=30)
    parts["moment"].add_argument("--after", type=float, default=180)
    parts["moment"].add_argument("--all", action="store_true", help="also the fields that repeat another one")
    parts["moment"].add_argument("--raw", choices=FEEDS, help="print the whole response at that time instead")
    args = parser.parse_args()
    sys.stdout.reconfigure(encoding="utf-8")

    data = load(args.dir, args.work)
    if args.command == "overview":
        print(overview(data))
    elif args.command == "plays":
        print(plays(data, args.game))
    elif args.command == "fields":
        print("Filled in is a share of the answers that differed from the one before, not of time.\n")
        print("\n".join(census_table([r for r in census([Game(data, g) for g in data["detail"]], args.feed) if args.match in r[0]])))
    else:
        at = rl.parse_time(args.at) if args.at else next((p.began for p in Game(data, args.game).plays if p.id == args.play), None)
        if at is None:
            sys.exit(f"no play {args.play} with a start time in game {args.game}")
        print(raw(args.dir, args.game, args.raw, at) if args.raw else moment(data, args.game, at, args.before, args.after, args.all))
    return 0


if __name__ == "__main__":
    sys.exit(main())
