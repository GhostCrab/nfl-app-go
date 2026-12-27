package services

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"nfl-app-go/models"
)

// Unit tests for the Play Labels of plays the recorded games didn't have, on
// hand-built ESPN responses. Their types, teams and drive results are the ones
// ESPN gave such plays in its 2026 play-by-play. The recorded sequences are in
// play_labels_replay_test.go.

// response is one ESPN response about GB @ CHI.
type response struct {
	play       int    // ESPN's id for the last play
	kind, text string // its type and description
	points     int
	team       string // has the ball when the play ends
	start      string // had it when the play began, or kicked off
	result     string // of its drive
	score      string // "GB-CHI"; the one before when empty
	down       string // the down to play, as "CHI 1st & 10"; none when empty
}

var espnIDs = map[string]string{"GB": "9", "CHI": "3"}

func (r response) event() ESPNEvent {
	away, home, _ := strings.Cut(r.score, "-")
	competitor := func(side, abbr, score string) ESPNCompetitor {
		return ESPNCompetitor{HomeAway: side, Score: score, Team: ESPNTeam{ID: espnIDs[abbr], Abbreviation: abbr}}
	}
	situation := &ESPNSituation{LastPlay: ESPNLastPlay{ID: strconv.Itoa(r.play), Type: ESPNPlayType{Text: r.kind}, Text: r.text, ScoreValue: r.points,
		Team: ESPNPlayTeam{ID: espnIDs[r.team]}, Start: ESPNPlayStart{Team: ESPNPlayTeam{ID: espnIDs[r.start]}}, Drive: ESPNPlayDrive{Result: r.result}}}
	if r.play == 0 {
		situation.LastPlay = ESPNLastPlay{}
	}
	if team, down, ok := strings.Cut(r.down, " "); ok {
		situation.Possession, situation.ShortDownDistanceText, situation.PossessionText = espnIDs[team], down, "GB 40"
		situation.Down, _ = strconv.Atoi(down[:1])
	}
	return ESPNEvent{ID: "1", Date: "2026-12-25T18:00Z", Season: ESPNSeason{Year: 2026, Type: 2}, Week: ESPNWeek{Number: 16},
		Status:       ESPNStatus{Period: 2, DisplayClock: "5:00", Type: ESPNStatusType{Name: "STATUS_IN_PROGRESS", State: "in"}},
		Competitions: []ESPNCompetition{{Competitors: []ESPNCompetitor{competitor("home", "CHI", home), competitor("away", "GB", away)}, Situation: situation}}}
}

// labelsAfter is the label after each response, "-" for none.
func labelsAfter(responses []response) string {
	espn, stored, score := NewESPNService(), map[int]models.Game{}, "0-0"
	var labels []string
	for _, r := range responses {
		if r.score == "" {
			r.score = score
		}
		score = r.score
		games := espn.convertToGames([]ESPNEvent{r.event()})
		labelPlays(games, stored)
		stored[1] = games[0]
		text := "-"
		if label := games[0].PlayLabel(); label != nil {
			text = label.Text()
		}
		labels = append(labels, text)
	}
	return strings.Join(labels, ", ")
}

