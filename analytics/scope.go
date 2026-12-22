package analytics

import (
	"sort"
	"strconv"
	"time"

	"nfl-app-go/models"
)

// Inputs is what the handler loads for one moment.
type Inputs struct {
	Moment Moment
	Now    time.Time
	// Games by season: the moment's season and the two before it (past
	// meetings reach back two seasons; week 1 records use last season).
	Games map[int][]models.Game
	// Picks are the record season's picks (Moment.RecordSeason), any result,
	// that a Visitor may see (the handler reads them from services.ClubPicks).
	Picks   []models.Pick
	Members []models.User
	// TeamSort is the teams table's ?sort= value (teams.go).
	TeamSort string
}

// Scope is everything one Going into Week moment covers, shared by every
// section of the page. Sections read it and compute their own figures.
type Scope struct {
	Moment Moment
	Now    time.Time

	// SeasonGames is the moment's season, every week, in kickoff order.
	SeasonGames []models.Game
	// WeekGames is the moment's week, in kickoff order; none at Season Final.
	WeekGames []models.Game
	// RecordGames are the graded games records count (completed, with a
	// Locked Line): RecordSeason's weeks that CountsWeek allows.
	RecordGames []models.Game
	// PrevSeasonGames is the season before the moment's, every week.
	PrevSeasonGames []models.Game
	// History is the moment's season and the two before it, in kickoff order,
	// for past meetings.
	History []models.Game

	// Picks are club picks on RecordGames' weeks that are graded: a win, loss
	// or push, or a Void once its game's posted start has passed. Pending
	// picks are never here, so nothing shows a pick before its Reveal Time.
	// Records leave Void out; Game Days count it like a push.
	Picks []models.Pick
	// pending are the club's pending picks on RecordGames' weeks whose game's
	// posted start has passed, so each is past its Reveal Time. They are kept
	// only so a pending pick can hold its Game Day back from Game Days hit
	// until it is graded (BuildMembers). Unexported so no template can reach
	// them: they never render and enter no record.
	pending []models.Pick
	// GameByID finds a pick's game among RecordSeason's games.
	GameByID map[int]models.Game
	Members  []models.User
	// TeamSort is the teams table's sort key as requested; BuildTeams
	// falls back to cover % for anything it doesn't know.
	TeamSort string
}

// NewScope cuts the inputs down to the moment.
func NewScope(in Inputs) Scope {
	m := in.Moment
	s := Scope{Moment: m, Now: in.Now, Members: in.Members, GameByID: map[int]models.Game{}, TeamSort: in.TeamSort}

	s.SeasonGames = byKickoff(in.Games[m.Season])
	s.PrevSeasonGames = byKickoff(in.Games[m.Season-1])
	s.History = byKickoff(append(append(append([]models.Game{}, in.Games[m.Season-2]...), in.Games[m.Season-1]...), in.Games[m.Season]...))
	if !m.Final {
		for _, g := range s.SeasonGames {
			if g.Week == m.Week {
				s.WeekGames = append(s.WeekGames, g)
			}
		}
	}
	for _, g := range in.Games[m.RecordSeason()] {
		s.GameByID[g.ID] = g
		if Graded(g) && m.CountsWeek(g.Week) {
			s.RecordGames = append(s.RecordGames, g)
		}
	}
	s.RecordGames = byKickoff(s.RecordGames)

	for _, p := range in.Picks {
		g, ok := s.GameByID[p.GameID]
		if !ok || !m.CountsWeek(g.Week) {
			continue
		}
		started := g.Date.Before(in.Now)
		switch p.Result {
		case models.PickResultWin, models.PickResultLoss, models.PickResultPush:
			s.Picks = append(s.Picks, p)
		case models.PickResultVoid:
			if started {
				s.Picks = append(s.Picks, p)
			}
		default: // pending
			if started {
				s.pending = append(s.pending, p)
			}
		}
	}
	return s
}

// RecordsLabel says which games the records count: "Last season · 2025
// final", "2026 weeks 1–4", "2026 week 1" or "2026 final".
func (s Scope) RecordsLabel() string {
	m := s.Moment
	switch {
	case m.LastSeasonRecords():
		return "Last season · " + strconv.Itoa(m.Season-1) + " final"
	case m.Final:
		return strconv.Itoa(m.Season) + " final"
	case m.Week == 2:
		return strconv.Itoa(m.Season) + " week 1"
	}
	return strconv.Itoa(m.Season) + " weeks 1–" + strconv.Itoa(m.Week-1)
}

func byKickoff(games []models.Game) []models.Game {
	out := append([]models.Game{}, games...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date.Before(out[j].Date) })
	return out
}
