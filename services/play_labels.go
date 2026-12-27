package services

import (
	"strings"

	"nfl-app-go/models"
)

// Play Labels: what a live game's strip says just happened (GLOSSARY.md). ESPN
// names one last play per response and replaces it within about 20 seconds, so a
// label depends on the one stored before as well as on the new response. What
// ESPN sends, and why each rule is here, is in .scratch/live-recording/report.md.

// labelPlays gives each live game its Play Label, from ESPN's last play and the
// game as stored before this update. A game without live details gets none: it
// isn't live, or ESPN left them out of this response.
func labelPlays(games []models.Game, stored map[int]models.Game) {
	for i := range games {
		now := &games[i]
		if !now.IsInProgress() || !now.HasStatus() {
			continue
		}
		before := stored[now.ID]
		if !before.HasStatus() {
			before.Status = &models.GameStatus{}
		}
		now.Status.PlayStart = before.Status.PlayStart
		play := now.Status.ESPNPlay
		if play == nil {
			now.Status.Label = before.PlayLabel()
			continue
		}
		if start := now.Status.PlayStart; !isBreak(play) && (start == nil || start.PlayID != play.ID) {
			now.Status.PlayStart = &models.PlayStart{PlayID: play.ID, AwayPoints: before.AwayScore, HomePoints: before.HomeScore}
		}
		now.Status.Label = nextLabel(&before, now)
	}
}

// nextLabel is the game's Play Label now, given the one it had before.
func nextLabel(before, now *models.Game) *models.PlayLabel {
	play, old := now.Status.ESPNPlay, before.PlayLabel()
	if !isBreak(play) {
		if label := takenBack(before, now); label != nil {
			return label
		}
		if label := describedPlay(play, now.Status.DriveResult); label != nil {
			return label
		}
	}
	if label := reportedScore(now); label != nil {
		if old.IsScore() && old.Kind == label.Kind && old.Team == label.Team {
			return old // it knows which play it was
		}
		return label
	}
	if old.IsScore() && now.Status.DriveResult.Scored() {
		return old // still in the scoring drive, so the kickoff hasn't been played
	}
	switch {
	case isBreak(play):
	case play.Type == "Penalty" && (old.IsScore() || now.Status.ShortDownDistanceText == ""):
		// A penalty enforced before the kickoff, or between downs.
	default:
		return nil // the next play
	}
	// A break. The label holds until ESPN reports something else: it is never
	// worked out from the down or from who has the ball that a play was missed.
	was, is := before.Status.DriveResult, now.Status.DriveResult
	reported, otherDrive := reportedTurnover(now), was != "" && was != is
	switch {
	case old == nil:
		return reported
	case reported != nil && (otherDrive || old.IsScore() || old.Team != reported.Team):
		return reported
	case otherDrive && !old.WipedOut: // a wiped-out score's drive goes on
		return nil
	case old.IsScore() && pointsLost(before, now) >= old.Kind.Points():
		return nil // taken back, and ESPN's text doesn't say why
	}
	return old
}

// isBreak reports whether ESPN's last play is one where the ball isn't in play
// between the teams: a timeout, a warning, the end of a quarter, the coin toss,
// or a try after a touchdown.
func isBreak(play *models.ESPNPlay) bool {
	name := strings.ToLower(play.Type)
	if strings.HasPrefix(name, "end ") {
		return true
	}
	for _, word := range []string{"timeout", "two-minute warning", "coin toss", "extra point", "two point", "2pt", " pat"} {
		if strings.Contains(name, word) {
			return true
		}
	}
	return false
}

