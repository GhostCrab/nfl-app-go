package handlers

import (
	"context"
	"fmt"
	"html/template"
	"net/http"
	"nfl-app-go/config"
	"nfl-app-go/logging"
	"nfl-app-go/models"
	"nfl-app-go/services"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SSEClient is one open connection to /events.
type SSEClient struct {
	Channel chan string     // messages on their way to the browser
	Viewer  services.Viewer // who the connection's picks are filtered for

	sending sync.Mutex // numbers and queues one message at a time, so they arrive in number order
	lastID  uint64     // this connection's message numbers: 1, 2, 3...
}

// send gives a message the connection's next number and queues it for the
// browser. It never waits: when the queue is full the message is dropped and its
// number is used up, so the page sees a gap and refetches. It reports whether the
// message was queued.
func (c *SSEClient) send(eventType, data string) bool {
	c.sending.Lock()
	defer c.sending.Unlock()
	c.lastID++
	select {
	case c.Channel <- fmt.Sprintf("id: %d\nevent: %s\ndata: %s\n\n", c.lastID, eventType, data):
		return true
	default:
		logging.WithPrefix("SSE").Warnf("Client channel full, dropping message %d (%s) to %s", c.lastID, eventType, c.Viewer)
		return false
	}
}

// SSEHandler handles all Server-Sent Events functionality
type SSEHandler struct {
	templates       *template.Template
	gameService     services.GameService
	clubPicks       *services.ClubPicks          // every pick and Club Score sent is read here
	pickService     *services.PickService        // grades a game's picks
	memoryScorer    *services.MemoryParlayScorer // re-scores the week after grading
	sendingPicks    sync.Mutex                   // held by sendClubWeek
	sseClients      map[*SSEClient]bool
	clientsMutex    sync.RWMutex // Protects sseClients map
	heartbeatTicker *time.Ticker // Heartbeat timer
	stopHeartbeat   chan bool    // Channel to stop heartbeat
	config          *config.Config
}

// NewSSEHandler creates a new SSE handler
func NewSSEHandler(templates *template.Template, gameService services.GameService, cfg *config.Config) *SSEHandler {
	handler := &SSEHandler{
		templates:     templates,
		gameService:   gameService,
		sseClients:    make(map[*SSEClient]bool),
		stopHeartbeat: make(chan bool),
		config:        cfg,
	}

	// Start heartbeat goroutine
	handler.startHeartbeat()

	return handler
}

// SetServices gives the handler the club's picks to send, and the services that
// grade and score them when a game changes state.
func (h *SSEHandler) SetServices(clubPicks *services.ClubPicks, pickService *services.PickService, memoryScorer *services.MemoryParlayScorer) {
	h.clubPicks = clubPicks
	h.pickService = pickService
	h.memoryScorer = memoryScorer
}

// getClientCount returns the number of connected SSE clients (thread-safe)
func (h *SSEHandler) getClientCount() int {
	h.clientsMutex.RLock()
	defer h.clientsMutex.RUnlock()
	return len(h.sseClients)
}

// forEachClient safely iterates over SSE clients
func (h *SSEHandler) forEachClient(fn func(*SSEClient)) {
	h.clientsMutex.RLock()
	// Create a slice of clients to avoid holding the lock during iteration
	clients := make([]*SSEClient, 0, len(h.sseClients))
	for client := range h.sseClients {
		clients = append(clients, client)
	}
	h.clientsMutex.RUnlock()

	// Now iterate without holding the lock
	for _, client := range clients {
		fn(client)
	}
}

// SSEHandler handles Server-Sent Events for real-time game updates
func (h *SSEHandler) Handle(w http.ResponseWriter, r *http.Request) {
	viewer := viewerFromRequest(r)

	logger := logging.WithPrefix("SSE")
	logger.Infof("New client connected from %s as %s", r.RemoteAddr, viewer)

	// Set SSE headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Cache-Control")

	// Create a new client
	client := &SSEClient{
		Channel: make(chan string, 100), // Buffer for messages
		Viewer:  viewer,
	}

	// Add client to the map (thread-safe)
	h.clientsMutex.Lock()
	h.sseClients[client] = true
	h.clientsMutex.Unlock()

	defer func() {
		h.clientsMutex.Lock()
		delete(h.sseClients, client)
		h.clientsMutex.Unlock()
		// The channel stays open: a broadcast under way may still send to it, and
		// sending on a closed channel would stop the app.
		logger.Infof("Client disconnected (%s)", viewer)
	}()

	// Flusher for real-time streaming
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "SSE not supported", http.StatusInternalServerError)
		return
	}

	// Open the stream with a comment, which the browser ignores
	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	// Listen for messages
	for {
		select {
		case message := <-client.Channel:
			// Message is already in proper SSE format (id:/event:/data:)
			// Just write it directly to the response
			fmt.Fprint(w, message)
			flusher.Flush()

		case <-r.Context().Done():
			logger.Debugf("Client context cancelled (%s)", viewer)
			return
		}
	}
}

