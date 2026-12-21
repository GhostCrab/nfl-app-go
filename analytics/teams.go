package analytics

import (
	"math"
	"sort"
	"strconv"

	"nfl-app-go/models"
)

// TeamsSection is the 32-team table: each team's records over the scope's
// record games, sorted by one of TeamSorts (high to low, teams with nothing
// to sort by last, ties by name).
type TeamsSection struct {
	Rows  []TeamRow
	Sort  string // the sort key in effect
	query string // the moment's query string, kept by every sort link
}

// TeamRow is one team's row, with its splits for when the row opens.
type TeamRow struct {
	Team, Logo, Division string
	WonLost              string // straight up, "–" with no games
	Cover, AvgCover      Cell   // coloured green (high) to red (low) by rank
	Over, AvgTotal       Cell   // coloured on a neutral scale by rank
	SOS                  string // opponents' win %
	Last3                string // average winning margin, last three games
	Last5                []string
	Club                 string // the club's graded record picking this team
	Splits               []Split

	sortBy   map[string]rankValue // each sort key's value, for sorting and colouring
	avgTotal rankValue            // colours AvgTotal, which is not a sort key
}

// rankValue is a figure to rank teams by; ok is false when the team has none.
type rankValue struct {
	v  float64
	ok bool
}

// TeamSorts are the sort keys, in the order the columns show them. The first
// is the default.
var TeamSorts = []string{"cover", "avgcover", "over", "wins", "club"}

// Cell is one figure, its record when it has one, and its colour class: "r0"
// (lowest) to "r4" (highest) on the green-to-red scale, "n0" to "n4" on the
// neutral one, "" when the team has nothing to rank.
type Cell struct{ Value, Record, Heat string }

// Split is one line of a team's splits, against the spread.
type Split struct{ Label, Value, Record string }

const dash = "–"

// BuildTeams builds the teams table for the scope.
func BuildTeams(s Scope) TeamsSection {
	stats := TeamStatsFor(s.RecordGames)
	prev := TeamStatsFor(s.PrevSeasonGames)
	club := clubRecords(s)
	sec := TeamsSection{query: s.Moment.Query(), Sort: TeamSorts[0]}
	for _, key := range TeamSorts {
		if s.TeamSort == key {
			sec.Sort = key
		}
	}
	for _, team := range allTeams() {
		st := stats[team]
		r := TeamRow{Team: team, Logo: models.TeamLogoURL(team), Division: Division(team),
			WonLost: dash, AvgCover: Cell{Value: dash}, AvgTotal: Cell{Value: dash}, SOS: dash, Last3: dash, Club: dash}
		r.Cover = Cell{Value: Pct(st.Cover), Record: recordText(st.Cover)}
		r.Over = Cell{Value: Pct(st.Over), Record: recordText(st.Over)}
		if len(st.Games) > 0 {
			r.WonLost = st.WonLost.String()
			r.AvgCover.Value = Signed(st.AvgCover())
			r.AvgTotal.Value = Signed(st.AvgTotal())
			r.SOS = strconv.Itoa(st.SOS()) + "%"
			r.Last3 = Signed(st.Last3Margin())
			r.Last5 = st.Last5()
		}
		if c := club[team]; c.Total() > 0 {
			r.Club = c.String()
		}
		played := len(st.Games) > 0
		wins := 0.0
		if played {
			wins = (float64(st.WonLost.W) + float64(st.WonLost.P)/2) / float64(len(st.Games))
		}
		r.sortBy = map[string]rankValue{
			"cover":    {st.Cover.Pct(), st.Cover.Has()},
			"avgcover": {st.AvgCover(), played},
			"over":     {st.Over.Pct(), st.Over.Has()},
			"wins":     {wins, played},
			"club":     {club[team].Pct(), club[team].Has()},
		}
		r.avgTotal = rankValue{st.AvgTotal(), played}
		for _, sp := range []struct {
			label string
			rec   Record
		}{
			{"Home", st.Home}, {"Road", st.Road}, {"Favorite", st.Favorite}, {"Underdog", st.Underdog},
			{"Favored by 7+", st.BigFavorite}, {"Division", st.DivisionGames}, {"After a loss", st.AfterLoss},
			{"Last season", prev[team].Cover},
		} {
			r.Splits = append(r.Splits, Split{Label: sp.label, Value: Pct(sp.rec), Record: recordText(sp.rec)})
		}
		sec.Rows = append(sec.Rows, r)
	}
	heat(sec.Rows, "r", sortValue("cover"), func(r *TeamRow) *Cell { return &r.Cover })
	heat(sec.Rows, "r", sortValue("avgcover"), func(r *TeamRow) *Cell { return &r.AvgCover })
	heat(sec.Rows, "n", sortValue("over"), func(r *TeamRow) *Cell { return &r.Over })
	heat(sec.Rows, "n", func(r TeamRow) rankValue { return r.avgTotal }, func(r *TeamRow) *Cell { return &r.AvgTotal })
	sort.SliceStable(sec.Rows, func(i, j int) bool {
		a, b := sec.Rows[i].sortBy[sec.Sort], sec.Rows[j].sortBy[sec.Sort]
		if a.ok != b.ok {
			return a.ok
		}
		return a.v > b.v
	})
	return sec
}

// Href is the link that sorts the table by key, keeping the moment.
func (t TeamsSection) Href(key string) string {
	return "/analytics?" + t.query + "&sort=" + key + "#an-teams"
}

// On reports whether the table is sorted by key.
func (t TeamsSection) On(key string) bool { return t.Sort == key }

// SortLink is a sortable column header.
type SortLink struct {
	Label, Href string
	On          bool
}

// Link is the header that sorts the table by key.
func (t TeamsSection) Link(key, label string) SortLink {
	return SortLink{Label: label, Href: t.Href(key), On: t.On(key)}
}

// sortValue reads a row's value for a sort key.
func sortValue(key string) func(TeamRow) rankValue {
	return func(r TeamRow) rankValue { return r.sortBy[key] }
}

// heat colours one column by rank among the teams that have a value: level 0
// for the lowest to 4 for the highest, ties sharing their average rank. A
// lone team sits in the middle.
func heat(rows []TeamRow, scale string, value func(TeamRow) rankValue, cell func(*TeamRow) *Cell) {
	var vals []float64
	for _, r := range rows {
		if v := value(r); v.ok {
			vals = append(vals, v.v)
		}
	}
	n := len(vals)
	for i := range rows {
		v := value(rows[i])
		if !v.ok {
			continue
		}
		below, same := 0, 0
		for _, o := range vals {
			switch {
			case o < v.v:
				below++
			case o == v.v:
				same++
			}
		}
		level := 2
		if n > 1 {
			pos := float64(below) + float64(same-1)/2
			level = int(math.Round(pos / float64(n-1) * 4))
		}
		cell(&rows[i]).Heat = scale + strconv.Itoa(level)
	}
}

// clubRecords is the club's record on each team: its graded Spread Picks on
// that team. Over/Under Picks and Void picks count under no team.
func clubRecords(s Scope) map[string]Record {
	out := map[string]Record{}
	for _, p := range s.Picks {
		abbr, ok := models.TeamAbbreviation(p.TeamID) // not ok for 98/99, under and over
		if !ok {
			continue
		}
		margin, graded := pickMargin(p.Result)
		if !graded {
			continue
		}
		team := Team(abbr)
		r := out[team]
		r.Add(margin)
		out[team] = r
	}
	return out
}

// recordText is a record's W-L-P, or "" when it holds no results at all.
func recordText(r Record) string {
	if r.Total() == 0 {
		return ""
	}
	return r.String()
}
