#!/usr/bin/env python3
"""Record what ESPN and our dashboard say during live games, to compare later.

  record_live.py check                       try every source once, save nothing
  record_live.py record  --games ID ...      record those games, then exit
  record_live.py summary --game ID           print a timeline of one recorded game

It runs beside the app, never inside it (see .scratch/live-recording/spec.md).
Standard library only, Python 3.11, so the Pi needs nothing installed.

Every source is a gzipped file of JSON lines, one per response or message, under
the recordings folder. A new file starts on each run, so a file cut short by a
power loss spoils only its own last line. Read them with `read_log`, or zcat.

  scoreboard/*.jsonl.gz      the week's scoreboard, the feed the app polls
  detail-<game>/*.jsonl.gz   the game's own feed: plays, drives, win probability
  dashboard/*.jsonl.gz       the page and live updates a Visitor got from our app

Each line has "at", when the response or message arrived (UTC). ESPN lines add
"ms" (how long the request took), "age" (seconds the response had been cached)
and either "body" or "same": true when the body matched the one before it.
"""
import argparse
import gzip
import hashlib
import html
import json
import os
import re
import shutil
import signal
import sys
import threading
import time
import urllib.error
import urllib.request
import zlib
from datetime import datetime, timedelta, timezone

ESPN = "https://site.api.espn.com/apis/site/v2/sports/football/nfl"
APP = "http://localhost:8080"
MIN_FREE_BYTES = 5 * 1024**3  # the Pi also runs the app: never fill its disk


def now():
    return datetime.now(timezone.utc)


def stamp(t):
    return t.isoformat(timespec="milliseconds").replace("+00:00", "Z")


def parse_time(text):
    return datetime.fromisoformat(text.replace("Z", "+00:00"))


def say(message):
    print(message, flush=True)


# --- files -------------------------------------------------------------------


class Log:
    """One source's file for this run. Each line is its own gzip member, so all
    that was written can be read back however the run ends."""

    def __init__(self, folder):
        os.makedirs(folder, exist_ok=True)
        self.path = os.path.join(folder, now().strftime("%Y%m%dT%H%M%S%fZ") + ".jsonl.gz")
        self.lock = threading.Lock()

    def write(self, record):
        data = gzip.compress((json.dumps(record, separators=(",", ":")) + "\n").encode())
        with self.lock, open(self.path, "ab") as f:
            f.write(data)


def read_log(folder):
    """Every record of one source, oldest first, across runs."""
    if not os.path.isdir(folder):
        return
    for name in sorted(os.listdir(folder)):
        try:
            with gzip.open(os.path.join(folder, name), "rt", encoding="utf-8") as f:
                for line in f:
                    yield json.loads(line)
        except (EOFError, zlib.error, gzip.BadGzipFile, json.JSONDecodeError):
            continue  # cut short mid-write: the lines before it were read


# --- fetching ----------------------------------------------------------------


def fetch(url, timeout=10):
    """GET url as (record, body bytes or None). An error is a record too."""
    started, clock = now(), time.monotonic()
    request = urllib.request.Request(url, headers={"Accept-Encoding": "gzip", "User-Agent": "live-recorder/1.0"})
    record = {}
    body = None
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            body = response.read()
            if response.headers.get("Content-Encoding") == "gzip":
                body = gzip.decompress(body)
            record["status"] = response.status
            record["age"] = response.headers.get("Age")
    except urllib.error.HTTPError as e:
        record.update(status=e.code, error=str(e), retry_after=e.headers.get("Retry-After"))
    except Exception as e:  # any network fault: record it and carry on
        record["error"] = f"{type(e).__name__}: {e}"
    record["at"] = stamp(now())
    record["asked"] = stamp(started)
    record["ms"] = round((time.monotonic() - clock) * 1000)
    return record, body


