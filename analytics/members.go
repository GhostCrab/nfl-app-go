package analytics

import (
	"sort"
	"strconv"

	"nfl-app-go/models"
)

// MembersSection is the club member table and the member × team grid, from
// the club's graded picks in scope (Scope.Picks), so no pick shows before its
// Reveal Time.
type MembersSection struct {
	Rows []MemberRow // every club member, by name

	// The member × team grid: Teams are its columns, alphabetically, and
	// Grids its three breakdowns (All, Spread, Over/under), whose rows are
	// the members with graded picks in scope, in Rows order.
	Teams []string
	Grids []MemberGrid

	// DayWord names the scoring unit "Days hit" counts: "Game Day" from 2025
	// (a Daily Parlay per Game Day), "Parlay" before (a week's regular and
	// bonus parlays).
	DayWord string
}

// Graded reports whether any member has a graded pick in scope. Without one
// the section shows neither table.
func (s MembersSection) Graded() bool { return len(s.Grids) > 0 && len(s.Grids[0].Rows) > 0 }

// Columns gives the grid's teams with their logos, in Teams order.
func (s MembersSection) Columns() []TeamPicks {
	out := make([]TeamPicks, len(s.Teams))
	for i, team := range s.Teams {
		out[i] = TeamPicks{Team: team}
	}
	return out
}

// MemberGrid is one breakdown of the member × team grid.
type MemberGrid struct {
	Key, Label string // "all"/"All", "spread"/"Spread", "ou"/"Over/under"
	Rows       []GridRow
}

// GridRow is one member's records on every team, in MembersSection.Teams order.
type GridRow struct {
	Name  string
	Cells []GridCell
}

// GridCell is a member's record on one team in one breakdown.
type GridCell struct{ Rec Record }

// Picked reports whether the member has a graded pick counted in the cell.
func (c GridCell) Picked() bool { return c.Rec.W+c.Rec.L+c.Rec.P > 0 }

// Tone colours the cell: "good" with more covers than misses, "bad" with more
// misses, "even" when level, plus " bold" at 4+ decided picks and 75%
// or better, or 25% or worse. Empty when nothing is counted.
func (c GridCell) Tone() string {
	if !c.Picked() {
		return ""
	}
	tone := "even"
	switch {
	case c.Rec.W > c.Rec.L:
		tone = "good"
	case c.Rec.W < c.Rec.L:
		tone = "bad"
	}
	if c.Rec.Decided() >= 4 && (c.Rec.PctInt() >= 75 || c.Rec.PctInt() <= 25) {
		tone += " bold"
	}
	return tone
}

// MemberRow is one club member's row in the member table. Records leave Void
// picks out.
type MemberRow struct {
	UserID int
	Name   string

	// Spread picks, split by the picked team's role and venue. A pick'em is
	// neither favorite nor underdog.
	Spread, Favorite, Underdog, Home, Road Record
	// Over/under picks, split into overs and unders.
	OverUnder, Over, Under Record

	// MostPicked is the team with the most graded spread picks. Best and
	// Worst are the teams with the highest and lowest Cover % among those
	// with 3+ decided picks; Worst is nil when it would repeat Best.
	MostPicked  TeamPicks
	Best, Worst *TeamPicks

	// DaysHit of DaysPlayed: the member's Game Days (parlays before 2025)
	// that scored. Void counts like a push; a pending pick on a started game
	// zeroes its day, as in club scoring.
	DaysHit, DaysPlayed int
}

// TeamPicks is a member's graded spread picks on one team.
type TeamPicks struct {
	Team  string
	Picks int
	Rec   Record
}

// Logo is the team's logo URL.
func (t TeamPicks) Logo() string { return Logo(t.Team) }

// HitPct is DaysHit as a whole percentage of DaysPlayed.
func (r MemberRow) HitPct() int {
	if r.DaysPlayed == 0 {
		return 0
	}
	return (r.DaysHit*100 + r.DaysPlayed/2) / r.DaysPlayed
}

