package analytics

import (
	"math"
	"sort"
	"strconv"
	"time"

	"nfl-app-go/models"
)

// TrendsSection is the league-wide trends over the games records count,
// furthest from 50% first, and how those games finished.
type TrendsSection struct {
	Trends  []Trend
	Margins []MarginShare // none when the scope has no graded games
	Games   int           // graded games the margins count
}

// MarginShare is the share of games that finished one way.
type MarginShare struct {
	Label, Sub string
	Pct        string // "14%"
	Count      string // "38 of 272 games"
}

// Trend is one league-wide record against the spread or the total.
type Trend struct {
	Label, Sub string
	Pct        string // "62%"
	Record     string // "13-8-1"
	FromEven   string // "+12 from even", "−4 from even" or "even"
	Bar        int    // the % as a number, for the bar's width
	dist       float64
}

// trendMinDecided is the fewest decided games a trend shows with.
const trendMinDecided = 8

// nightHour is the Pacific hour a night game kicks off at or after.
const nightHour = 17

// isNight reports whether a kickoff is a night game: 5 PM PT or later.
func isNight(kickoff time.Time) bool {
	return kickoff.In(models.GetPacificTimeLocation()).Hour() >= nightHour
}

// BuildTrends builds the trends for the scope.
func BuildTrends(s Scope) TrendsSection {
	var sec TrendsSection
	for _, row := range trendRecords(s) {
		if row.r.Decided() < trendMinDecided {
			continue
		}
		sec.Trends = append(sec.Trends, newTrend(row.label, row.sub, row.r))
	}
	sort.SliceStable(sec.Trends, func(i, j int) bool { return sec.Trends[i].dist > sec.Trends[j].dist })
	sec.Games, sec.Margins = margins(s.RecordGames)
	return sec
}

// margins shares out how graded games finished: by the final score's margin,
// and by how far the result landed from the spread.
func margins(games []models.Game) (int, []MarginShare) {
	n := len(games)
	if n == 0 {
		return 0, nil
	}
	var by3, by7, oneScore, blowout, nearLine int
	for _, g := range games {
		m := g.HomeScore - g.AwayScore
		if m < 0 {
			m = -m
		}
		switch {
		case m == 3:
			by3++
		case m == 7:
			by7++
		}
		if m <= 8 {
			oneScore++
		}
		if m >= 17 {
			blowout++
		}
		if math.Abs(float64(g.HomeScore-g.AwayScore)+g.Odds.Spread) <= 3 {
			nearLine++
		}
	}
	share := func(label, sub string, k int) MarginShare {
		return MarginShare{Label: label, Sub: sub,
			Pct:   strconv.Itoa(int(float64(k)/float64(n)*100+0.5)) + "%",
			Count: strconv.Itoa(k) + " of " + strconv.Itoa(n) + " games"}
	}
	return n, []MarginShare{
		share("Decided by exactly 3", "", by3),
		share("Decided by exactly 7", "", by7),
		share("One-score games", "8 points or fewer", oneScore),
		share("Blowouts", "17 points or more", blowout),
		share("Landed within 3 of the spread", "", nearLine),
	}
}

type trendRow struct {
	label, sub string
	r          Record
}