// describedPlay is the label for a play as ESPN describes it, or nil for an
// ordinary one. ESPN's points count, not its name for the play: a touchdown on a
// recovered fumble can be typed as the fumble, and a nullified one keeps its name.
func describedPlay(play *models.ESPNPlay, result models.DriveResult) *models.PlayLabel {
	label := func(kind models.PlayKind, team string) *models.PlayLabel {
		return &models.PlayLabel{Kind: kind, Team: team, PlayID: play.ID}
	}
	name := strings.ToLower(play.Type)
	switch {
	case play.Points >= 6:
		return label(models.PlayTouchdown, play.Team)
	case play.Points == 3:
		return label(models.PlayFieldGoal, play.Team)
	case play.Points == 2:
		return label(models.PlaySafety, play.Team)
	case strings.Contains(name, "field goal") && (strings.Contains(name, "missed") || strings.Contains(name, "blocked")):
		return label(models.PlayMissedFieldGoal, play.StartTeam)
	case strings.Contains(name, "interception"):
		return label(models.PlayInterception, play.Team)
	case strings.Contains(name, "(opponent)"), strings.Contains(name, "opp fumble"):
		return label(models.PlayFumbleRecovery, play.Team)
	}

	// Other plays that ended their drive in a turnover, such as a fumbled kickoff.
	// Until ESPN names the turnover, the last play is an earlier one, on which the
	// ball didn't change hands. A kickoff always hands it over, unless it is lost.
	changedHands := play.Team != play.StartTeam
	if name == "kickoff" {
		changedHands = !changedHands
	}
	kind := result.Kind()
	if changedHands && play.Team != "" && (kind == models.PlayInterception || kind == models.PlayFumbleRecovery) {
		return label(kind, play.Team)
	}
	return nil
}

// reportedScore is the label for a score ESPN reports without describing the
// play: its result for the drive is one, and a team has the points for it since the
// latest play appeared.
func reportedScore(now *models.Game) *models.PlayLabel {
	kind, start := now.Status.DriveResult.Kind(), now.Status.PlayStart
	if kind.Points() == 0 || start == nil {
		return nil
	}
	away, home := now.AwayScore-start.AwayPoints >= kind.Points(), now.HomeScore-start.HomePoints >= kind.Points()
	switch {
	case away && home: // both, after an outage
		return &models.PlayLabel{Kind: kind, Team: now.Status.ESPNPlay.Team}
	case away:
		return &models.PlayLabel{Kind: kind, Team: now.Away}
	case home:
		return &models.PlayLabel{Kind: kind, Team: now.Home}
	}
	return nil
}

// reportedTurnover is the label for a turnover or a missed field goal ESPN
// reports without describing the play: its result for the drive is one, and it
// names the team that now has the ball.
func reportedTurnover(now *models.Game) *models.PlayLabel {
	hasBall := now.Status.Possession
	if hasBall == "" {
		return nil
	}
	switch kind := now.Status.DriveResult.Kind(); kind {
	case models.PlayInterception, models.PlayFumbleRecovery:
		return &models.PlayLabel{Kind: kind, Team: hasBall}
	case models.PlayMissedFieldGoal:
		kicked := now.Home
		if hasBall == now.Home {
			kicked = now.Away
		}
		return &models.PlayLabel{Kind: kind, Team: kicked}
	}
	return nil
}

// takenBack is the label for a score that was labelled and no longer stands, when
// ESPN's text says why, and nil otherwise.
func takenBack(before, now *models.Game) *models.PlayLabel {
	play, old := now.Status.ESPNPlay, before.PlayLabel()
	if play.Points > 0 {
		return nil // it stands, or stands again
	}
	if old != nil && old.WipedOut && old.PlayID == play.ID {
		return old
	}
	if !strings.Contains(play.Text, "NULLIFIED") && !strings.Contains(play.Text, "REVERSED") {
		return nil
	}
	if old.IsScore() && (old.PlayID == play.ID || pointsLost(before, now) >= old.Kind.Points()) {
		return &models.PlayLabel{Kind: old.Kind, WipedOut: true, PlayID: play.ID}
	}
	return nil
}

// pointsLost is how far a team's score fell since the update before.
func pointsLost(before, now *models.Game) int {
	return max(before.AwayScore-now.AwayScore, before.HomeScore-now.HomeScore)
}