// HandleDatabaseChange processes database change events for SSE broadcasting
func (h *SSEHandler) HandleDatabaseChange(event services.ChangeEvent) {
	logger := logging.WithPrefix("SSE:DBChange")
	logger.Debugf("%s collection, GameID: %s, Season: %d, Week: %d, Operation: %s",
		event.Collection, event.GameID, event.Season, event.Week, event.Operation)

	// Handle game collection changes
	if event.Collection == "games" && event.GameID != "" {
		h.handleGameChange(event)
	}

	// Handle weekly_picks collection changes (actual pick submissions, not game-driven updates)
	if event.Collection == "weekly_picks" && event.UserID >= 0 {
		// Debug logging for troubleshooting
		isGameCompletion := h.isGameCompletionUpdate(event)
		logger.Debugf("Weekly picks change - UserID: %d, Operation: %s, IsGameCompletion: %t, UpdatedFields: %+v",
			event.UserID, event.Operation, isGameCompletion, event.UpdatedFields)

		// Only broadcast for genuine pick changes, not game-completion updates
		if !isGameCompletion {
			logger.Debugf("Broadcasting user section update for user %d", event.UserID)
			h.BroadcastPickUpdate(event.UserID, event.Season, event.Week)
		} else {
			logger.Debugf("Skipping game completion update for user %d", event.UserID)
		}
	}
}

// isGameCompletionUpdate determines if this change came from ProcessGameCompletion
// vs actual user pick submissions by checking if only pick result fields were updated
func (h *SSEHandler) isGameCompletionUpdate(event services.ChangeEvent) bool {
	// Check if this is an update operation with updated fields
	if event.Operation != "update" || event.UpdatedFields == nil {
		return false
	}

	// Check if only pick result fields were updated (indicates game completion processing)
	for fieldName := range event.UpdatedFields {
		// If any field other than pick results and timestamps was updated, this is likely a user change
		if fieldName != "updated_at" && !strings.Contains(fieldName, "picks.") && !strings.Contains(fieldName, ".result") {
			return false
		}
	}

	// If we only see pick result updates, this is likely from game completion processing
	hasPickResultUpdate := false
	for fieldName := range event.UpdatedFields {
		if strings.Contains(fieldName, "picks.") && strings.Contains(fieldName, ".result") {
			hasPickResultUpdate = true
			break
		}
	}

	return hasPickResultUpdate
}

// BroadcastToAllClients sends every open connection the same message, whoever its
// viewer is, so it never carries picks: those go through sendClubWeek.
func (h *SSEHandler) BroadcastToAllClients(eventType, data string) {
	clientCount := h.getClientCount()
	if clientCount == 0 {
		return
	}

	data = compactHTMLForSSE(data)
	sentCount := 0
	h.forEachClient(func(client *SSEClient) {
		if client.send(eventType, data) {
			sentCount++
		}
	})
	logging.WithPrefix("SSE").Debugf("Broadcasted %s to %d/%d clients", eventType, sentCount, clientCount)
}

// startHeartbeat starts sending periodic heartbeat messages
func (h *SSEHandler) startHeartbeat() {
	h.heartbeatTicker = time.NewTicker(30 * time.Second) // Heartbeat every 30 seconds

	go func() {
		for {
			select {
			case <-h.heartbeatTicker.C:
				h.sendHeartbeat()
			case <-h.stopHeartbeat:
				h.heartbeatTicker.Stop()
				return
			}
		}
	}()
}

// sendHeartbeat sends a heartbeat message to all connected clients
func (h *SSEHandler) sendHeartbeat() {
	logger := logging.WithPrefix("SSE:Heartbeat")

	clientCount := h.getClientCount()
	if clientCount == 0 {
		return
	}

	h.BroadcastToAllClients("heartbeat", "keep-alive")

	logger.Debugf("Sent heartbeat to %d clients", clientCount)
}

