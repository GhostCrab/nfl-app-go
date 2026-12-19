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
)

// AnalyticsGames is the games the Analytics page reads, one season at a time.
type AnalyticsGames interface {
	GetGamesBySeason(season int) ([]models.Game, error)
}

// AnalyticsPicks is the club picks the Analytics page reads: a season's picks,
// any result. The page keeps graded ones only.
type AnalyticsPicks interface {
	GetPicksForAnalytics(ctx context.Context, season int) ([]models.Pick, error)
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

// NewAnalyticsHandler creates the Analytics page handler.
func NewAnalyticsHandler(templates *template.Template, games AnalyticsGames, picks AnalyticsPicks, members AnalyticsMembers, currentSeason int) *AnalyticsHandler {
	return &AnalyticsHandler{templates: templates, games: games, picks: picks, members: members, currentSeason: currentSeason, now: time.Now}
}

// SetClock replaces the handler's clock (tests).
func (h *AnalyticsHandler) SetClock(now func() time.Time) { h.now = now }

// ShowAnalytics renders the page for the ?season=&week= moment (week "1".."18"
// or "final"), defaulting to the current week. HTMX navigation gets the same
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
	if models.IsSeasonWithData(moment.RecordSeason(), h.currentSeason) {
		if in.Picks, err = h.picks.GetPicksForAnalytics(r.Context(), moment.RecordSeason()); err != nil {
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
		Page:  analytics.BuildPage(analytics.NewScope(in), h.currentSeason),
	}
	if err := h.templates.ExecuteTemplate(w, "analytics-page", data); err != nil {
		logger.Errorf("template: %v", err)
		http.Error(w, "Error rendering analytics", http.StatusInternalServerError)
	}
}
