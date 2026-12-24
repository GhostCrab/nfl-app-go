"""Runs the recorder against a stand-in for ESPN and the app, playing a short
made-up game: scheduled, a touchdown, its extra point, then final.

    python scripts/live_recorder/record_live_test.py
"""
import json
import os
import tempfile
import threading
import time
import unittest
from datetime import timedelta
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from unittest import mock

import record_live as rl

GAME = "900001"


class Club:
    """The stand-in's state. A test moves it along with `to`."""

    def __init__(self):
        self.start = rl.now() + timedelta(seconds=0.3)
        self.state, self.name, self.score = "pre", "STATUS_SCHEDULED", (0, 0)
        self.situation, self.plays = None, []
        self.fail = 0
        self.quiet = 0  # seconds before a live connection's first message
        self.asked = []
        self.pushed = []

    def to(self, **changed):
        self.__dict__.update(changed)

    def scoreboard(self):
        competition = {"competitors": [
            {"homeAway": "home", "score": str(self.score[1]), "team": {"id": "2", "abbreviation": "HOM"}},
            {"homeAway": "away", "score": str(self.score[0]), "team": {"id": "1", "abbreviation": "AWY"}}]}
        if self.situation:
            competition["situation"] = self.situation
        return {"events": [{"id": GAME, "shortName": "AWY @ HOM", "date": rl.stamp(self.start), "competitions": [competition],
                            "status": {"type": {"state": self.state, "name": self.name}, "period": 1, "displayClock": "9:49"}}]}

    def detail(self):
        return {"drives": {"previous": [], "current": {"plays": self.plays}}}


def serve(club):
    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *_):
            pass

        def do_GET(self):
            club.asked.append((time.monotonic(), self.path))
            if self.path == "/events":
                self.send_response(200)
                self.end_headers()
                sent = 0
                self.wfile.write(b": connected\n\n")
                self.wfile.flush()
                time.sleep(club.quiet)
                while club.state != "gone":
                    for event, data in club.pushed[sent:]:
                        self.wfile.write(f"id: {sent}\nevent: {event}\ndata: {data}\n\n".encode())
                        sent += 1
                    self.wfile.write(b"event: heartbeat\ndata: keep-alive\n\n")
                    self.wfile.flush()
                    time.sleep(0.02)
                return
            if club.fail and self.path != "/":
                club.fail -= 1
                self.send_error(503)
                return
            body = b"<p>page</p>" if self.path == "/" else json.dumps(club.scoreboard() if "scoreboard" in self.path else club.detail()).encode()
            self.send_response(200)
            self.end_headers()
            self.wfile.write(body)

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    server.handle_error = lambda *_: None  # the recorder hanging up is normal
    server.daemon_threads = True
    threading.Thread(target=server.serve_forever, daemon=True).start()
    return server, f"http://127.0.0.1:{server.server_port}"