class Pace:
    """How long to wait between ESPN requests on one feed. The feeds share it:
    an error on any of them doubles the wait for all, up to a minute, and good
    answers bring it back down. The app polls from the same address, so the
    recorder gives way first."""

    def __init__(self, every, slowest=60.0):
        self.every, self.slowest, self.wait = every, slowest, every
        self.lock = threading.Lock()

    def heard(self, record):
        with self.lock:
            if "error" in record:
                asked = record.get("retry_after") or ""
                self.wait = min(self.slowest, max(self.wait * 2, float(asked) if asked.isdigit() else 0))
            else:
                self.wait = max(self.every, self.wait / 2)
            return self.wait


class Feed:
    """One ESPN address and the file its answers go to."""

    def __init__(self, url, log, pace):
        self.url, self.log, self.pace = url, log, pace
        self.last = None  # digest of the last body saved
        self.heard = None  # the last answer, until it is saved: (record, body, digest)

    def ask(self):
        """Fetch once. Returns the decoded body, or None on an error."""
        record, raw = fetch(self.url)
        body = None
        if raw is not None:
            try:
                body = json.loads(raw)
            except ValueError as e:
                record["error"] = f"not JSON: {e}"
        self.pace.heard(record)
        if "error" in record:
            say(f"{self.url}: {record['error']}")
        self.heard = (record, body, hashlib.sha1(raw).digest() if body is not None else None)
        return body

    def save(self):
        """Save the last answer."""
        record, body, digest = self.heard
        if body is not None and digest == self.last:
            record["same"] = True
        elif body is not None:
            record["body"] = body
            self.last = digest
        self.log.write(record)


# --- recording ---------------------------------------------------------------


class Game:
    """What the scoreboard last said about one game to record."""

    def __init__(self, game_id):
        self.id = game_id
        self.start = None
        self.name = str(game_id)
        self.state = "pre"
        self.seen_live = False
        self.ended = None  # when the scoreboard first called it over
        self.recording = False
        self.done = False


class Recorder:
    def __init__(self, folder, season, week, games, espn=ESPN, app=APP, every=4.0, lead=900.0, tail=900.0, idle=600.0):
        self.folder, self.espn, self.app = folder, espn, app
        self.games = {str(g): Game(str(g)) for g in games}
        self.every, self.lead, self.tail, self.idle = every, lead, tail, idle
        self.pace = Pace(every)
        self.board = Feed(f"{espn}/scoreboard?dates={season}&seasontype=2&week={week}", Log(os.path.join(folder, "scoreboard")), self.pace)
        self.stop = threading.Event()
        self.threads = []

    def recording(self):
        return any(g.recording and not g.done for g in self.games.values())

    def follow(self, body):
        """Take each game's start time and state from the scoreboard."""
        for event in body.get("events", []):
            game = self.games.get(event.get("id"))
            if game is None or game.done:
                continue
            game.start = parse_time(event["date"])
            game.name = event.get("shortName", game.id)
            game.state = event["status"]["type"]["state"]
            if game.state == "in":
                game.seen_live, game.ended = True, None
            elif game.state == "post" and game.ended is None:
                game.ended = now()

    def move(self, game):
        """Start or finish recording one game. Returns whether it was being
        recorded at any point in this step."""
        t = now()
        if game.start is None or game.done:
            return False
        if not game.recording and t >= game.start - timedelta(seconds=self.lead):
            game.recording = True
            say(f"recording {game.name} ({game.id})")
            thread = threading.Thread(target=self.watch, args=(game,), daemon=True)
            thread.start()
            self.threads.append(thread)
        # A game already over when this run began is polled once, for its final plays.
        tail = self.tail if game.seen_live else 0
        over = game.ended is not None and t >= game.ended + timedelta(seconds=tail)
        stuck = t >= game.start + timedelta(hours=10)
        if game.recording and (over or stuck):
            game.done = True
            say(f"finished {game.name} ({game.id})")
        return game.recording

    def watch(self, game):
        feed = Feed(f"{self.espn}/summary?event={game.id}", Log(os.path.join(self.folder, f"detail-{game.id}")), self.pace)
        while not self.stop.is_set():
            started = time.monotonic()
            feed.ask()
            feed.save()
            if game.done:
                return
            self.stop.wait(max(0, self.pace.wait - (time.monotonic() - started)))

    def listen(self):
        """Save what a Visitor's dashboard gets, while a game is being recorded."""
        log = Log(os.path.join(self.folder, "dashboard"))
        while not self.stop.is_set():
            if not self.recording():
                self.stop.wait(min(5, self.every))
                continue
            record, page = fetch(self.app + "/")
            log.write({**record, "kind": "page", "html": (page or b"").decode("utf-8", "replace")})
            try:
                with urllib.request.urlopen(self.app + "/events", timeout=90) as stream:
                    for message in messages(stream):
                        log.write({"at": stamp(now()), "kind": "event", **message})
                        if self.stop.is_set() or not self.recording():
                            break
                    else:
                        log.write({"at": stamp(now()), "kind": "closed"})
            except Exception as e:  # the app restarting must not end the recording
                log.write({"at": stamp(now()), "kind": "closed", "error": f"{type(e).__name__}: {e}"})
            self.stop.wait(min(5, self.every))

    def run(self):
        threading.Thread(target=self.listen, daemon=True).start()
        while not self.stop.is_set():
            started = time.monotonic()
            if shutil.disk_usage(self.folder).free < MIN_FREE_BYTES:
                say("stopping: under 5 GB free on this disk")
                break
            body = self.board.ask()
            if body is not None:
                self.follow(body)
            if any([self.move(game) for game in self.games.values()]):
                self.board.save()
            left = [g for g in self.games.values() if not g.done]
            if not left:
                break
            wait = self.pace.wait
            if body is not None and not self.recording():
                starts = [(g.start - now()).total_seconds() - self.lead for g in left if g.start]
                wait = max(wait, min([self.idle] + starts))
            self.stop.wait(max(0, wait - (time.monotonic() - started)))
        for thread in self.threads:  # let each game's last poll finish
            thread.join(timeout=self.pace.wait + 15)
        self.stop.set()
        say("done")