// member gathers one member's figures while picks are counted.
type member struct {
	row MemberRow
	// Records by canonical team: spread picks on the team, and over/under
	// picks in its games (one pick counts under both teams).
	spreadTeams, totalTeams map[string]*Record
	// days groups the member's picks, Void included, by scoring unit.
	days map[string][]models.Pick
	// pendingDays are the scoring units holding a pending pick, which zeroes
	// the day.
	pendingDays map[string]bool
	// graded is true when the member has a graded or Void pick in scope, which
	// puts them in the grid.
	graded bool
}

func newMember(id int) *member {
	return &member{row: MemberRow{UserID: id}, spreadTeams: map[string]*Record{}, totalTeams: map[string]*Record{},
		days: map[string][]models.Pick{}, pendingDays: map[string]bool{}}
}

// BuildMembers builds the club member tables for the scope.
func BuildMembers(s Scope) MembersSection {
	modern := models.IsModernSeason(s.Moment.RecordSeason())
	byID := map[int]*member{}
	get := func(id int) *member {
		if byID[id] == nil {
			byID[id] = newMember(id)
		}
		return byID[id]
	}
	for _, p := range s.Picks {
		g, ok := s.GameByID[p.GameID]
		if !ok {
			continue
		}
		m := get(p.UserID)
		m.graded = true
		unit := dayKey(g, modern)
		m.days[unit] = append(m.days[unit], p)
		if p.Result == models.PickResultVoid {
			continue
		}
		if isTotalPick(p) {
			m.countTotal(p, g)
		} else {
			m.countSpread(p, g)
		}
	}
	// A pending pick only marks its day as played and not hit. It enters no
	// record and no grid cell, and never renders.
	for _, p := range s.pending {
		if g, ok := s.GameByID[p.GameID]; ok {
			unit := dayKey(g, modern)
			m := get(p.UserID)
			if _, played := m.days[unit]; !played {
				m.days[unit] = nil // a day with only pending picks is still played
			}
			m.pendingDays[unit] = true
		}
	}

	// Every member has a row; only those with picks in scope have records.
	var members []*member
	for _, u := range s.Members {
		m := get(u.ID)
		m.row.Name = u.Name
		m.finish(modern)
		members = append(members, m)
	}
	sort.SliceStable(members, func(i, j int) bool { return members[i].row.Name < members[j].row.Name })

	sec := MembersSection{Teams: allTeams(), DayWord: "Parlay"}
	if modern {
		sec.DayWord = "Game Day"
	}
	sec.Grids = []MemberGrid{{Key: "all", Label: "All"}, {Key: "spread", Label: "Spread"}, {Key: "ou", Label: "Over/under"}}
	for _, m := range members {
		sec.Rows = append(sec.Rows, m.row)
		if !m.graded {
			continue // the grid shows only members with graded picks in scope
		}
		all, spread, ou := GridRow{Name: m.row.Name}, GridRow{Name: m.row.Name}, GridRow{Name: m.row.Name}
		for _, team := range sec.Teams {
			sr, tr := recordOf(m.spreadTeams[team]), recordOf(m.totalTeams[team])
			spread.Cells = append(spread.Cells, GridCell{sr})
			ou.Cells = append(ou.Cells, GridCell{tr})
			all.Cells = append(all.Cells, GridCell{Record{sr.W + tr.W, sr.L + tr.L, sr.P + tr.P}})
		}
		sec.Grids[0].Rows = append(sec.Grids[0].Rows, all)
		sec.Grids[1].Rows = append(sec.Grids[1].Rows, spread)
		sec.Grids[2].Rows = append(sec.Grids[2].Rows, ou)
	}
	return sec
}

