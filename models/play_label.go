package models

import (
	"fmt"
	"strings"
)

// PlayKind is what a Play Label says happened.
type PlayKind string

const (
	PlayTouchdown       PlayKind = "Touchdown"
	PlayFieldGoal       PlayKind = "Field goal"
	PlaySafety          PlayKind = "Safety"
	PlayInterception    PlayKind = "Interception"
	PlayFumbleRecovery  PlayKind = "Fumble recovery"
	PlayMissedFieldGoal PlayKind = "Missed field goal"
)

// Points is what the play itself puts on the scoreboard, before any try after a
// touchdown. It is 0 for a turnover or a miss.
func (k PlayKind) Points() int {
	switch k {
	case PlayTouchdown:
		return 6
	case PlayFieldGoal:
		return 3
	case PlaySafety:
		return 2
	}
	return 0
}

// PlayLabel is a live game's Play Label (GLOSSARY.md).
type PlayLabel struct {
	Kind     PlayKind `bson:"kind"`
	Team     string   `bson:"team,omitempty"`     // scored, gained the ball or missed the kick
	WipedOut bool     `bson:"wipedOut,omitempty"` // the score was taken back
	PlayID   string   `bson:"playId,omitempty"`   // ESPN's play, or "" when it never described the play
}

// IsScore reports whether the label announces a score that stands.
func (l *PlayLabel) IsScore() bool {
	return l != nil && !l.WipedOut && l.Kind.Points() > 0
}

// Text is what the strip says: "Touchdown GB", "Field goal wiped out".
func (l *PlayLabel) Text() string {
	if l.WipedOut {
		return string(l.Kind) + " wiped out"
	}
	return strings.TrimSpace(string(l.Kind) + " " + l.Team)
}

// DriveResult is ESPN's word for how a drive ended, such as "TD" or "PUNT", or ""
// while the drive is on.
type DriveResult string

// Kind is the play that ended the drive, for either team, or "" for an ending
// that gets no Play Label, such as a punt. ESPN's results include INT TD and
// FUMBLE RETURN TD, SF and FUMBLE, SF, and BLOCKED FG, DOWNS.
func (r DriveResult) Kind() PlayKind {
	result := string(r)
	switch {
	case strings.HasSuffix(result, "TD"):
		return PlayTouchdown
	case result == "FG":
		return PlayFieldGoal
	case strings.HasSuffix(result, "SF"):
		return PlaySafety
	case result == "INT":
		return PlayInterception
	case result == "FUMBLE":
		return PlayFumbleRecovery
	case strings.HasPrefix(result, "MISSED FG"), strings.HasPrefix(result, "BLOCKED FG"):
		return PlayMissedFieldGoal
	}
	return ""
}

// Scored reports whether the drive ended in a score, for either team.
func (r DriveResult) Scored() bool {
	return r.Kind().Points() > 0
}

// ESPNPlay is what one ESPN response names as the game's last play. It is never
// stored: the Play Label is worked out from it while the response is being saved.
type ESPNPlay struct {
	ID        string
	Type      string // ESPN's name for the kind of play, such as "Rush" or "Official Timeout"
	Text      string
	Points    int    // what the play scored
	Team      string // has the ball when the play ends: it scored, or gained the ball
	StartTeam string // had the ball when the play began, or kicked off
}

// PlayStart is the latest play ESPN has named, leaving out timeouts and other
// breaks, and the score stored just before it first appeared.
type PlayStart struct {
	PlayID     string `bson:"playId"`
	AwayPoints int    `bson:"awayPoints"`
	HomePoints int    `bson:"homePoints"`
}

// PlayLabel is the game's Play Label, or nil when it has none. Only a live game
// has one.
func (g *Game) PlayLabel() *PlayLabel {
	if !g.IsInProgress() || !g.HasStatus() {
		return nil
	}
	return g.Status.Label
}

// QuarterBreak is "End of Q1" during the break after a quarter, "Halftime" at
// halftime, and "" at any other time. The strips show it in place of the quarter
// and clock.
func (g *Game) QuarterBreak() string {
	if g.HasStatus() && g.Status.EndedQuarter != 0 {
		return fmt.Sprintf("End of Q%d", g.Status.EndedQuarter)
	}
	if clock := g.GetGameClock(); clock == "Halftime" {
		return clock
	}
	return ""
}

// DownAndDistance is the down to play, like "NYG 1st & 10 at NYG 25". It leaves
// out the team when the Play Label already names it. It is "" when there is no
// down to play: the drive has ended in a score, or the Play Label is a score or
// a wiped-out score, which takes the down's place.
func (g *Game) DownAndDistance() string {
	if !g.HasStatus() || g.Status.Possession == "" || g.Status.ShortDownDistanceText == "" || g.Status.DriveResult.Scored() {
		return ""
	}
	parts := []string{g.Status.Possession, g.Status.ShortDownDistanceText}
	if label := g.PlayLabel(); label != nil {
		if label.IsScore() || label.WipedOut {
			return ""
		}
		if label.Team == g.Status.Possession {
			parts = parts[1:]
		}
	}
	if g.Status.PossessionText != "" {
		parts = append(parts, "at "+g.Status.PossessionText)
	}
	return strings.Join(parts, " ")
}

// InRedZone reports whether a team has a down to play in the red zone. ESPN
// leaves its own flag on through the ads after every score.
func (g *Game) InRedZone() bool {
	return g.DownAndDistance() != "" && g.Status.IsRedZone
}