// Stop stops the heartbeat timer (cleanup method)
func (h *SSEHandler) Stop() {
	if h.stopHeartbeat != nil {
		close(h.stopHeartbeat)
	}
	if h.heartbeatTicker != nil {
		h.heartbeatTicker.Stop()
	}
}

// handleGameChange sends what a changed game changes on open dashboards: its row,
// and the picks on it. A new state also grades those picks and re-scores the week
// first, so that what is sent carries the results.
func (h *SSEHandler) handleGameChange(event services.ChangeEvent) {
	logger := logging.WithPrefix("SSE:GameChange")

	gameID, err := strconv.Atoi(event.GameID)
	if err != nil {
		logger.Errorf("Invalid game ID: %s", event.GameID)
		return
	}
	game, err := h.gameService.GetGameByID(gameID)
	if err != nil {
		logger.Errorf("Error fetching game %d: %v", gameID, err)
		return
	}
	h.broadcastGameRow(game)

	_, newState := event.UpdatedFields["state"]
	_, moved := event.UpdatedFields["date"]
	added := len(event.UpdatedFields) == 0
	if newState {
		h.gradeGame(game)
	}
	if newState || moved || added {
		// Each of these can reveal the game's picks, or hide them again, so a
		// page may have rows to gain or lose: send whole sections.
		_ = h.BroadcastPickSections(game.Season, game.Week)
		return
	}
	h.broadcastPickItems(game)
}

// broadcastGameRow sends every open dashboard a game's row in the games column. It
// carries no picks.
func (h *SSEHandler) broadcastGameRow(game *models.Game) {
	html := &strings.Builder{}
	templateData := struct {
		*models.Game
		DisplayIDTooltips bool
	}{
		Game:              game,
		DisplayIDTooltips: h.config != nil && h.config.App.DisplayIDTooltips,
	}
	if err := h.templates.ExecuteTemplate(html, "game-row-update", templateData); err != nil {
		logging.WithPrefix("SSE").Errorf("Error rendering game-row-update template for game %d: %v", game.ID, err)
		return
	}
	h.BroadcastToAllClients("game-state-update", html.String())
}

// sendClubWeek sends each open connection what render makes of a week's picks as
// that connection's viewer may see them now. Every update carrying picks or Club
// Scores goes out through it. Connections whose viewers are equal share one read
// and one render, which reach nobody else. render returns "" when there is
// nothing to send. If the picks can't be judged or rendered for a viewer, that
// viewer is sent nothing, and sendClubWeek returns the error once it has served
// the others.
func (h *SSEHandler) sendClubWeek(eventType string, season, week int, render func(services.Viewer, *services.ClubWeek) (string, error)) error {
	if h.clubPicks == nil {
		return fmt.Errorf("no club picks to send %s from", eventType)
	}
	logger := logging.WithPrefix("SSE")

	// One at a time, so an update read earlier never arrives after, and undoes,
	// one read later.
	h.sendingPicks.Lock()
	defer h.sendingPicks.Unlock()

	connections := make(map[services.Viewer][]*SSEClient)
	h.forEachClient(func(client *SSEClient) {
		connections[client.Viewer] = append(connections[client.Viewer], client)
	})

	var failed error
	for viewer, clients := range connections {
		clubWeek, err := h.clubPicks.Week(context.Background(), viewer, season, week)
		if err != nil {
			logger.Errorf("Sending no %s for season %d week %d to %s: %v", eventType, season, week, viewer, err)
			failed = err
			continue
		}
		html, err := render(viewer, clubWeek)
		if err != nil {
			logger.Errorf("Rendering %s for season %d week %d for %s: %v", eventType, season, week, viewer, err)
			failed = err
			continue
		}
		if html == "" {
			continue
		}
		html = compactHTMLForSSE(html)
		for _, client := range clients {
			client.send(eventType, html)
		}
	}
	return failed
}

// renderPickSections renders the picks sections of the members keep accepts, as
// out-of-band swaps for a dashboard showing that week. A section's id carries its
// season and week, so a page showing another week ignores it.
func (h *SSEHandler) renderPickSections(viewer services.Viewer, club *services.ClubWeek, keep func(memberID int) bool) (string, error) {
	html := &strings.Builder{}
	for _, entry := range club.Members {
		if !keep(entry.UserID) {
			continue
		}
		if err := h.templates.ExecuteTemplate(html, "user-picks-block", map[string]interface{}{
			"UserPicks":     entry,
			"Games":         club.Games,
			"IsCurrentUser": viewer.Is(entry.UserID),
			"Season":        club.Season,
			"Week":          club.Week,
			"UseOOBSwap":    true,
		}); err != nil {
			return "", err
		}
	}
	return html.String(), nil
}

