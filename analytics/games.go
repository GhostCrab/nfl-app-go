package analytics

import (
	"sort"
	"strconv"

	"nfl-app-go/models"
)

// GamesSection is "Week N games": the moment's week grouped by Game Day, each
// game opening into a side-by-side comparison. Empty at Season Final.
type GamesSection struct {
	Week      int
	LinesLock string // "Lines lock Wed 9/23 10:00 PM PT" until the Locked Line takes effect
	Days      []GameDay
}

// GameDay is one Pacific Game Day's games, in kickoff order.
type GameDay struct {
	Label string // "Sunday 9/13"
	Games []GameRow
}

// GameRow is one game and its comparison, away team first.
type GameRow struct {
	ID         int
	Kickoff    string // "1:25 PM", Pacific
	Away, Home Side
	Total      string // "44.5"; "" with no line
	NoLine     string // "No line yet" or "Off the board" when the game has no line
	Division   bool
	Status     string // "final", "postponed" or "" while unplayed
	Final      string // "GB 20, DET 27 · DET covered · over", or "Postponed or cancelled"
	Rows       []CompareRow
	Meetings   []string // up to 3, newest first
}

// Side is one team in a game row.
type Side struct {
	Team, Logo string
	Line       string // "-3.5", "+3.5", "PK"; "" with no line
}

// CompareRow is one row of the comparison: away on the left, home on the right.
type CompareRow struct {
	Label      string
	Away, Home CompareCell
	Gold       string // "away", "home" or "": the higher number, a reading aid only
	Text       bool   // a text row: no bars
}

// CompareCell is one team's value in a row.
type CompareCell struct {
	Value  string // "62%", "+1.5", "10 days"
	Record string // the W-L-P record beside a %
	Bar    int    // bar width, 0..100
}

// Gold highlight thresholds: records need 3+ decided results on both sides
// and a 15-point gap; numbers need a third of their bar's scale.
const (
	goldMinDecided = 3
	goldPctGap     = 15
	marginScale    = 10.0 // points either side of 0
	scheduleScale  = 25.0 // win % points either side of 50
)

// BuildGames builds the moment's games section.
func BuildGames(s Scope) GamesSection {
	sec := GamesSection{Week: s.Moment.Week}
	if s.Moment.Final || len(s.WeekGames) == 0 {
		return sec
	}
	if lock, ok := models.LockedLineTime(s.Moment.Week, s.WeekGames); ok && !s.Now.After(lock) {
		sec.LinesLock = "Lines lock " + lock.In(models.GetPacificTimeLocation()).Format("Mon 1/2 3:04 PM") + " PT"
	}
	stats := TeamStatsFor(s.RecordGames)
	prev := TeamStatsFor(s.PrevSeasonGames)
	lastDay := ""
	for _, g := range s.WeekGames {
		if day := GameDayKey(g); day != lastDay {
			sec.Days = append(sec.Days, GameDay{Label: GameDayLabel(g)})
			lastDay = day
		}
		d := &sec.Days[len(sec.Days)-1]
		d.Games = append(d.Games, gameRow(s, g, stats, prev))
	}
	return sec
}

func gameRow(s Scope, g models.Game, stats, prev map[string]TeamStats) GameRow {
	away, home := Team(g.Away), Team(g.Home)
	row := GameRow{
		ID:       g.ID,
		Kickoff:  g.Date.In(models.GetPacificTimeLocation()).Format("3:04 PM"),
		Away:     Side{Team: away, Logo: models.TeamLogoURL(away)},
		Home:     Side{Team: home, Logo: models.TeamLogoURL(home)},
		Division: SameDivision(away, home),
	}
	if g.HasOdds() {
		row.Away.Line, row.Home.Line = Line(-g.Odds.Spread), Line(g.Odds.Spread)
		row.Total = strconv.FormatFloat(g.Odds.OU, 'f', -1, 64)
	} else if models.IsOffTheBoard(g, s.WeekGames, s.Now) {
		row.NoLine = "Off the board"
	} else {
		row.NoLine = "No line yet"
	}
	row.Final = finalText(g)
	switch {
	case g.IsCompleted():
		row.Status = "final"
	case g.VoidsPicks():
		row.Status = "postponed"
	}

	a, h := stats[away], stats[home]
	row.Rows = append(row.Rows, recordRow("Cover %", a.Cover, h.Cover))
	if g.HasOdds() && g.Odds.Spread != 0 {
		if g.Odds.Spread < 0 {
			row.Rows = append(row.Rows, recordRow("As underdog / favorite", a.Underdog, h.Favorite))
		} else {
			row.Rows = append(row.Rows, recordRow("As favorite / underdog", a.Favorite, h.Underdog))
		}
	}
	row.Rows = append(row.Rows, recordRow("Road / home", a.Road, h.Home))
	// Going into week 1 every row already counts last season.
	if !s.Moment.LastSeasonRecords() {
		row.Rows = append(row.Rows, recordRow("Last season", prev[away].Cover, prev[home].Cover))
	}
	row.Rows = append(row.Rows,
		numberRow("Avg cover margin", Signed(a.AvgCover()), Signed(h.AvgCover()), a.AvgCover(), h.AvgCover(), marginScale, len(a.Games) > 0, len(h.Games) > 0),
		recordRow("Games to the over", a.Over, h.Over),
		numberRow("Strength of schedule", strconv.Itoa(a.SOS())+"%", strconv.Itoa(h.SOS())+"%", float64(a.SOS()-50), float64(h.SOS()-50), scheduleScale, len(a.Games) > 0, len(h.Games) > 0),
		CompareRow{Label: "Rest", Away: CompareCell{Value: rest(s.SeasonGames, g, away)}, Home: CompareCell{Value: rest(s.SeasonGames, g, home)}, Text: true},
		numberRow("Last 3, margin per game", Signed(a.Last3Margin()), Signed(h.Last3Margin()), a.Last3Margin(), h.Last3Margin(), marginScale, len(a.Games) > 0, len(h.Games) > 0),
	)
	row.Meetings = meetings(s.History, g)
	return row
}

