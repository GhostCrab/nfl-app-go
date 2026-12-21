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
// any result. The page counts graded ones, and pending ones only to hold a
// Game Day back from Game Days hit until they are graded.
type AnalyticsPicks interface {
	GetPicksForAnalytics(ctx context.Context, season int) ([]models.Pick, error)
}

// AnalyticsMembers lists the club members.
type AnalyticsMembers interface {
	GetAllUsers() ([]models.User, error)
}

// AnalyticsVisibility is the site's pick visibility filter
// (services.PickVisibilityService), which every club pick passes before the
// page counts it.
type AnalyticsVisibility interface {
	FilterVisibleUserPicks(ctx context.Context, userPicks []*models.UserPicks, season, week, viewingUserID int) ([]*models.UserPicks, error)
}

// AnalyticsHandler serves /analytics: NFL team and club records Going into
// Week. The figures come from the analytics package.
type AnalyticsHandler struct {
	templates     *template.Template
	games         AnalyticsGames
	picks         AnalyticsPicks
	members       AnalyticsMembers
	visibility    AnalyticsVisibility
	currentSeason int
	now           func() time.Time
}

// NewAnalyticsHandler creates the Analytics page handler.
func NewAnalyticsHandler(templates *template.Template, games AnalyticsGames, picks AnalyticsPicks, members AnalyticsMembers, visibility AnalyticsVisibility, currentSeason int) *AnalyticsHandler {
	return &AnalyticsHandler{templates: templates, games: games, picks: picks, members: members, visibility: visibility, currentSeason: currentSeason, now: time.Now}
}

// SetClock replaces the handler's clock (tests).
func (h *AnalyticsHandler) SetClock(now func() time.Time) { h.now = now }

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
		picks, err := h.picks.GetPicksForAnalytics(r.Context(), season)
		if err != nil {
			fail("picks", err)
			return
		}
		if in.Picks, err = h.visiblePicks(r.Context(), picks, in.Games[season], season); err != nil {
			fail("pick visibility", err)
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

// visiblePicks passes a season's club picks through the visibility filter, one
// week at a time, for no particular member (-1): every visitor sees the same
// page. The analytics package also keeps only picks past their game's posted
// start, so the filter is a second guard. A pick is filed under its game's
// week; a pick on a game not in games is dropped, as the page can't place it.
func (h *AnalyticsHandler) visiblePicks(ctx context.Context, picks []models.Pick, games []models.Game, season int) ([]models.Pick, error) {
	weekOf := make(map[int]int, len(games))
	for _, g := range games {
		weekOf[g.ID] = g.Week
	}
	byWeek := map[int]map[int][]models.Pick{} // week, then member
	for _, p := range picks {
		week, ok := weekOf[p.GameID]
		if !ok {
			continue
		}
		if byWeek[week] == nil {
			byWeek[week] = map[int][]models.Pick{}
		}
		byWeek[week][p.UserID] = append(byWeek[week][p.UserID], p)
	}
	var out []models.Pick
	for week, members := range byWeek {
		userPicks := make([]*models.UserPicks, 0, len(members))
		for id, ps := range members {
			userPicks = append(userPicks, &models.UserPicks{UserID: id, Picks: ps})
		}
		visible, err := h.visibility.FilterVisibleUserPicks(ctx, userPicks, season, week, -1)
		if err != nil {
			return nil, err
		}
		for _, v := range visible {
			out = append(out, v.Picks...)
		}
	}
	return out, nil
}