// trendRecords is every trend's record over the scope's record games, before
// the 8-decided minimum, in the spec's order.
func trendRecords(s Scope) []trendRow {
	var (
		fav, home, favSmall, favMid, favBig, favNight              Record
		homeDog, roadFav, roadBigFav, divDog                       Record
		offBye, shortWeek, afterLoss, afterBigWin                  Record
		overs, oversLow, oversMid, oversHigh, oversNight, oversDay Record
	)
	prev := previousGames(s)
	for _, g := range s.RecordGames {
		total := float64(g.HomeScore+g.AwayScore) - g.Odds.OU
		overs.Add(total)
		switch ou := g.Odds.OU; {
		case ou < 42:
			oversLow.Add(total)
		case ou < 48:
			oversMid.Add(total)
		default:
			oversHigh.Add(total)
		}
		if isNight(g.Date) {
			oversNight.Add(total)
		} else {
			oversDay.Add(total)
		}
	}
	teams := TeamGames(s.RecordGames)
	for _, games := range teams {
		for _, tg := range games {
			c := tg.CoverMargin
			if tg.Home {
				home.Add(c)
			}
			if tg.Favorite() {
				fav.Add(c)
				switch size := -tg.Spread; {
				case size <= 3:
					favSmall.Add(c)
				case size < 7:
					favMid.Add(c)
				default:
					favBig.Add(c)
				}
				if isNight(tg.Date) {
					favNight.Add(c)
				}
				if !tg.Home {
					roadFav.Add(c)
					if tg.Spread <= -7 {
						roadBigFav.Add(c)
					}
				}
			}
			if tg.Underdog() {
				if tg.Home {
					homeDog.Add(c)
				}
				if SameDivision(tg.Team, tg.Opp) {
					divDog.Add(c)
				}
			}
			last, ok := prev[tg.GameID][tg.Team]
			if !ok {
				continue
			}
			if tg.Week-last.week > 1 {
				offBye.Add(c)
			}
			if DaysBetween(last.date, tg.Date) <= 5 {
				shortWeek.Add(c)
			}
			if last.margin < 0 {
				afterLoss.Add(c)
			}
			if last.margin >= 14 {
				afterBigWin.Add(c)
			}
		}
	}
	return []trendRow{
		{"Favorites cover", "all games", fav},
		{"Home teams cover", "all games", home},
		{"Favorites cover", "spread 3 or less", favSmall},
		{"Favorites cover", "spread 3.5 to 6.5", favMid},
		{"Favorites cover", "spread 7 or more", favBig},
		{"Favorites cover", "night games, 5 PM PT or later", favNight},
		{"Home underdogs cover", "", homeDog},
		{"Road favorites cover", "", roadFav},
		{"Road favorites of 7+ cover", "", roadBigFav},
		{"Division underdogs cover", "both teams in one division", divDog},
		{"Teams off a bye cover", "", offBye},
		{"Teams on a short week cover", "5 days rest or fewer", shortWeek},
		{"Teams after a loss cover", "", afterLoss},
		{"Teams after a 14+ point win cover", "", afterBigWin},
		{"Overs hit", "all games", overs},
		{"Overs hit", "total under 42", oversLow},
		{"Overs hit", "total 42 to 47.5", oversMid},
		{"Overs hit", "total 48 or more", oversHigh},
		{"Overs hit", "night games, 5 PM PT or later", oversNight},
		{"Overs hit", "day games", oversDay},
	}
}

// lastGame is a team's previous finished game before a given one.
type lastGame struct {
	week   int
	date   time.Time
	margin int // the team's winning margin, negative in a loss
}

// previousGames maps each record game, then each of its teams, to that
// team's previous finished game in the record season, line or not. A team's
// first game of the season has none.
func previousGames(s Scope) map[int]map[string]lastGame {
	var season []models.Game
	for _, g := range s.GameByID {
		if g.IsCompleted() {
			season = append(season, g)
		}
	}
	season = byKickoff(season)
	out := map[int]map[string]lastGame{}
	seen := map[string]lastGame{}
	for _, g := range season {
		home, away := Team(g.Home), Team(g.Away)
		before := map[string]lastGame{}
		for _, team := range []string{home, away} {
			if l, ok := seen[team]; ok {
				before[team] = l
			}
		}
		out[g.ID] = before
		seen[home] = lastGame{week: g.Week, date: g.Date, margin: g.HomeScore - g.AwayScore}
		seen[away] = lastGame{week: g.Week, date: g.Date, margin: g.AwayScore - g.HomeScore}
	}
	return out
}

func newTrend(label, sub string, r Record) Trend {
	from := r.PctInt() - 50
	even := "even"
	switch {
	case from > 0:
		even = "+" + strconv.Itoa(from) + " from even"
	case from < 0:
		even = "−" + strconv.Itoa(-from) + " from even"
	}
	return Trend{Label: label, Sub: sub, Pct: Pct(r), Record: r.String(), FromEven: even, Bar: r.PctInt(), dist: math.Abs(r.Pct() - 0.5)}
}