func recordRow(label string, a, h Record) CompareRow {
	cell := func(r Record) CompareCell {
		c := CompareCell{Value: Pct(r), Bar: r.PctInt()}
		if r.Total() > 0 {
			c.Record = r.String()
		}
		return c
	}
	row := CompareRow{Label: label, Away: cell(a), Home: cell(h)}
	if a.Decided() >= goldMinDecided && h.Decided() >= goldMinDecided {
		switch d := a.PctInt() - h.PctInt(); {
		case d >= goldPctGap:
			row.Gold = "away"
		case d <= -goldPctGap:
			row.Gold = "home"
		}
	}
	return row
}

// numberRow compares two numbers centred on 0, with bars half-full at 0.
func numberRow(label, av, hv string, a, h, scale float64, hasA, hasH bool) CompareRow {
	bar := func(v float64) int {
		p := int(50 + v/scale*50)
		if p < 2 {
			p = 2
		}
		if p > 100 {
			p = 100
		}
		return p
	}
	row := CompareRow{Label: label, Away: CompareCell{Value: "–"}, Home: CompareCell{Value: "–"}}
	if hasA {
		row.Away = CompareCell{Value: av, Bar: bar(a)}
	}
	if hasH {
		row.Home = CompareCell{Value: hv, Bar: bar(h)}
	}
	if hasA && hasH {
		switch {
		case a-h >= scale/3:
			row.Gold = "away"
		case h-a >= scale/3:
			row.Gold = "home"
		}
	}
	return row
}

func finalText(g models.Game) string {
	switch {
	case g.VoidsPicks():
		return "Postponed or cancelled"
	case !g.IsCompleted():
		return ""
	}
	s := Team(g.Away) + " " + strconv.Itoa(g.AwayScore) + ", " + Team(g.Home) + " " + strconv.Itoa(g.HomeScore)
	if !g.HasOdds() {
		return s
	}
	s += " · " + coverText(g)
	switch total := float64(g.AwayScore + g.HomeScore); {
	case total > g.Odds.OU:
		s += " · over"
	case total < g.Odds.OU:
		s += " · under"
	default:
		s += " · push on the total"
	}
	return s
}

func coverText(g models.Game) string {
	switch g.SpreadResult() {
	case "home-covered":
		return Team(g.Home) + " covered"
	case "away-covered":
		return Team(g.Away) + " covered"
	}
	return "push"
}

// rest describes a team's rest before a game, from its previous game this
// season: "season opener", "off a bye" (no game the week before), "short week,
// 4 days" (5 days or fewer) or "7 days".
func rest(season []models.Game, g models.Game, team string) string {
	var last *models.Game
	for i := range season {
		o := &season[i]
		if o.ID == g.ID || !o.Date.Before(g.Date) || (Team(o.Home) != team && Team(o.Away) != team) {
			continue
		}
		if last == nil || o.Date.After(last.Date) {
			last = o
		}
	}
	if last == nil {
		return "season opener"
	}
	if g.Week-last.Week > 1 {
		return "off a bye"
	}
	days := DaysBetween(last.Date, g.Date)
	if days <= 5 {
		return "short week, " + strconv.Itoa(days) + " days"
	}
	return strconv.Itoa(days) + " days"
}

// meetings lists up to 3 earlier finished meetings of a game's teams, newest
// first, from history.
func meetings(history []models.Game, g models.Game) []string {
	pair := func(o models.Game) bool {
		a, h := Team(o.Away), Team(o.Home)
		ga, gh := Team(g.Away), Team(g.Home)
		return (a == ga && h == gh) || (a == gh && h == ga)
	}
	var hits []models.Game
	for _, o := range history {
		if o.ID != g.ID && o.IsCompleted() && o.Date.Before(g.Date) && pair(o) {
			hits = append(hits, o)
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Date.After(hits[j].Date) })
	var out []string
	for i, o := range hits {
		if i == 3 {
			break
		}
		s := strconv.Itoa(o.Season) + " wk " + strconv.Itoa(o.Week) + ": " +
			Team(o.Away) + " " + strconv.Itoa(o.AwayScore) + " @ " + Team(o.Home) + " " + strconv.Itoa(o.HomeScore)
		if o.HasOdds() {
			s += ", " + coverText(o)
		}
		out = append(out, s)
	}
	return out
}
