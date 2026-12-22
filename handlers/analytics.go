package handlers

import (
	"context"
	"html/template"
	"net/http"
	"time"

	"nfl-app-go/analytics"
	"nfl-app-go/logging"
	"nfl-app-go/middleware"
	"nfl-app-go/models"
	"nfl-app-go/services"
)

// AnalyticsGames is the games the Analytics page reads, one season at a time.
type AnalyticsGames interface {
	GetGamesBySeason(season int) ([]models.Game, error)
}

// AnalyticsPicks is the club picks the Analytics page reads (services.ClubPicks):
// a season's picks that viewer may see now, any result. The page counts graded
// ones, and pending ones only to hold a Game Day back from Game Days hit until
// they are graded.
type AnalyticsPicks interface {
	Season(ctx context.Context, viewer services.Viewer, season int) ([]models.Pick, error)
}

// AnalyticsMembers lists the club members.
type AnalyticsMembers interface {
	GetAllUsers() ([]models.User, error)
}

// AnalyticsHandler serves /analytics: NFL team and club records Going into
// Week. The figures come from the analytics package.
type AnalyticsHandler struct {
	templates     *template.Template
	games         AnalyticsGames
	picks         AnalyticsPicks
	members       AnalyticsMembers
	currentSeason int
	now           func() time.Time
}

// NewAnalyticsHandler creates the Analytics page handler. now is its clock:
// time.Now in main, a fixed moment in tests.
func NewAnalyticsHandler(templates *template.Template, games AnalyticsGames, picks AnalyticsPicks, members AnalyticsMembers, currentSeason int, now func() time.Time) *AnalyticsHandler {
	return &AnalyticsHandler{templates: templates, games: games, picks: picks, members: members, currentSeason: currentSeason, now: now}
}

// ShowAnalytics renders the page for the ?season=&week= moment (week "1".."18"
// or "final"), defaulting to the current week. A moment past the current week
// (or Season Final of a season still being played) shows the current week. HTMX navigation gets the same
// full page and selects #analytics-root from it.
func (h *AnalyticsHandler) ShowAnalytics(w http.ResponseWriter, r *http.Request) {
	logger := logging.WithPrefix("Analytics")
	now := h.now()
	fail := func(what string, err error) {
		logger.Errorf("loading %s: %v", what, err)
		http.Error(w, "Error loading analytics", http.StatusInternalServerError)
	}

	current, err := h.games.GetGamesBySeason(h.currentSeason)
	if err != nil {
		fail("games", err)
		return
	}
	def := analytics.DefaultMoment(h.currentSeason, current, now)
	moment := analytics.ParseMoment(r.URL.Query().Get("season"), r.URL.Query().Get("week"), h.currentSeason, def)

	in := analytics.Inputs{Moment: moment, Now: now, Games: map[int][]models.Game{}}
	in.TeamSort = r.URL.Query().Get("sort")
	for _, season := range []int{moment.Season, moment.Season - 1, moment.Season - 2} {
		switch {
		case season == h.currentSeason:
			in.Games[season] = current
		case models.IsSeasonWithData(season, h.currentSeason):
			if in.Games[season], err = h.games.GetGamesBySeason(season); err != nil {
				fail("games", err)
				return
			}
		}
	}
	if season := moment.RecordSeason(); models.IsSeasonWithData(season, h.currentSeason) {
		// The page is the same for everyone, so it reads as a Visitor. The
		// analytics package keeps only picks past their game's posted start,
		// which is a second guard.
		if in.Picks, err = h.picks.Season(r.Context(), services.Viewer{}, season); err != nil {
			fail("picks", err)
			return
		}
	}
	if in.Members, err = h.members.GetAllUsers(); err != nil {
		fail("members", err)
		return
	}

	data := struct {
		Title string
		User  *models.User
		Page  analytics.Page
	}{
		Title: "Analytics",
		User:  middleware.GetUserFromContext(r),
		Page:  analytics.BuildPage(analytics.NewScope(in), h.currentSeason, def),
	}
	if err := h.templates.ExecuteTemplate(w, "analytics-page", data); err != nil {
		logger.Errorf("template: %v", err)
		http.Error(w, "Error rendering analytics", http.StatusInternalServerError)
	}
}
