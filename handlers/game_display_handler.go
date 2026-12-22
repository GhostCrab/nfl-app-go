package handlers

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"nfl-app-go/config"
	"nfl-app-go/logging"
	"nfl-app-go/middleware"
	"nfl-app-go/models"
	"nfl-app-go/services"
	"strconv"
	"time"
)

// GameDisplayHandler handles game listing and display functionality
// This handler renders the full dashboard view with games, picks, and user data
type GameDisplayHandler struct {
	templates   *template.Template
	gameService services.GameService
	clubPicks   *services.ClubPicks // nil in demo mode, which has no picks
	config      *config.Config
}

// NewGameDisplayHandler creates a new game display handler
func NewGameDisplayHandler(templates *template.Template, gameService services.GameService, cfg *config.Config) *GameDisplayHandler {
	return &GameDisplayHandler{
		templates:   templates,
		gameService: gameService,
		config:      cfg,
	}
}

// SetClubPicks gives the dashboard the club's picks. Without it, as in demo
// mode, it shows games only.
func (h *GameDisplayHandler) SetClubPicks(clubPicks *services.ClubPicks) {
	h.clubPicks = clubPicks
}

// GetGames handles the main games display page
// This endpoint renders the full dashboard with games, picks, and user data
func (h *GameDisplayHandler) GetGames(w http.ResponseWriter, r *http.Request) {
	logger := logging.WithPrefix("GameDisplay")
	logger.Debugf("HTTP: %s %s from %s", r.Method, r.URL.Path, r.RemoteAddr)

	// Parse query parameters for week filtering
	seasonStr := r.URL.Query().Get("season")
	weekStr := r.URL.Query().Get("week")

	var season int
	var err error

	// Default to current season
	season = h.config.App.CurrentSeason
	if seasonStr != "" {
		if s, err := strconv.Atoi(seasonStr); err == nil && models.IsSeasonWithData(s, h.config.App.CurrentSeason) {
			season = s
		}
	}

	// Get all games for season to determine current week
	allGames, err := h.gameService.GetGamesBySeason(season)
	if err != nil {
		logger.Errorf("Error fetching games for season %d: %v", season, err)
		http.Error(w, "Unable to fetch games", http.StatusInternalServerError)
		return
	}

	// Determine current week
	currentWeek := 0
	if weekStr != "" {
		if w, err := strconv.Atoi(weekStr); err == nil {
			currentWeek = w
		}
	}
	if currentWeek == 0 {
		currentWeek = h.getCurrentWeek(allGames)
		logger.Infof("Auto-detected current week: %d", currentWeek)
	}

	// Filter games by the determined current week
	filteredGames := make([]models.Game, 0)
	for _, game := range allGames {
		if game.Week == currentWeek {
			filteredGames = append(filteredGames, game)
		}
	}
	games := filteredGames

	// Sort games chronologically by kickoff time
	sortGamesByKickoffTime(games)

	// Get current user from context (if authenticated)
	user := middleware.GetUserFromContext(r)

	// Generate week list (1-18 for regular season)
	weeks := generateWeekList()

	// The picks this viewer may see. If they can't be judged, the page shows none.
	viewer := viewerFromRequest(r)
	var userPicks []*models.UserPicks
	picksUnavailable := false // stays false in demo mode, which has no picks to show
	if h.clubPicks == nil {
		logger.Warn("No club picks available")
	} else if clubWeek, err := h.clubPicks.Week(r.Context(), viewer, season, currentWeek); err != nil {
		logger.Errorf("Showing no picks for week %d, season %d: %v", currentWeek, season, err)
		picksUnavailable = true
	} else {
		userPicks = clubWeek.Members
	}

	data := struct {
		Games             []models.Game
		Title             string
		User              *models.User
		UserPicks         []*models.UserPicks
		PicksUnavailable  bool
		Weeks             []int
		CurrentWeek       int
		CurrentSeason     int
		FirstSeason       int
		LastSeason        int
		DisplayIDTooltips bool
		IsAdminMode       bool
	}{
		Games:             games,
		Title:             fmt.Sprintf("PC '%d - Dashboard", season%100),
		User:              user,
		UserPicks:         userPicks,
		PicksUnavailable:  picksUnavailable,
		Weeks:             weeks,
		CurrentWeek:       currentWeek,
		CurrentSeason:     season,
		FirstSeason:       models.FirstSeasonWithData,
		LastSeason:        h.config.App.CurrentSeason,
		DisplayIDTooltips: h.config != nil && h.config.App.DisplayIDTooltips,
		IsAdminMode:       viewer.InAdminMode(),
	}

	// Check if this is an HTMX request
	isHTMXRequest := r.Header.Get("HX-Request") == "true"

	var templateName string
	var contentType string

	if isHTMXRequest {
		// HTMX request - return only the dashboard content
		templateName = "dashboard-content"
		contentType = "text/html; charset=utf-8"
		logger.Infof("Serving HTMX partial content for week %d, season %d", currentWeek, season)
	} else {
		// Regular request - return full page
		templateName = "dashboard.html"
		contentType = "text/html; charset=utf-8"
		logger.Infof("Serving full dashboard page for week %d, season %d", currentWeek, season)
	}

	// Set content type
	w.Header().Set("Content-Type", contentType)

	// Execute the appropriate template
	err = h.templates.ExecuteTemplate(w, templateName, data)
	if err != nil {
		logger.Errorf("Template error (%s): %v", templateName, err)
		http.Error(w, "Error rendering page", http.StatusInternalServerError)
		return
	}

	logger.Debugf("Successfully served %s for season %d, week %d", templateName, season, currentWeek)
}