def messages(stream):
    """The messages of a server-sent event stream."""
    message = {}
    for raw in stream:
        line = raw.decode("utf-8", "replace").rstrip("\r\n")
        if not line:
            if message:
                yield message
            message = {}
            continue
        field, _, value = line.partition(":")
        if field in ("event", "id", "data"):
            value = value.removeprefix(" ")
            message[field] = message[field] + "\n" + value if field == "data" and "data" in message else value


# --- summary -----------------------------------------------------------------


def board_view(event):
    """The scoreboard fields a live row could show, for one game."""
    competition = event["competitions"][0]
    score = {c["homeAway"]: c.get("score") for c in competition["competitors"]}
    teams = {c["team"]["id"]: c["team"].get("abbreviation", "?") for c in competition["competitors"]}
    status, situation = event["status"], competition.get("situation")
    view = {
        "score": f"{score.get('away')}-{score.get('home')}",
        "status": status["type"].get("name"),
        "period": status.get("period"),
        "clock": status.get("displayClock"),
        "situation": situation is not None,
    }
    if situation:
        last = situation.get("lastPlay") or {}
        view["ball"] = " ".join(filter(None, [teams.get(situation.get("possession")), situation.get("downDistanceText")]))
        view["last"] = f"{(last.get('type') or {}).get('text', '?')} ({last.get('scoreValue', 0)}): {last.get('text', '')}"
    return view


def board_line(view):
    text = f"{view['score']}, Q{view['period']} {view['clock']}, {view['status']}"
    if not view["situation"]:
        return text + ", **no situation block**"
    return f"{text}, {view['ball'] or 'no ball position'}; last play {view['last']}"


def changes(rows):
    """Keep the rows whose view differs from the one before."""
    last = object()
    for at, view in rows:
        if view != last:
            last = view
            yield at, view


def dashboard_view(text, game_id):
    """What a live update says about one game: its score and visible text."""
    def cell(side):
        found = re.search(rf'id="{side}-score-{game_id}-[^>]*>\s*(\d+)', text)
        return found.group(1) if found else None

    away, home = cell("away"), cell("home")
    return f"{away}-{home}" if away is not None and home is not None else None


