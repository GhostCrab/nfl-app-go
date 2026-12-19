package analytics

import "nfl-app-go/models"

// Page is everything the Analytics page renders for one moment. Each section
// is built in its own file from the shared Scope, and rendered by its own
// template block in templates/partials/analytics_<section>.html.
type Page struct {
	Moment       Moment
	Prev, Next   *Moment // ‹ and ›; nil at the ends of the seasons with data
	Seasons      []int   // the season dropdown, oldest first
	Weeks        []Moment
	RecordsLabel string // which games the records count, e.g. "2026 weeks 1–4"

	Games   GamesSection   // games.go
	Teams   TeamsSection   // teams.go
	Members MembersSection // members.go
	Trends  TrendsSection  // trends.go
}

// BuildPage builds every section for the scope's moment.
func BuildPage(s Scope, currentSeason int) Page {
	p := Page{
		Moment:       s.Moment,
		Seasons:      models.SeasonsWithData(currentSeason),
		RecordsLabel: s.RecordsLabel(),
		Games:        BuildGames(s),
		Teams:        BuildTeams(s),
		Members:      BuildMembers(s),
		Trends:       BuildTrends(s),
	}
	if m, ok := s.Moment.Prev(currentSeason); ok {
		p.Prev = &m
	}
	if m, ok := s.Moment.Next(currentSeason); ok {
		p.Next = &m
	}
	for w := 1; w <= LastWeek; w++ {
		p.Weeks = append(p.Weeks, Moment{Season: s.Moment.Season, Week: w})
	}
	p.Weeks = append(p.Weeks, Moment{Season: s.Moment.Season, Final: true})
	return p
}