// GetGamesAPI provides JSON API access to games data
// This endpoint is used by JavaScript clients and mobile applications
func (h *GameDisplayHandler) GetGamesAPI(w http.ResponseWriter, r *http.Request) {
	logger := logging.WithPrefix("GameDisplay")
	logger.Debug("GetGamesAPI called")

	// Set JSON content type
	w.Header().Set("Content-Type", "application/json")

	// Parse query parameters
	seasonStr := r.URL.Query().Get("season")
	weekStr := r.URL.Query().Get("week")

	var season, week int
	var err error

	// Parse season
	if seasonStr != "" {
		season, err = strconv.Atoi(seasonStr)
		if err != nil {
			logger.Warnf("Invalid season in API: %s", seasonStr)
			http.Error(w, `{"error":"Invalid season parameter"}`, http.StatusBadRequest)
			return
		}
	} else {
		season = time.Now().Year()
		if time.Now().Month() < time.March {
			season--
		}
	}

	// Parse week
	if weekStr != "" {
		week, err = strconv.Atoi(weekStr)
		if err != nil {
			logger.Warnf("Invalid week in API: %s", weekStr)
			http.Error(w, `{"error":"Invalid week parameter"}`, http.StatusBadRequest)
			return
		}
	} else {
		allGames, err := h.gameService.GetGamesBySeason(season)
		if err != nil {
			logger.Errorf("Error getting games for API current week: %v", err)
			http.Error(w, `{"error":"Error retrieving games"}`, http.StatusInternalServerError)
			return
		}
		week = h.getCurrentWeek(allGames)
	}

	// Get games data
	allGames, err := h.gameService.GetGamesBySeason(season)
	if err != nil {
		logger.Errorf("Error getting games for API season %d: %v", season, err)
		http.Error(w, `{"error":"Error retrieving games"}`, http.StatusInternalServerError)
		return
	}

	// Filter games by week
	games := make([]models.Game, 0)
	for _, game := range allGames {
		if game.Week == week {
			games = append(games, game)
		}
	}

	// Sort games chronologically
	sortGamesByKickoffTime(games)

	// Create API response
	response := struct {
		Games  []models.Game `json:"games"`
		Season int           `json:"season"`
		Week   int           `json:"week"`
		Count  int           `json:"count"`
	}{
		Games:  games,
		Season: season,
		Week:   week,
		Count:  len(games),
	}

	// Encode and send JSON response
	if err := json.NewEncoder(w).Encode(response); err != nil {
		logger.Errorf("Error encoding games API response: %v", err)
		http.Error(w, `{"error":"Error encoding response"}`, http.StatusInternalServerError)
	}
}

// getCurrentWeek determines which week the dashboard should open on.
// It uses the real schedule, rolling forward once a week's games have finished
// so people land on the week they are picking next.
func (h *GameDisplayHandler) getCurrentWeek(games []models.Game) int {
	season := time.Now().Year()
	if len(games) > 0 {
		season = games[0].Season
	}
	return models.CurrentWeekOrFallback(season, time.Now())
}

// generateWeekList creates a list of weeks 1-18 for template rendering
func generateWeekList() []int {
	weeks := make([]int, 18)
	for i := 0; i < 18; i++ {
		weeks[i] = i + 1
	}
	return weeks
}