func TestEachPlayGetsItsLabel(t *testing.T) {
	// The responses most sequences share. GB has the ball before each play.
	rush := response{play: 10, kind: "Rush", team: "GB", start: "GB", down: "GB 2nd & 5"}
	kickoff := response{play: 90, kind: "Kickoff", team: "GB", start: "CHI", down: "GB 1st & 10"}
	chiRush := response{play: 91, kind: "Rush", team: "CHI", start: "CHI", down: "CHI 2nd & 7"}
	timeout := func(team, result, down string) response {
		return response{play: 50, kind: "Official Timeout", team: team, start: team, result: result, down: down}
	}
	scoredBy := func(points int, kind, result string) response { // CHI, from GB's play
		return response{play: 20, kind: kind, points: points, team: "CHI", start: "GB", result: result}
	}
	with := func(r response, change func(*response)) response { change(&r); return r }
	kick := response{play: 20, kind: "Field Goal Good", points: 3, team: "GB", start: "GB", score: "3-0"}
	nullified := response{play: 20, kind: "Penalty", text: "field goal is GOOD, NULLIFIED by Penalty.", team: "GB", start: "GB", score: "0-0", down: "GB 4th & 1"}
	kickoffTo := func(team string) response {
		return response{play: 90, kind: "Kickoff", team: team, start: "GB", down: team + " 1st & 10"}
	}

	for _, tc := range []struct {
		name      string
		responses []response
		want      string
	}{
		// The team that scored, when it wasn't the one with the ball
		{"interception return touchdown", []response{rush, scoredBy(6, "Interception Return Touchdown", ""), with(timeout("CHI", "INT TD", ""), func(r *response) { r.score = "0-7" }), kickoff},
			"-, Touchdown CHI, Touchdown CHI, -"},
		{"interception return touchdown never described", []response{rush, with(timeout("CHI", "INT TD", ""), func(r *response) { r.score = "0-6" }), kickoff},
			"-, Touchdown CHI, -"},
		{"sack, fumble and return for a touchdown", []response{rush, scoredBy(6, "Sack Opp Fumble Recovery", "FUMBLE TD")}, "-, Touchdown CHI"},
		{"fumble return touchdown", []response{rush, scoredBy(6, "Fumble Return Touchdown", "FUMBLE RETURN TD")}, "-, Touchdown CHI"},
		{"punt return touchdown", []response{rush, scoredBy(6, "Punt Return Touchdown", "PUNT TD")}, "-, Touchdown CHI"},
		{"blocked field goal returned for a touchdown", []response{rush, scoredBy(6, "Blocked Field Goal Touchdown", "BLOCKED FG TD")}, "-, Touchdown CHI"},
		{"kickoff return touchdown replaces the score before it", []response{rush,
			{play: 20, kind: "Rushing Touchdown", points: 6, team: "GB", start: "GB", result: "TD", score: "6-0"},
			{play: 30, kind: "Kickoff Return Touchdown", points: 6, team: "CHI", start: "GB", result: "TD", score: "7-6"},
			with(timeout("CHI", "TD", "CHI 1st & 10"), func(r *response) { r.score = "7-7" }), kickoff},
			"-, Touchdown GB, Touchdown CHI, Touchdown CHI, -"},
		{"safety", []response{rush, scoredBy(2, "Safety", "SF"), with(timeout("CHI", "SF", ""), func(r *response) { r.score = "0-2" }), kickoff},
			"-, Safety CHI, Safety CHI, -"},
		{"safety never described", []response{rush, with(timeout("GB", "FUMBLE, SF", ""), func(r *response) { r.score = "0-2" })}, "-, Safety CHI"},
		{"a two-point return by the defence is part of the touchdown", []response{rush,
			{play: 20, kind: "Passing Touchdown", points: 6, team: "GB", start: "GB", result: "TD", score: "6-0"},
			{play: -5, kind: "Defensive 2pt Conversion", points: 2, team: "CHI", start: "GB", result: "TD", score: "6-2"}},
			"-, Touchdown GB, Touchdown GB"},

		// Turnovers
		{"sack and lost fumble", []response{rush, scoredBy(0, "Sack Opp Fumble Recovery", ""), timeout("CHI", "FUMBLE", "CHI 1st & 10"), chiRush},
			"-, Fumble recovery CHI, Fumble recovery CHI, -"},
		{"muffed punt: the kicking team gains the ball", []response{rush, {play: 20, kind: "Muffed Punt Recovery (Opponent)", team: "GB", start: "GB", result: "PUNT", down: "GB 1st & 10"}},
			"-, Fumble recovery GB"},
		{"fumbled kickoff, which ESPN types as a kickoff", []response{{play: 20, kind: "Kickoff", team: "CHI", start: "CHI", result: "FUMBLE", down: "CHI 1st & 10"}}, "Fumble recovery CHI"},
		{"onside kick recovered by the kicking team", []response{{play: 20, kind: "Kickoff", team: "CHI", start: "CHI", down: "CHI 1st & 10"}}, "-"},
		{"interception the defence then fumbled and kept", []response{rush, scoredBy(0, "Fumble Recovery (Own)", "INT")}, "-, Interception CHI"},
		{"fumble the offence kept", []response{{play: 20, kind: "Fumble Recovery (Own)", team: "GB", start: "GB", down: "GB 3rd & 9"}}, "-"},
		{"turnover on downs", []response{rush, {play: 20, kind: "Rush", team: "CHI", start: "GB", result: "DOWNS", down: "CHI 1st & 10"}}, "-, -"},
		{"interception never described", []response{rush, timeout("CHI", "INT", "CHI 1st & 10"), chiRush}, "-, Interception CHI, -"},
		{"interception before halftime", []response{rush, scoredBy(0, "Pass Interception Return", "INT"), {play: 40, kind: "End of Half", team: "GB", start: "GB", result: "INT"}}, "-, Interception CHI, Interception CHI"},

		// Missed field goals: the team that kicked
		{"blocked field goal", []response{rush, scoredBy(0, "Blocked Field Goal", "BLOCKED FG, DOWNS")}, "-, Missed field goal GB"},
		{"missed field goal never described", []response{rush, timeout("CHI", "MISSED FG", "CHI 1st & 10")}, "-, Missed field goal GB"},
		{"missed field goal by the home team never described", []response{chiRush, timeout("GB", "MISSED FG", "GB 1st & 10")}, "-, Missed field goal CHI"},

		// Scores taken back
		{"touchdown reversed after a review", []response{rush,
			{play: 20, kind: "Rushing Touchdown", points: 6, team: "GB", start: "GB", result: "TD", score: "6-0"},
			{play: 20, kind: "Rush", text: "J.Jacobs right tackle for 1 yard, TOUCHDOWN. The Replay Official reviewed the runner broke the plane ruling, and the play was REVERSED.", team: "GB", start: "GB", score: "0-0", down: "GB 2nd & Goal"},
			{play: 20, kind: "Rush", text: "J.Jacobs right tackle to CHI 1 for no gain.", team: "GB", start: "GB", down: "GB 2nd & Goal"},
			{play: 30, kind: "Timeout", team: "GB", start: "GB", down: "GB 2nd & Goal"},
			with(rush, func(r *response) { r.play = 31 })},
			"-, Touchdown GB, Touchdown wiped out, Touchdown wiped out, Touchdown wiped out, -"},
		{"a touchdown ESPN never described, nullified", []response{rush, with(rush, func(r *response) { r.result, r.score = "TD", "6-0" }),
			{play: 20, kind: "Penalty", text: "TOUCHDOWN NULLIFIED by Penalty.", team: "GB", start: "GB", score: "0-0", down: "GB 2nd & 15"}},
			"-, Touchdown GB, Touchdown wiped out"},
		{"touchdown nullified before our page showed it", []response{rush, {play: 20, kind: "Penalty", text: "J.Love for 7 yards, TOUCHDOWN NULLIFIED by Penalty.", team: "GB", start: "GB", down: "GB 2nd & 15"}},
			"-, -"},
		{"touchdown confirmed by a review", []response{rush,
			{play: 20, kind: "Pass Reception", team: "GB", start: "GB", down: "GB 1st & Goal"},
			{play: 20, kind: "Passing Touchdown", text: "New York challenged the short of the goal line ruling, and the play was REVERSED. TOUCHDOWN.", points: 6, team: "GB", start: "GB", score: "6-0"}},
			"-, -, Touchdown GB"},
		{"a score that leaves without a reason", []response{rush,
			{play: 20, kind: "Field Goal Good", points: 3, team: "GB", start: "GB", score: "3-0"},
			{play: 30, kind: "Timeout", team: "GB", start: "GB", score: "0-0"}},
			"-, Field goal GB, -"},
		{"a touchdown whose try was reversed", []response{rush,
			{play: 20, kind: "Rushing Touchdown", points: 6, team: "GB", start: "GB", result: "TD", score: "8-0"},
			{play: 20, kind: "Rushing Touchdown", text: "TOUCHDOWN. TWO-POINT CONVERSION ATTEMPT. ATTEMPT SUCCEEDS. The play was REVERSED. ATTEMPT FAILS.", points: 6, team: "GB", start: "GB", result: "TD", score: "6-0"}},
			"-, Touchdown GB, Touchdown GB"},
		{"an extra point taken back is not the touchdown", []response{rush,
			{play: 20, kind: "Rushing Touchdown", points: 6, team: "GB", start: "GB", result: "TD", score: "7-0"},
			{play: 21, kind: "Penalty", text: "Extra point is GOOD, NULLIFIED by Penalty.", team: "GB", start: "GB", result: "TD", score: "6-0"}},
			"-, Touchdown GB, Touchdown GB"},
		{"a kickoff ruling reversed is not the touchdown", []response{rush,
			{play: 20, kind: "Rushing Touchdown", points: 6, team: "GB", start: "GB", result: "TD", score: "7-0"},
			with(kickoff, func(r *response) { r.text = "The ruling was down by contact, and the play was REVERSED." })},
			"-, Touchdown GB, -"},

		{"a wiped-out field goal that stands after all", []response{rush, kick, nullified, kick}, "-, Field goal GB, Field goal wiped out, Field goal GB"},
		{"a wiped-out field goal through a timeout", []response{rush, kick, nullified, timeout("GB", "", "GB 4th & 1")}, "-, Field goal GB, Field goal wiped out, Field goal wiped out"},
		{"a timeout once ESPN clears a wiped-out field goal's result", []response{rush, kick, with(nullified, func(r *response) { r.result = "FG" }), timeout("GB", "", "GB 4th & 1")},
			"-, Field goal GB, Field goal wiped out, Field goal wiped out"},
		{"a field goal ESPN changes to a penalty without saying why", []response{rush, kick, with(nullified, func(r *response) { r.text = "PENALTY on CHI, Defensive Offside." })},
			"-, Field goal GB, -"},
		{"the kick after a wiped-out field goal misses, never described", []response{rush, kick, nullified, timeout("CHI", "MISSED FG", "CHI 1st & 10")},
			"-, Field goal GB, Field goal wiped out, Missed field goal GB"},
		{"the kick after a wiped-out field goal is good, never described", []response{rush, kick, nullified, with(timeout("GB", "FG", ""), func(r *response) { r.score = "3-0" })},
			"-, Field goal GB, Field goal wiped out, Field goal GB"},

		// ESPN's corrections and gaps
		{"a play whose last team ESPN doesn't name", []response{{play: 20, kind: "Rush", start: "GB", result: "INT"}}, "-"},
		{"a timeout with a made-up down before the drive's result", []response{rush, kick, timeout("GB", "", "GB 1st & 10"), timeout("GB", "FG", "")},
			"-, Field goal GB, Field goal GB, Field goal GB"},
		{"a penalty with a made-up down after a score", []response{rush, kick, {play: 21, kind: "Penalty", team: "GB", start: "GB", down: "GB 1st & 10"}, timeout("GB", "FG", ""), kickoffTo("CHI")},
			"-, Field goal GB, Field goal GB, Field goal GB, -"},
		{"interception overturned into a catch", []response{rush, scoredBy(0, "Pass Interception Return", "INT"), {play: 20, kind: "Pass Reception", team: "GB", start: "GB", down: "GB 1st & 10"}},
			"-, Interception CHI, -"},
		{"a penalty between a touchdown and its kickoff", []response{rush,
			{play: 20, kind: "Rushing Touchdown", points: 6, team: "GB", start: "GB", score: "6-0"},
			{play: 21, kind: "Penalty", text: "PENALTY on CHI, Offside, enforced between downs.", team: "GB", start: "GB"}, kickoff},
			"-, Touchdown GB, Touchdown GB, -"},
		{"a penalty on the first play after a turnover", []response{rush, scoredBy(0, "Pass Interception Return", ""), {play: 21, kind: "Penalty", team: "CHI", start: "CHI", down: "CHI 1st & 15"}},
			"-, Interception CHI, -"},
		{"points that come with the play before them", []response{rush, with(rush, func(r *response) { r.play, r.score = 11, "3-0" }), timeout("GB", "FG", "")},
			"-, -, Field goal GB"},
		{"points from before the latest play don't count", []response{rush, with(rush, func(r *response) { r.play, r.score = 11, "7-0" }), with(rush, func(r *response) { r.play = 12 }),
			with(timeout("GB", "SF", ""), func(r *response) { r.score = "7-2" })},
			"-, -, -, Safety CHI"},
		{"points first, the result later, never a description", []response{rush, with(rush, func(r *response) { r.score = "3-0" }), timeout("GB", "", ""), timeout("GB", "FG", "")},
			"-, -, -, Field goal GB"},
		{"points that dip and return mid-drive", []response{with(rush, func(r *response) { r.score = "7-3" }), with(rush, func(r *response) { r.score = "4-3" }), with(rush, func(r *response) { r.score = "7-3" })},
			"-, -, -"},
		{"a response with no last play", []response{rush, scoredBy(0, "Pass Interception Return", "INT"), {down: "CHI 1st & 10"}, chiRush}, "-, Interception CHI, Interception CHI, -"},

		// Missed updates. A label holds until ESPN reports something else.
		{"a play ESPN never reported", []response{rush, scoredBy(0, "Pass Interception Return", ""), timeout("CHI", "", "CHI 3rd & 5"), chiRush}, "-, Interception CHI, Interception CHI, -"},
		{"an interception fumbled back, before the drive's result", []response{rush, {play: 20, kind: "Fumble Recovery (Opponent)", team: "GB", start: "GB"}, timeout("GB", "INT", "GB 1st & 10")},
			"-, Fumble recovery GB, Fumble recovery GB"},
		{"kickoff missed after a touchdown", []response{rush,
			{play: 20, kind: "Rushing Touchdown", points: 6, team: "GB", start: "GB", result: "TD", score: "7-0"},
			timeout("CHI", "", "CHI 3rd & 5")},
			"-, Touchdown GB, -"},
		{"a turnover and then plays missed", []response{rush, scoredBy(0, "Pass Interception Return", "INT"), timeout("CHI", "", "CHI 3rd & 5")}, "-, Interception CHI, -"},
		{"a turnover and then a first down missed", []response{rush, scoredBy(0, "Pass Interception Return", "INT"), timeout("CHI", "", "CHI 1st & 10")}, "-, Interception CHI, -"},
		{"a turnover and then another never described", []response{rush, scoredBy(0, "Pass Interception Return", "INT"), timeout("GB", "FUMBLE", "GB 1st & 10")}, "-, Interception CHI, Fumble recovery GB"},
		{"a missed field goal and then a turnover never described", []response{rush, scoredBy(0, "Field Goal Missed", "MISSED FG"), timeout("GB", "INT", "GB 1st & 10")}, "-, Missed field goal GB, Interception GB"},
		{"a turnover and then a score whose points lag", []response{rush, scoredBy(0, "Pass Interception Return", "INT"), timeout("CHI", "TD", "")}, "-, Interception CHI, -"},
		{"a score and then a turnover never described", []response{rush, kick, timeout("GB", "INT", "GB 1st & 10")}, "-, Field goal GB, Interception GB"},
		{"both teams scored during an outage", []response{rush, with(timeout("CHI", "TD", ""), func(r *response) { r.score = "7-7" })}, "-, Touchdown CHI"},
		{"a result with nobody on the ball", []response{rush, timeout("GB", "INT", "")}, "-, -"},
		{"a turnover and then a whole drive missed", []response{rush, scoredBy(0, "Pass Interception Return", "INT"), with(timeout("CHI", "FG", ""), func(r *response) { r.score = "0-3" })},
			"-, Interception CHI, Field goal CHI"},
		{"one score missed after another", []response{rush,
			{play: 20, kind: "Rushing Touchdown", points: 6, team: "GB", start: "GB", result: "TD", score: "7-0"},
			{play: 70, kind: "Rush", team: "CHI", start: "CHI", down: "CHI 4th & 5"},
			with(timeout("CHI", "FG", ""), func(r *response) { r.score = "7-3" })},
			"-, Touchdown GB, -, Field goal CHI"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := labelsAfter(tc.responses); got != tc.want {
				t.Errorf("labels\n got %s\nwant %s", got, tc.want)
			}
		})
	}
}