def visible_text(fragment):
    return re.sub(r"\s+", " ", html.unescape(re.sub(r"<[^>]+>", " ", fragment))).strip()


class Recording:
    """One game's recording, read back and lined up by time."""

    def __init__(self, folder, game_id):
        self.game_id = str(game_id)
        self.name = self.game_id
        rows = []
        for record in read_log(os.path.join(folder, "scoreboard")):
            for event in record.get("body", {}).get("events", []):
                if event["id"] == self.game_id:
                    self.name = event.get("shortName", self.name)
                    rows.append((parse_time(record["at"]), board_view(event)))
        self.board = list(changes(rows))

        self.plays = {}  # id -> the play's latest form, with "versions" as each first arrived
        for record in read_log(os.path.join(folder, f"detail-{self.game_id}")):
            if "body" in record:
                self.read_plays(parse_time(record["at"]), record["body"])

        self.dashboard = []  # (at, event name, score or None, text)
        for record in read_log(os.path.join(folder, "dashboard")):
            data = record.get("data", "")
            if record.get("kind") == "event" and re.search(rf"\b{self.game_id}\b", data):
                self.dashboard.append((parse_time(record["at"]), record.get("event"), dashboard_view(data, self.game_id), visible_text(data)))

    def read_plays(self, at, body):
        drives = body.get("drives") or {}
        for drive in (drives.get("previous") or []) + [drives.get("current") or {}]:
            for play in drive.get("plays") or []:
                known = self.plays.get(play["id"], {"versions": []})
                form = (play.get("type", {}).get("text"), play.get("text"), f"{play.get('awayScore')}-{play.get('homeScore')}")
                if not known["versions"] or known["versions"][-1][1] != form:
                    known["versions"].append((at, form))
                self.plays[play["id"]] = {**play, "versions": known["versions"]}

    def moments(self):
        """The scores and turnovers, in order, each with the score before it."""
        found, before = [], "0-0"
        ordered = sorted(self.plays.values(), key=lambda p: (p.get("wallclock") or "", int(p.get("sequenceNumber") or 0)))
        for play in ordered:
            kind = play.get("type", {}).get("text") or ""
            after = f"{play.get('awayScore')}-{play.get('homeScore')}"
            turnover = play.get("isTurnover") or re.search(r"interception|fumble recovery \(opponent\)", kind, re.I)
            if (play.get("scoringPlay") or turnover) and play.get("wallclock"):
                found.append((play, before, after))
            if play.get("scoringPlay"):
                before = after
        return found

    def first(self, rows, since, wanted):
        return next((at for at, score in rows if at >= since and score is not None and wanted(score)), None)


def report(recording):
    out = [f"# {recording.name} ({recording.game_id})", ""]
    if not recording.board:
        return f"No recording of game {recording.game_id} here."
    out += [f"Recorded {local(recording.board[0][0])} to {local(recording.board[-1][0])} Pacific. Times after a play count from its ESPN timestamp, which is about when the play began.", ""]
    board_scores = [(at, view["score"]) for at, view in recording.board]
    page_scores = [(at, score) for at, _, score, _ in recording.dashboard]

    out += ["## How long each score took to arrive", "", "| Play | Score | Began | Game feed had the play | Scoreboard score moved | Scoreboard score settled | Dashboard score moved |", "|---|---|---|---|---|---|---|"]
    for play, before, after in recording.moments():
        if not play.get("scoringPlay"):
            continue
        began = parse_time(play["wallclock"])
        since = began - timedelta(seconds=5)
        moved = recording.first(board_scores, since, lambda s: s != before)
        settled = recording.first(board_scores, since, lambda s: s == after)
        shown = recording.first(page_scores, since, lambda s: s != before)
        out.append(f"| {play['type'].get('text')} | {before} to {after} | {local(began)} | " + " | ".join(gap(began, t) for t in (play["versions"][0][0], moved, settled, shown)) + " |")

    out += ["", "## Around each score and turnover"]
    for play, before, after in recording.moments():
        began = parse_time(play["wallclock"])
        period, clock = play.get("period", {}).get("number"), play.get("clock", {}).get("displayValue")
        out += ["", f"### {play['type'].get('text')}, Q{period} {clock}, {local(began)}", "", play.get("text", ""), ""]
        lines = [(at, f"game feed: {kind}, {score}: {text}") for at, (kind, text, score) in play["versions"]]
        lines += [(at, "scoreboard: " + board_line(view)) for at, view in recording.board]
        lines += [(at, f"dashboard `{event}`: {text[:160]}") for at, event, _, text in recording.dashboard]
        near = [line for line in lines if timedelta(seconds=-30) <= line[0] - began <= timedelta(seconds=180)]
        out += [f"- {gap(began, at)} {text}" for at, text in sorted(near)]

    out += ["", "## Quarter breaks, halftime, delays and the final", ""]
    last = None
    for at, view in recording.board:
        if (view["status"], view["period"]) != last:
            last = (view["status"], view["period"])
            out.append(f"- {local(at)} scoreboard: {board_line(view)}")

    without = [(at, view) for at, view in recording.board if view["status"] == "STATUS_IN_PROGRESS" and not view["situation"]]
    out += ["", f"The scoreboard dropped the situation block {len(without)} time(s) while play was in progress, which leaves the app no clock to show."]
    return "\n".join(out)