// dayKey is a pick's scoring unit: its game's Game Day from 2025, or its
// week's parlay category before.
func dayKey(g models.Game, modern bool) string {
	if modern {
		return GameDayKey(g)
	}
	return strconv.Itoa(g.Week) + "-" + string(models.CategorizeGameByDate(g.Date, g.Season, g.Week))
}

// finish works out the member's team picks and days hit once every pick is
// counted.
func (m *member) finish(modern bool) {
	for unit, picks := range m.days {
		points := models.CalculateParlayPoints(picks)
		if modern {
			points = models.CalculateDailyParlayPoints(picks)
		}
		m.row.DaysPlayed++
		if points > 0 && !m.pendingDays[unit] {
			m.row.DaysHit++
		}
	}

	var teams []TeamPicks
	for team, rec := range m.spreadTeams {
		teams = append(teams, TeamPicks{Team: team, Picks: rec.W + rec.L + rec.P, Rec: *rec})
	}
	sort.Slice(teams, func(i, j int) bool { return teams[i].Team < teams[j].Team })
	var qualified []TeamPicks
	for _, tp := range teams {
		if tp.Picks > m.row.MostPicked.Picks {
			m.row.MostPicked = tp
		}
		if tp.Rec.Decided() >= 3 {
			qualified = append(qualified, tp)
		}
	}
	if len(qualified) == 0 {
		return
	}
	// Highest Cover % first; more decided picks, then the team, break ties.
	sort.SliceStable(qualified, func(i, j int) bool {
		a, b := qualified[i].Rec, qualified[j].Rec
		if a.Pct() != b.Pct() {
			return a.Pct() > b.Pct()
		}
		return a.Decided() > b.Decided()
	})
	best := qualified[0]
	m.row.Best = &best
	if len(qualified) > 1 {
		worst := qualified[len(qualified)-1]
		m.row.Worst = &worst
	}
}

func recordOf(r *Record) Record {
	if r == nil {
		return Record{}
	}
	return *r
}

// teamRecord finds or starts a team's record in a by-team map.
func teamRecord(byTeam map[string]*Record, team string) *Record {
	team = Team(team)
	if byTeam[team] == nil {
		byTeam[team] = &Record{}
	}
	return byTeam[team]
}

// countSpread adds a graded spread pick to the member's records.
func (m *member) countSpread(p models.Pick, g models.Game) {
	margin := resultMargin(p.Result)
	r := &m.row
	r.Spread.Add(margin)
	if abbr, ok := models.TeamAbbreviation(p.TeamID); ok {
		teamRecord(m.spreadTeams, abbr).Add(margin)
	}
	homeID, _ := models.ESPNTeamID(g.Home)
	home := p.TeamID == homeID
	if home {
		r.Home.Add(margin)
	} else {
		r.Road.Add(margin)
	}
	if g.Odds != nil && g.Odds.Spread != 0 {
		if (g.Odds.Spread < 0) == home {
			r.Favorite.Add(margin)
		} else {
			r.Underdog.Add(margin)
		}
	}
}

// countTotal adds a graded over/under pick to the member's records.
func (m *member) countTotal(p models.Pick, g models.Game) {
	margin := resultMargin(p.Result)
	m.row.OverUnder.Add(margin)
	teamRecord(m.totalTeams, g.Home).Add(margin)
	teamRecord(m.totalTeams, g.Away).Add(margin)
	if p.TeamID == overTeamID {
		m.row.Over.Add(margin)
	} else {
		m.row.Under.Add(margin)
	}
}

// overTeamID is the team_id an over pick stores (98 is under).
const overTeamID = 99

// isTotalPick reports whether a pick is an over/under pick.
func isTotalPick(p models.Pick) bool {
	return models.DeterminePickTypeFromLegacyTeamID(p.TeamID) == models.PickTypeOverUnder
}

// resultMargin turns a graded pick's result into a Record margin.
func resultMargin(r models.PickResult) float64 {
	switch r {
	case models.PickResultWin:
		return 1
	case models.PickResultLoss:
		return -1
	}
	return 0
}
