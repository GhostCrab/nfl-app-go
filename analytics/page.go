package analytics

import "nfl-app-go/models"

// Page is everything the Analytics page renders for one moment. Each section
// is built in its own file from the shared Scope, and rendered by its own
// template block in templates/partials/analytics_<section>.html.
type Page struct {
	Moment       Moment
	Prev, Next   *Moment  // ‹ and ›; nil at the first season with data and at the latest moment
	Seasons      []int    // the season dropdown, oldest first
	Weeks        []Moment // the week dropdown: the season's moments up to the latest
	RecordsLabel string   // which games the records count, e.g. "2026 weeks 1–4"

	Games   GamesSection   // games.go
	Teams   TeamsSection   // teams.go
	Members MembersSection // members.go
	Trends  TrendsSection  // trends.go
}

// BuildPage builds every section for the scope's moment. latest is the
// furthest moment members may reach (DefaultMoment).
func BuildPage(s Scope, currentSeason int, latest Moment) Page {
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
	if m, ok := s.Moment.Next(latest); ok {
		p.Next = &m
	}
	p.Weeks = SeasonMoments(s.Moment.Season, latest)
	return p
}
