"""Runs the analysis over a made-up recording: a touchdown whose extra point
comes later, a field goal taken back by a penalty, then the final.

    python scripts/live_recorder/analyze_live_test.py
"""
import os
import tempfile
import unittest
from datetime import datetime, timedelta, timezone
from types import SimpleNamespace

import analyze_live as al
import record_live as rl

GAME = "900001"
START = datetime(2026, 12, 24, 20, 0, 0, tzinfo=timezone.utc)
MEMBER = "Pat Example"


def at(seconds):
    return rl.stamp(START + timedelta(seconds=seconds))


def event(score=(0, 0), clock="15:00", state="in", ball="1st & 10 at HOM 40", red=False, play=("10", "Rush", "run", 0), name="STATUS_IN_PROGRESS", result=None):
    situation = {"isRedZone": red, "lastPlay": {"id": play[0], "type": {"text": play[1]}, "text": play[2], "scoreValue": play[3], "drive": {"result": result}}}
    if ball:
        situation.update(possession="1", downDistanceText=ball)
    competition = {"id": GAME, "competitors": [{"id": "2", "homeAway": "home", "score": str(score[1]), "team": {"id": "2", "abbreviation": "HOM"}},
                                               {"id": "1", "homeAway": "away", "score": str(score[0]), "team": {"id": "1", "abbreviation": "AWY"}}]}
    if state == "in":
        competition["situation"] = situation
    return {"id": GAME, "shortName": "AWY @ HOM", "competitions": [competition],
            "status": {"type": {"state": state, "name": name}, "period": 1, "displayClock": clock}}


def play(play_id, kind, text, score, began, **more):
    return {"id": play_id, "sequenceNumber": play_id, "type": {"text": kind}, "text": text, "awayScore": score[0], "homeScore": score[1],
            "period": {"number": 1}, "clock": {"displayValue": "9:49"}, "wallclock": at(began), **more}


def row(score, clock, ball="", red=False):
    return (f'<div id="game-{GAME}"><span id="away-score-{GAME}-2026-16">{score[0]}</span><span id="home-score-{GAME}-2026-16">{score[1]}</span>'
            f'<span class="x" id="game-time-{GAME}"> Q1 {clock} </span>' + (f'<span class="x" id="possession-{GAME}">{ball}</span>' if ball else "") + ("<b>RED ZONE</b>" if red else "") + "</div>")


BALL = "AWY 1st & 10 at HOM 40"


def write_polls(log, answers):
    """Each answer when it came, and an unchanged one every 20 s in between."""
    for t in sorted({*answers, *range(0, 1501, 20)}):
        log.write({"at": at(t), "ms": 100, **({"body": answers[t]} if t in answers else {"same": True})})


def write_recording(folder):
    board = rl.Log(os.path.join(folder, "scoreboard"))
    kick = ("30", "Field Goal Good", "kick is GOOD", 3)
    write_polls(board, {t: {"events": [{"id": "1"}, answer]} for t, answer in {
        0: event(state="pre", name="STATUS_SCHEDULED"), 4: event(), 8: event(),
        150: event((6, 0), "9:49", ball=None, red=True, play=("20", "Passing Touchdown", "TOUCHDOWN", 6)),
        170: event((7, 0), "9:49", ball=None, red=True, play=("20", "Passing Touchdown", "TOUCHDOWN. Kick GOOD", 6), result="TD"),
        200: event((7, 0), "9:40", result="TD"),
        420: event((7, 3), "8:00", ball=None, red=True, play=kick),
        480: event((7, 0), "8:00", play=("30", "Penalty", "kick is GOOD, NULLIFIED", 0)),
        600: event(name="STATUS_FINAL", state="post", score=(7, 0), clock="0:00")}.items()})
    board.write({"at": at(1510), "error": "URLError: timed out"})

    run = play("10", "Rush", "run", (0, 0), 5)
    score = play("20", "Passing Touchdown", "TOUCHDOWN", (6, 0), 100, scoringPlay=True)
    whole = {**score, "text": "TOUCHDOWN. Kick GOOD", "awayScore": 7}
    good = play("30", "Field Goal Good", "kick is GOOD", (7, 3), 400, scoringPlay=True)
    wiped = play("30", "Penalty", "kick is GOOD, NULLIFIED", (7, 0), 400)
    one, two = {"id": "d1", "plays": [run, score]}, {"id": "d2", "plays": [good]}
    detail = rl.Log(os.path.join(folder, f"detail-{GAME}"))
    header = lambda away, home, state="in": {"competitions": [{"status": {"type": {"state": state}}, "competitors": [{"homeAway": "away", "score": away}, {"homeAway": "home", "score": home}]}]}
    write_polls(detail, {
        0: {"header": header(None, None, "pre")},
        12: {"header": header("0", "0"), "drives": {"current": {"id": "d1", "plays": [run]}}},
        160: {"header": header("6", "0"), "drives": {"current": one}},
        180: {"header": header("7", "0"), "drives": {"previous": [{"id": "d1", "plays": [run, whole]}]}},
        430: {"header": header("7", "3"), "drives": {"previous": [{"id": "d1", "plays": [run, whole]}], "current": two}},
        490: {"header": header("7", "0"), "drives": {"previous": [{"id": "d1", "plays": [run, whole]}], "current": {"id": "d2", "plays": [wiped]}}},
        1500: {"header": header("7", "0", "post"), "drives": {"previous": [{"id": "d1", "plays": [run, whole]}, {"id": "d2", "plays": [wiped]}]}},
    })

    page = rl.Log(os.path.join(folder, "dashboard"))
    page.write({"at": at(0), "kind": "page", "html": MEMBER})
    for t, data in ((5, row((0, 0), "15:00", BALL)), (153, row((6, 0), "9:49", red=True)), (171, row((7, 0), "9:49", red=True)),
                    (203, row((7, 0), "9:40", BALL)), (300, row((7, 0), "8:30", BALL, red=True)), (360, row((7, 0), "8:10", "AWY", red=True)), (421, row((7, 3), "8:00", red=True)), (481, row((7, 0), "8:00", BALL))):
        page.write({"at": at(t), "kind": "event", "event": "game-state-update", "data": data})
        page.write({"at": at(t), "kind": "event", "event": "pick-item-updated", "data": f'<div id="game-{GAME}">{MEMBER}</div>'})


class AnalysisTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.TemporaryDirectory()
        cls.addClassCleanup(cls.tmp.cleanup)
        cls.dir, cls.work = os.path.join(cls.tmp.name, "recordings"), os.path.join(cls.tmp.name, "work")
        write_recording(cls.dir)
        cls.data = al.load(cls.dir, cls.work)
        cls.overview = al.overview(cls.data)

    def test_it_says_whether_the_game_was_recorded_whole(self):
        self.assertIn("| AWY @ HOM (900001) | 0 min before | 15 min after | 3 | 20s at", self.overview)
        self.assertIn(" answers, 1 errors", self.overview)
        self.assertIn("lost: never", self.overview)

    def test_delays_count_from_the_play(self):
        # Began at 100. Game feed 160, scoreboard 150 then settled at 170, our page 153.
        self.assertIn("| Touchdown | 1 | 60 / 60 | 50 / 50 | 0 | 50 / 50 | 70 / 70 | 53 / 53 |", self.overview)

    def test_buckets_say_who_shows_it_by_then(self):
        self.assertIn("| Touchdown | game feed has the play | 0 of 1 | 0 of 1 | 1 of 1 | 1 of 1 | 1 of 1 |", self.overview)
        self.assertIn("| Touchdown | scoreboard names the drive's result | 0 of 1 | 0 of 1 | 0 of 1 | 1 of 1 | 1 of 1 |", self.overview)
        self.assertIn("| Touchdown | our page shows a down | 1 of 1 | 1 of 1 | 0 of 1 | 1 of 1 | 1 of 1 |", self.overview)

    def test_a_touchdown_and_its_kick_are_two_steps(self):
        self.assertIn("- AWY @ HOM Q1 9:49 Passing Touchdown: 0-0 > 6-0 > 7-0, 20 s apart", self.overview)

    def test_a_score_dropped_and_restored_is_not_steps(self):
        views = [(START + timedelta(seconds=t), {"score": s}) for t, s in ((0, "7-7"), (27, "10-7"), (131, "7-7"), (139, "10-7"))]
        kick = SimpleNamespace(before="7-7", when="Q2 0:00", type="Field Goal Good", board_moved=27, board_settled=27, since=lambda t: (t - START).total_seconds())
        self.assertIn("None did.", al.steps([SimpleNamespace(name="x", views=views, scoring=lambda: [kick])]))

    def test_a_kick_long_after_its_touchdown_is_still_a_step(self):
        views = [(START + timedelta(seconds=t), {"score": s}) for t, s in ((0, "0-0"), (52, "0-6"), (188, "0-7"))]
        td = SimpleNamespace(before="0-0", when="Q1 3:27", type="Passing Touchdown", board_moved=52, board_settled=188, since=lambda t: (t - START).total_seconds())
        self.assertIn("- x Q1 3:27 Passing Touchdown: 0-0 > 0-6 > 0-7, 136 s apart", al.steps([SimpleNamespace(name="x", views=views, scoring=lambda: [td])]))

    def test_the_last_drives_result_is_not_this_plays(self):
        results = {p.id: p.result for p in al.Game(self.data, GAME).timed}
        self.assertEqual((results["20"], results["30"]), (70, None))

    def test_a_score_taken_back_is_an_oddity_on_every_feed(self):
        for feed in ("scoreboard", "game feed", "our page"):
            self.assertRegex(self.overview, rf"- {feed} score went down at Thu 12:0\d:\d\d: 7-3 to 7-0")
        self.assertIn("Field Goal Good 7-3 became Penalty 7-0", self.overview)
        self.assertIn("1 touchdowns given their extra point, 0 reworded, 1 retyped", self.overview)

    def test_red_zone_with_no_down_is_counted(self):
        # From 153 to 203 and from 300 to 481. From 300 to 360 it had a down, which is right; then only a team.
        self.assertIn("our page said RED ZONE for 4 min, 3 of them with no down to play", self.overview)

    def test_a_gap_that_spans_the_final_counts_whole(self):
        polls = al.Polls()
        polls.good = [START + timedelta(seconds=t) for t in (0, 4, 400, 1300)]
        self.assertEqual(polls.gap(START, START + timedelta(seconds=1000)), (900, START + timedelta(seconds=400)))

    def test_plays_first_seen_after_an_outage_are_not_timed(self):
        with tempfile.TemporaryDirectory() as tmp:
            write_recording(tmp)
            log = rl.Log(os.path.join(tmp, f"detail-{GAME}"))
            late = play("40", "Rush", "during the outage", (7, 0), 1600)
            log.write({"at": at(2100), "body": {"drives": {"current": {"id": "d3", "plays": [late]}}}})
            game = al.Game(al.load(tmp, os.path.join(self.tmp.name, "outage")), GAME)
            self.assertIn("40", [p.id for p in game.plays])
            self.assertNotIn("40", [p.id for p in game.timed])

    def test_plays_lists_turnovers_misses_and_removals(self):
        with tempfile.TemporaryDirectory() as tmp:
            write_recording(tmp)
            log = rl.Log(os.path.join(tmp, f"detail-{GAME}"))
            pick, miss = play("40", "Pass Interception Return", "INTERCEPTED", (7, 0), 1510), play("50", "Field Goal Missed", "No Good", (7, 0), 1515)
            earlier = [{"id": "d1", "plays": [play("20", "Passing Touchdown", "TOUCHDOWN. Kick GOOD", (7, 0), 100)]}]
            log.write({"at": at(1520), "body": {"drives": {"previous": earlier, "current": {"id": "d3", "plays": [pick, miss]}}}})
            log.write({"at": at(1530), "body": {"drives": {"previous": earlier, "current": {"id": "d3", "plays": [pick]}}}})
            text = al.plays(al.load(tmp, os.path.join(self.tmp.name, "turnover")), GAME)
            self.assertIn("Pass Interception Return, 7-0 to 7-0: 10 / - / - / -. INTERCEPTED", text)
            self.assertIn("Field Goal Missed, 7-0 to 7-0: 5 / - / - / -. No Good", text)
            self.assertRegex(text, r"`50` .*: removed for good. No Good")

    def test_our_page_far_behind_never_showed_it(self):
        views = [(START, {"score": "3-0", "period": 1, "clock": "9:58", "status": "STATUS_IN_PROGRESS"})]
        page = [(START + timedelta(seconds=121), {"score": "3-0", "clock": "Q1 9:58"})]
        self.assertEqual(al.page_lag(SimpleNamespace(views=views, page=page)), ([], 1))

    def test_a_game_with_no_answers_does_not_spoil_the_overview(self):
        with tempfile.TemporaryDirectory() as tmp:
            write_recording(tmp)
            rl.Log(os.path.join(tmp, "detail-900002")).write({"at": at(0), "error": "URLError: timed out"})
            text = al.overview(al.load(tmp, os.path.join(self.tmp.name, "spoiled")))
            self.assertIn("(900002) is left out", text)
            self.assertIn("## Oddities", text)

    def test_a_missing_score_is_not_a_fall(self):
        self.assertEqual(al.fell([(START, "7-0"), (START, "None-None"), (START, "7-0")]), [])

    def test_our_pages_lag_reads_overtime(self):
        views = [(START, {"score": "3-3", "period": 5, "clock": "9:58", "status": "STATUS_IN_PROGRESS"})]
        page = [(START + timedelta(seconds=2), {"score": "3-3", "clock": "OT 9:58"})]
        self.assertEqual(al.page_lag(SimpleNamespace(views=views, page=page)), ([2], 0))

    def test_our_pages_lag_counts_halftime_and_being_ahead(self):
        view = lambda score, clock: {"score": score, "period": 2, "clock": clock, "status": "STATUS_IN_PROGRESS"}
        views = [(START + timedelta(seconds=t), v) for t, v in ((0, view("0-0", "0:09")), (60, view("0-0", "0:02")), (90, view("0-3", "0:00")), (200, view("0-6", "0:00")))]
        page = [(START + timedelta(seconds=t), {"score": s, "clock": c}) for t, s, c in ((4, "0-0", "Q2 0:09"), (45, "0-0", "Q2 0:02"), (97, "0-3", "Q2 Halftime"))]
        self.assertEqual(al.page_lag(SimpleNamespace(views=views, page=page)), ([4, 0, 7], 1))

    def test_pregame_scores_are_not_a_disagreement(self):
        # 150-160, 170-180, 420-430 and 480-490.
        self.assertIn("the two feeds' scores differed 4 times, 10 / 10 s", self.overview)

    def test_a_drive_ending_does_not_remove_its_plays(self):
        self.assertEqual([known["gone"] for known in self.data["detail"][GAME]["plays"].values()], [[], [], []])

    def test_the_census_counts_filled_and_changed(self):
        rows = {r[0]: r for r in al.census([al.Game(self.data, GAME)], "scoreboard")}
        name, filled, after_score, changed, lift, examples = rows["competitions[].situation.downDistanceText"]
        self.assertEqual((round(filled), changed), (50, 4))  # seen in 3 of the 6 different live answers
        self.assertLess(after_score, 100)
        # One score in 596 s of play: 180 s count as just after it, and 2 of the 4 changes fall there.
        self.assertAlmostEqual(lift, (2 / 180) / (2 / 416), places=2)
        self.assertEqual(examples, ["1st & 10 at HOM 40"])

    def test_a_moment_shows_every_feed_in_order(self):
        text = al.moment(self.data, GAME, START + timedelta(seconds=100), 10, 90)
        order = ["+50s scoreboard `competitions.[900001].competitors.[1].score`: 0 > 6", "+53s our page: 6 0 Q1 9:49 RED ZONE",
                 "+60s game feed play 20 appeared: Passing Touchdown, 6-0", "+80s game feed play 20 edited"]
        self.assertEqual(sorted(order, key=text.index), order)
        self.assertNotIn("lastPlay.id", text)
        self.assertIn("lastPlay.id", al.moment(self.data, GAME, START + timedelta(seconds=100), 10, 90, True))

    def test_raw_gives_the_answer_in_force(self):
        self.assertIn('"score": "6"', al.raw(self.dir, GAME, "scoreboard", START + timedelta(seconds=165)))
        self.assertIn('"text": "TOUCHDOWN"', al.raw(self.dir, GAME, "detail", START + timedelta(seconds=165)))

    def test_no_member_is_named_anywhere(self):
        everything = self.overview + al.plays(self.data, GAME) + al.moment(self.data, GAME, START, 0, 9999, True)
        self.assertNotIn(MEMBER, everything)
        for name in os.listdir(self.work):
            with open(os.path.join(self.work, name), "rb") as f:
                self.assertNotIn(MEMBER.encode(), f.read())

    def test_the_reduced_form_is_kept_until_a_recording_changes(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder, work = os.path.join(tmp, "r"), os.path.join(tmp, "w")
            write_recording(folder)
            al.load(folder, work)
            al.load(folder, work)
            self.assertEqual(len(os.listdir(work)), 1)
            rl.Log(os.path.join(folder, "scoreboard")).write({"at": at(2000), "same": True})
            al.load(folder, work)
            self.assertEqual(len(os.listdir(work)), 2)


class DifferencesTest(unittest.TestCase):
    def test_an_item_added_in_front_changes_only_itself(self):
        old = {"news": [{"id": 1, "t": "a"}, {"id": 2, "t": "b"}]}
        new = {"news": [{"id": 3, "t": "c"}, {"id": 1, "t": "a"}, {"id": 2, "t": "B"}]}
        self.assertEqual(list(al.differences(old, new)), [(("news", "[2]", "t"), "b", "B"), (("news", "[3]"), None, {"id": 3, "t": "c"})])

    def test_patterns_drop_ids(self):
        self.assertEqual(al.pattern(("drives", "[12]", "plays", "[34]", "text")), "drives[].plays[].text")


if __name__ == "__main__":
    unittest.main()