// A try, a timeout or the end of a quarter is not the next play, whatever the try.
func TestALabelOutlastsWhateverIsNotAPlay(t *testing.T) {
	for _, kind := range []string{"Timeout", "Official Timeout", "Two-minute warning", "End Period", "End of Half", "End of Regulation", "Coin Toss",
		"Extra Point Good", "Extra Point Missed", "Blocked PAT", "Two Point Pass", "Two Point Rush", "Defensive 2pt Conversion"} {
		got := labelsAfter([]response{{play: 20, kind: "Passing Touchdown", points: 6, team: "GB", start: "GB", score: "6-0"}, {play: 21, kind: kind, team: "GB", start: "GB"}})
		if want := "Touchdown GB, Touchdown GB"; got != want {
			t.Errorf("%s: labels %s; want %s", kind, got, want)
		}
	}
}

func TestTheQuarterThatJustEnded(t *testing.T) {
	for _, tc := range []struct {
		period      int
		clock, last string
		want        string
	}{
		{1, "0:00", "End Period", "End of Q1"},
		{1, "0:00", "Rush", "End of Q1"},
		{2, "15:00", "End Period", "End of Q1"},
		{2, "15:00", "Rush", ""}, // the first play of the quarter has been run
		{3, "0:04", "End Period", "End of Q3"},
		{4, "15:00", "End Period", "End of Q3"},
		{4, "0:00", "End Period", "End of Q4"},
		{4, "14:22", "End Period", ""}, // the clock moved before the last play did
		{5, "10:00", "End Period", "End of Q4"},
		{5, "10:00", "End of Regulation", "End of Q4"},
		{2, "0:00", "End of Half", ""}, // halftime
		{3, "15:00", "End of Half", ""},
		{1, "15:00", "Coin Toss", ""},
		{3, "10:00", "Rush", ""},
	} {
		event := response{play: 1, kind: tc.last, score: "0-0"}.event()
		event.Status.Period, event.Status.DisplayClock = tc.period, tc.clock
		game := NewESPNService().convertToGames([]ESPNEvent{event})[0]
		if got := game.QuarterBreak(); got != tc.want {
			t.Errorf("Q%d %s after %s: %q; want %q", tc.period, tc.clock, tc.last, got, tc.want)
		}
	}
}