def gap(began, at):
    return "not seen" if at is None else f"{(at - began).total_seconds():+.0f}s"


def local(t):
    try:
        from zoneinfo import ZoneInfo
        t = t.astimezone(ZoneInfo("America/Los_Angeles"))
    except Exception:  # Windows without tzdata: December games are at UTC-8
        t = t.astimezone(timezone(timedelta(hours=-8)))
    return t.strftime("%a %H:%M:%S")


# --- command line ------------------------------------------------------------


def check(args):
    """Try every source once. Exits 1 if any fails."""
    ok = True
    board, raw = fetch(f"{args.espn}/scoreboard?dates={args.season}&seasontype=2&week={args.week}")
    events = {e["id"]: e for e in json.loads(raw)["events"]} if raw else {}
    say(f"scoreboard: {board.get('error') or 'ok'}")
    ok &= raw is not None
    for game in args.games:
        found = events.get(game)
        say(f"game {game}: " + (f"{found['shortName']}, {local(parse_time(found['date']))} Pacific, {found['status']['type']['name']}" if found else "NOT on that week's scoreboard"))
        ok &= found is not None
    detail, raw = fetch(f"{args.espn}/summary?event={args.games[0]}")
    say(f"game feed: {detail.get('error') or 'ok'}")
    ok &= raw is not None
    try:
        with urllib.request.urlopen(args.app + "/events", timeout=10) as stream:
            # The app opens the stream with a comment; its first message can be 30 seconds away.
            ok &= bool(stream.readline())
            say("dashboard live updates: ok")
    except Exception as e:
        say(f"dashboard live updates: {type(e).__name__}: {e}")
        ok = False
    return 0 if ok else 1


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(dest="command", required=True)
    for name in ("check", "record"):
        command = commands.add_parser(name)
        command.add_argument("--season", type=int, default=2026)
        command.add_argument("--week", type=int, default=16)
        command.add_argument("--games", nargs="+", required=True, help="ESPN game IDs")
        command.add_argument("--espn", default=ESPN)
        command.add_argument("--app", default=APP)
    commands.choices["record"].add_argument("--dir", required=True)
    summary = commands.add_parser("summary")
    summary.add_argument("--game", required=True)
    summary.add_argument("--dir", required=True)
    args = parser.parse_args()

    if args.command == "check":
        return check(args)
    if args.command == "summary":
        sys.stdout.reconfigure(encoding="utf-8")
        print(report(Recording(args.dir, args.game)))
        return 0
    os.umask(0o077)  # after Reveal Time the dashboard file holds members' names and picks
    recorder = Recorder(args.dir, args.season, args.week, args.games, args.espn, args.app)
    signal.signal(signal.SIGTERM, lambda *_: recorder.stop.set())
    recorder.run()
    return 0


if __name__ == "__main__":
    sys.exit(main())
