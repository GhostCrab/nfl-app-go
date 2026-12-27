package models

import "testing"

// liveGame is GB @ CHI in play, with CHI about to run 1st & 10 inside the 20.
func liveGame(change func(*Game)) *Game {
	g := &Game{Away: "GB", Home: "CHI", State: GameStateInPlay, Quarter: 2, Status: &GameStatus{
		DisplayClock: "5:00", Possession: "CHI", ShortDownDistanceText: "1st & 10", PossessionText: "GB 15", Down: 1, IsRedZone: true}}
	change(g)
	return g
}

func TestTheDownBesideALabel(t *testing.T) {
	for _, tc := range []struct {
		name    string
		change  func(*Game)
		down    string
		redZone bool
	}{
		{"no label", func(g *Game) {}, "CHI 1st & 10 at GB 15", true},
		{"outside the red zone", func(g *Game) { g.Status.IsRedZone = false }, "CHI 1st & 10 at GB 15", false},
		{"the label names the team with the ball", func(g *Game) { g.Status.Label = &PlayLabel{Kind: PlayInterception, Team: "CHI"} }, "1st & 10 at GB 15", true},
		{"the label names the other team", func(g *Game) { g.Status.Label = &PlayLabel{Kind: PlayMissedFieldGoal, Team: "GB"} }, "CHI 1st & 10 at GB 15", true},
		{"after a score", func(g *Game) { g.Status.Label = &PlayLabel{Kind: PlayFieldGoal, Team: "CHI"} }, "", false},
		{"after a score taken back", func(g *Game) { g.Status.Label = &PlayLabel{Kind: PlayTouchdown, WipedOut: true} }, "", false},
		{"the drive has scored, with no label", func(g *Game) { g.Status.DriveResult = "TD" }, "", false},
		{"ESPN names only a team", func(g *Game) { g.Status.ShortDownDistanceText, g.Status.PossessionText = "", "" }, "", false},
		{"nobody has the ball", func(g *Game) { g.Status.Possession = "" }, "", false},
		{"no live details", func(g *Game) { g.Status = nil }, "", false},
	} {
		g := liveGame(tc.change)
		if got := g.DownAndDistance(); got != tc.down {
			t.Errorf("%s: down %q; want %q", tc.name, got, tc.down)
		}
		if got := g.InRedZone(); got != tc.redZone {
			t.Errorf("%s: red zone %t; want %t", tc.name, got, tc.redZone)
		}
	}
}

func TestOnlyALiveGameHasALabel(t *testing.T) {
	for _, state := range []GameState{GameStateScheduled, GameStateInPlay, GameStateCompleted, GameStatePostponed, GameStateCancelled} {
		g := liveGame(func(g *Game) { g.State, g.Status.Label = state, &PlayLabel{Kind: PlaySafety, Team: "CHI"} })
		if got, want := g.PlayLabel() != nil, state == GameStateInPlay; got != want {
			t.Errorf("%s: has a label: %t; want %t", state, got, want)
		}
	}
}

func TestLabelText(t *testing.T) {
	for want, label := range map[string]PlayLabel{
		"Touchdown GB":          {Kind: PlayTouchdown, Team: "GB"},
		"Missed field goal HOU": {Kind: PlayMissedFieldGoal, Team: "HOU"},
		"Field goal wiped out":  {Kind: PlayFieldGoal, Team: "CHI", WipedOut: true},
		"Safety":                {Kind: PlaySafety}, // ESPN named no team
	} {
		if got := label.Text(); got != want {
			t.Errorf("%+v reads %q; want %q", label, got, want)
		}
	}
}

// Every way a drive ended in ESPN's 2026 play-by-play.
func TestWhatEndedADrive(t *testing.T) {
	for kind, results := range map[PlayKind][]DriveResult{
		PlayTouchdown:       {"TD", "INT TD", "FUMBLE TD", "FUMBLE RETURN TD", "PUNT TD", "BLOCKED PUNT TD", "BLOCKED FG TD"},
		PlayFieldGoal:       {"FG"},
		PlaySafety:          {"SF", "FUMBLE, SF"},
		PlayInterception:    {"INT"},
		PlayFumbleRecovery:  {"FUMBLE"},
		PlayMissedFieldGoal: {"MISSED FG", "BLOCKED FG", "BLOCKED FG, DOWNS"},
		"":                  {"", "PUNT", "DOWNS", "END OF GAME", "END OF HALF", "BLOCKED PUNT", "BLOCKED PUNT, DOWNS"},
	} {
		for _, result := range results {
			if got := result.Kind(); got != kind {
				t.Errorf("%q: %q; want %q", result, got, kind)
			}
		}
	}
}