class RecorderTest(unittest.TestCase):
    def setUp(self):
        quiet = mock.patch.object(rl, "say")
        quiet.start()
        self.addCleanup(quiet.stop)
        self.club = Club()
        self.server, self.url = serve(self.club)
        self.tmp = tempfile.TemporaryDirectory(ignore_cleanup_errors=True)
        self.dir = self.tmp.name
        self.addCleanup(self.tmp.cleanup)
        self.addCleanup(self.server.shutdown)
        self.addCleanup(self.club.to, state="gone")

    def recorder(self, **kw):
        options = {"every": 0.05, "lead": 0.1, "tail": 0.3, "idle": 0.1, **kw}
        return rl.Recorder(self.dir, 2026, 16, [GAME], self.url, self.url, **options)

    def start(self, **kw):
        recorder = self.recorder(**kw)
        thread = threading.Thread(target=recorder.run, daemon=True)
        thread.start()
        return recorder, thread

    def finish(self, thread):
        thread.join(timeout=10)
        self.assertFalse(thread.is_alive(), "the recorder did not exit after the last game")

    def play_a_game(self):
        club = self.club
        _, thread = self.start()
        time.sleep(0.6)
        club.to(state="in", name="STATUS_IN_PROGRESS", situation={"possession": "1", "downDistanceText": "1st & 10 at HOM 49", "lastPlay": {"type": {"text": "Rush"}, "text": "run"}})
        time.sleep(0.3)
        play = {"id": "77", "sequenceNumber": "5", "type": {"text": "Passing Touchdown"}, "text": "TOUCHDOWN", "awayScore": 6, "homeScore": 0,
                "scoringPlay": True, "period": {"number": 1}, "clock": {"displayValue": "9:49"}, "wallclock": rl.stamp(rl.now())}
        club.to(plays=[play], score=(6, 0), situation=None)
        club.pushed.append(("game-state-update", f'<div id="game-{GAME}"><span id="away-score-{GAME}-2026-16">6</span><span id="home-score-{GAME}-2026-16">0</span> Q1</div>'))
        time.sleep(0.3)
        club.to(plays=[{**play, "text": "TOUCHDOWN. Extra point is GOOD", "awayScore": 7}], score=(7, 0))
        time.sleep(0.3)
        club.to(state="post", name="STATUS_FINAL")
        self.finish(thread)

    def test_it_records_a_game_and_exits(self):
        self.play_a_game()
        board = list(rl.read_log(os.path.join(self.dir, "scoreboard")))
        scores = [rl.board_view(r["body"]["events"][0])["score"] for r in board if "body" in r]
        self.assertEqual(list(dict.fromkeys(scores)), ["0-0", "6-0", "7-0"])
        self.assertTrue(any(r.get("same") for r in board), "an unchanged response is not stored again")
        kinds = {r["kind"] for r in rl.read_log(os.path.join(self.dir, "dashboard"))}
        self.assertLessEqual({"page", "event"}, kinds)

    def test_the_summary_lines_up_a_score(self):
        self.play_a_game()
        text = rl.report(rl.Recording(self.dir, GAME))
        self.assertRegex(text, r"\| Passing Touchdown \| 0-0 to 7-0 \| [^|]+ \| \+\ds \| \+\ds \| \+\ds \| \+\ds \|")
        self.assertIn("game feed: Passing Touchdown, 6-0: TOUCHDOWN\n", text)
        self.assertIn("game feed: Passing Touchdown, 7-0: TOUCHDOWN. Extra point is GOOD", text)
        self.assertIn("**no situation block**", text)
        self.assertIn("dashboard `game-state-update`: 6 0 Q1", text)
        self.assertIn("STATUS_FINAL", text)

    def test_the_check_does_not_wait_for_a_first_message(self):
        self.club.quiet = 3
        args = mock.Mock(espn=self.url, app=self.url, season=2026, week=16, games=[GAME])
        began = time.monotonic()
        self.assertEqual(rl.check(args), 0)
        self.assertLess(time.monotonic() - began, 2)

    def test_nothing_is_saved_before_the_game(self):
        self.club.start = rl.now() + timedelta(hours=1)
        recorder, thread = self.start()
        time.sleep(0.5)
        recorder.stop.set()
        self.finish(thread)
        self.assertEqual(list(rl.read_log(os.path.join(self.dir, "scoreboard"))), [])
        self.assertFalse(any("summary" in path or path == "/events" for _, path in self.club.asked))

    def test_a_postponed_game_ends_the_recording(self):
        self.club.to(state="post", name="STATUS_POSTPONED")
        _, thread = self.start()
        self.finish(thread)

    def test_a_game_already_over_is_polled_for_its_final_plays(self):
        self.club.to(state="post", name="STATUS_FINAL", start=rl.now() - timedelta(hours=5))
        _, thread = self.start(tail=60)
        self.finish(thread)
        self.assertEqual(len(list(rl.read_log(os.path.join(self.dir, f"detail-{GAME}")))), 1)
        self.assertIn("STATUS_FINAL", rl.report(rl.Recording(self.dir, GAME)))

    def test_errors_are_saved_and_recording_carries_on(self):
        self.club.to(state="in", name="STATUS_IN_PROGRESS", start=rl.now())
        recorder, thread = self.start()
        time.sleep(0.3)
        self.club.fail = 3
        time.sleep(1.5)
        self.assertEqual(recorder.pace.wait, 0.05, "good answers bring the pace back")
        self.club.to(state="post", name="STATUS_FINAL")
        self.finish(thread)
        records = [r for folder in ("scoreboard", f"detail-{GAME}") for r in rl.read_log(os.path.join(self.dir, folder))]
        self.assertEqual(sum(r.get("status") == 503 for r in records), 3)

    def test_it_stops_before_the_disk_fills(self):
        with mock.patch.object(rl.shutil, "disk_usage", return_value=mock.Mock(free=1)):
            _, thread = self.start()
            self.finish(thread)

    def test_a_cut_off_file_keeps_its_earlier_lines_and_the_next_run(self):
        folder = os.path.join(self.dir, "x")
        first = rl.Log(folder)
        first.write({"n": 1})
        first.write({"n": 2})
        with open(first.path, "rb+") as f:
            f.truncate(os.path.getsize(first.path) - 5)
        time.sleep(0.01)
        rl.Log(folder).write({"n": 3})
        got = [r["n"] for r in rl.read_log(folder)]
        self.assertEqual((got[0], got[-1]), (1, 3))


class PaceTest(unittest.TestCase):
    def test_errors_slow_every_feed_and_good_answers_recover(self):
        pace = rl.Pace(4)
        self.assertEqual([pace.heard({"error": "x"}) for _ in range(5)], [8, 16, 32, 60, 60])
        self.assertEqual([pace.heard({}) for _ in range(5)], [30, 15, 7.5, 4, 4])
        self.assertEqual(pace.heard({"error": "x", "retry_after": "45"}), 45)


if __name__ == "__main__":
    unittest.main()