// Every label in the four recorded games, start to finish: four_games_labels.txt
// lists when each game's label changed (UTC), "-" for none. The app often reads a
// response more than once, which changes nothing.
func TestALabelForEachPlayOfFourWholeGames(t *testing.T) {
	folder := filepath.Join("testdata", "espn", "live")
	file, err := os.Open(filepath.Join(folder, "four_games.jsonl.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	unzipped, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	espn, stored, shown := NewESPNService(), map[int]models.Game{}, map[int]string{}
	var changes []string
	for lines := bufio.NewScanner(unzipped); lines.Scan(); {
		var response struct {
			At    string
			Event ESPNEvent
		}
		if err := json.Unmarshal(lines.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		for reading := range 3 {
			game := espn.convertToGames([]ESPNEvent{response.Event})
			labelPlays(game, stored)
			stored[game[0].ID] = game[0]
			text := "-"
			if label := game[0].PlayLabel(); label != nil {
				text = label.Text()
			}
			if before, seen := shown[game[0].ID]; text == before || !seen && text == "-" {
				continue
			}
			if reading > 0 {
				t.Errorf("%s: reading a response again changed the label to %s", response.At, text)
			}
			shown[game[0].ID] = text
			changes = append(changes, fmt.Sprintf("%s @ %s %s %s", game[0].Away, game[0].Home, response.At, text))
		}
	}
	golden, err := os.ReadFile(filepath.Join(folder, "four_games_labels.txt"))
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(golden), "\r", "")), "\n")
	for i := range max(len(changes), len(want)) {
		got, expected := "nothing more", "nothing more"
		if i < len(changes) {
			got = changes[i]
		}
		if i < len(want) {
			expected = want[i]
		}
		if got != expected {
			t.Fatalf("change %d: got %s; want %s", i+1, got, expected)
		}
	}
}
