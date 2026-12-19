package analytics

import (
	"strconv"

	"nfl-app-go/models"
)

// TeamStats is one team's records over a set of graded games.
type TeamStats struct {
	Team  string
	Games []TeamGame // oldest first

	WonLost            Record // straight up: wins, losses, ties
	Cover              Record // against the spread
	Favorite, Underdog Record // against the spread, by role (a pick'em is neither)
	Home, Road         Record // against the spread, by venue
	Over               Record // games against their total: overs, unders, pushes
	BigFavorite        Record // against the spread, favored by 7 or more
	DivisionGames      Record // against the spread, against division rivals
	AfterLoss          Record // against the spread, the game after a straight-up loss

	coverSum float64
	totalSum float64
	oppWin   []float64 // each opponent's win share, one per game
}

// AvgCover is the average points the team beat its line by (0 with no games).
func (t TeamStats) AvgCover() float64 {
	if len(t.Games) == 0 {
		return 0
	}
	return t.coverSum / float64(len(t.Games))
}

// AvgTotal is the average points the team's games went over their total by
// (0 with no games).
func (t TeamStats) AvgTotal() float64 {
	if len(t.Games) == 0 {
		return 0
	}
	return t.totalSum / float64(len(t.Games))
}

// Last5 is the team's latest five results against the spread, oldest first:
// "W" covered, "L" missed, "P" pushed.
func (t TeamStats) Last5() []string {
	k := len(t.Games) - 5
	if k < 0 {
		k = 0
	}
	var out []string
	for _, g := range t.Games[k:] {
		switch {
		case g.CoverMargin > 0:
			out = append(out, "W")
		case g.CoverMargin < 0:
			out = append(out, "L")
		default:
			out = append(out, "P")
		}
	}
	return out
}

// Last3Margin is the team's average winning margin over its latest three games.
func (t TeamStats) Last3Margin() float64 {
	k := len(t.Games) - 3
	if k < 0 {
		k = 0
	}
	last := t.Games[k:]
	if len(last) == 0 {
		return 0
	}
	sum := 0
	for _, g := range last {
		sum += g.Margin()
	}
	return float64(sum) / float64(len(last))
}

// SOS is strength of schedule: the average win % of the opponents played,
// over the same games, ties counting half a win. 0 with no games.
func (t TeamStats) SOS() int {
	if len(t.oppWin) == 0 {
		return 0
	}
	sum := 0.0
	for _, w := range t.oppWin {
		sum += w
	}
	return int(sum/float64(len(t.oppWin))*100 + 0.5)
}

// TeamStatsFor computes every team's records over graded games.
func TeamStatsFor(games []models.Game) map[string]TeamStats {
	byTeam := TeamGames(games)
	winShare := map[string]float64{}
	for team, gs := range byTeam {
		w := 0.0
		for _, g := range gs {
			switch {
			case g.PF > g.PA:
				w++
			case g.PF == g.PA:
				w += 0.5
			}
		}
		winShare[team] = w / float64(len(gs))
	}
	out := map[string]TeamStats{}
	for team, gs := range byTeam {
		s := TeamStats{Team: team, Games: gs}
		for i, g := range gs {
			s.WonLost.Add(float64(g.Margin()))
			s.Cover.Add(g.CoverMargin)
			s.Over.Add(g.TotalMargin)
			s.coverSum += g.CoverMargin
			s.totalSum += g.TotalMargin
			if g.Spread <= -7 {
				s.BigFavorite.Add(g.CoverMargin)
			}
			if SameDivision(team, g.Opp) {
				s.DivisionGames.Add(g.CoverMargin)
			}
			if i > 0 && gs[i-1].Margin() < 0 {
				s.AfterLoss.Add(g.CoverMargin)
			}
			s.oppWin = append(s.oppWin, winShare[g.Opp])
			if g.Home {
				s.Home.Add(g.CoverMargin)
			} else {
				s.Road.Add(g.CoverMargin)
			}
			if g.Favorite() {
				s.Favorite.Add(g.CoverMargin)
			} else if g.Underdog() {
				s.Underdog.Add(g.CoverMargin)
			}
		}
		out[team] = s
	}
	return out
}

// Signed formats a number to one decimal with its sign: "+1.3", "-2.5", "0.0".
func Signed(v float64) string {
	s := strconv.FormatFloat(v, 'f', 1, 64)
	if s == "-0.0" || s == "0.0" {
		return "0.0"
	}
	if v > 0 {
		s = "+" + s
	}
	return s
}