// BroadcastPickUpdate sends one member's picks section for a week, after they
// saved picks.
func (h *SSEHandler) BroadcastPickUpdate(userID, season, week int) {
	_ = h.sendClubWeek("user-section-updated", season, week, func(viewer services.Viewer, club *services.ClubWeek) (string, error) {
		return h.renderPickSections(viewer, club, func(memberID int) bool { return memberID == userID })
	})
}

// BroadcastPickSections sends every member's picks section for a week, after
// something that can reveal picks or hide them: a Reveal Time, or a game's change
// of state or start time. An error means some open dashboards were sent nothing.
func (h *SSEHandler) BroadcastPickSections(season, week int) error {
	return h.sendClubWeek("user-section-updated", season, week, func(viewer services.Viewer, club *services.ClubWeek) (string, error) {
		return h.renderPickSections(viewer, club, func(int) bool { return true })
	})
}

// broadcastPickItems sends the rows of the picks on one game, after a change to
// its score or clock.
func (h *SSEHandler) broadcastPickItems(game *models.Game) {
	_ = h.sendClubWeek("pick-item-updated", game.Season, game.Week, func(_ services.Viewer, club *services.ClubWeek) (string, error) {
		html := &strings.Builder{}
		for _, entry := range club.Members {
			for _, pick := range entry.Picks {
				if pick.GameID != game.ID {
					continue
				}
				if err := h.templates.ExecuteTemplate(html, "pick-item-update", map[string]interface{}{
					"Pick":          pick,
					"Games":         club.Games,
					"IsCurrentUser": false, // the template shows everyone's rows alike
				}); err != nil {
					return "", err
				}
			}
		}
		return html.String(), nil
	})
}

// BroadcastParlayScoreUpdate sends the Club Scores of a week, every member
// included. Their id carries the season and week, so a page showing another week
// ignores them.
func (h *SSEHandler) BroadcastParlayScoreUpdate(season, week int) {
	_ = h.sendClubWeek("parlay-scores-updated", season, week, func(_ services.Viewer, club *services.ClubWeek) (string, error) {
		html := &strings.Builder{}
		err := h.templates.ExecuteTemplate(html, "club-scores-block", map[string]interface{}{
			"UserPicks":  club.Members,
			"Season":     club.Season,
			"Week":       club.Week,
			"UseOOBSwap": true,
		})
		return html.String(), err
	})
}

// gradeGame gives the picks on a game that changed state their results: graded
// when it has settled (void when it was called off), pending otherwise. Then it
// re-scores the week and sends the Club Scores.
func (h *SSEHandler) gradeGame(game *models.Game) {
	logger := logging.WithPrefix("SSE:GameStateChange")
	ctx := context.Background()

	if h.memoryScorer == nil || h.pickService == nil {
		logger.Warn("Memory scorer or pick service not available")
		return
	}
	logger.Infof("Game %d is now %s (season %d, week %d): updating its pick results", game.ID, game.State, game.Season, game.Week)

	if game.IsSettled() {
		if err := h.pickService.ProcessGameCompletion(ctx, game); err != nil {
			logger.Errorf("Failed to process %s game %d: %v", game.State, game.ID, err)
		}
	} else if err := h.pickService.ResetPickResultsForGame(ctx, game); err != nil {
		logger.Errorf("Failed to reset pick results for game %d: %v", game.ID, err)
	}

	if err := h.memoryScorer.CalculateAndStoreWeekScores(ctx, game.Season, game.Week); err != nil {
		logger.Errorf("Failed to re-score season %d week %d: %v", game.Season, game.Week, err)
		return
	}
	h.BroadcastParlayScoreUpdate(game.Season, game.Week)
}

func compactHTMLForSSE(data string) string {
	// Remove newlines and extra spaces between tags, but preserve content spaces
	lines := strings.Split(data, "\n")
	var cleaned []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}

	// Join with spaces to preserve readability
	joined := strings.Join(cleaned, " ")

	// Remove spaces between adjacent tags only
	re := regexp.MustCompile(`>\s+<`)
	return re.ReplaceAllString(joined, "><")
}
