package analytics

import (
	"sort"
	"time"

	"nfl-app-go/models"
)

// TeamGame is one team's view of one graded game: a completed game with a
// Locked Line.
type TeamGame struct {
	GameID       int
	Season, Week int
	Date         time.Time
	Team, Opp    string // canonical abbreviations (see Team)
	PF, PA       int    // points for and against
	Home         bool
	Spread       float64 // this team's line: negative = favored, 0 = pick'em
	CoverMargin  float64 // points the team beat its line by; 0 is a push
	TotalMargin  float64 // points the game went over its total by; 0 is a push
}

// Favorite reports whether the team was favored.
func (t TeamGame) Favorite() bool { return t.Spread < 0 }

// Underdog reports whether the team was the underdog.
func (t TeamGame) Underdog() bool { return t.Spread > 0 }

// Margin is the team's winning margin (negative in a loss).
func (t TeamGame) Margin() int { return t.PF - t.PA }

// Team gives a team's canonical abbreviation, as ESPN spells it: Washington
// is WAS in older data and WSH in ESPN data, and both read as WSH
// (models.ESPNTeamID accepts both). An unknown abbreviation is unchanged.
func Team(abbr string) string {
	if id, ok := models.ESPNTeamID(abbr); ok {
		abbr, _ = models.TeamAbbreviation(id)
	}
	return abbr
}

// Graded reports whether a game has a graded result: completed with a line.
func Graded(g models.Game) bool { return g.IsCompleted() && g.HasOdds() }

// TeamGames lists each team's graded games, oldest first, keyed by canonical
// abbreviation. Games with no graded result are left out.
func TeamGames(games []models.Game) map[string][]TeamGame {
	out := map[string][]TeamGame{}
	for _, g := range games {
		if !Graded(g) {
			continue
		}
		home, away := Team(g.Home), Team(g.Away)
		homeCover := float64(g.HomeScore-g.AwayScore) + g.Odds.Spread
		total := float64(g.HomeScore+g.AwayScore) - g.Odds.OU
		out[home] = append(out[home], TeamGame{
			GameID: g.ID, Season: g.Season, Week: g.Week, Date: g.Date, Team: home, Opp: away,
			PF: g.HomeScore, PA: g.AwayScore, Home: true, Spread: g.Odds.Spread,
			CoverMargin: homeCover, TotalMargin: total,
		})
		out[away] = append(out[away], TeamGame{
			GameID: g.ID, Season: g.Season, Week: g.Week, Date: g.Date, Team: away, Opp: home,
			PF: g.AwayScore, PA: g.HomeScore, Spread: -g.Odds.Spread,
			CoverMargin: -homeCover, TotalMargin: total,
		})
	}
	for team := range out {
		s := out[team]
		sort.SliceStable(s, func(i, j int) bool { return s[i].Date.Before(s[j].Date) })
	}
	return out
}
