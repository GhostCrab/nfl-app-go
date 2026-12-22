package handlers

import (
	"context"
	"fmt"
	"html/template"
	"net/http"
	"nfl-app-go/config"
	"nfl-app-go/database"
	"nfl-app-go/logging"
	"nfl-app-go/middleware"
	"nfl-app-go/models"
	"nfl-app-go/services"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// SSEClient represents a connected SSE client with user context
type SSEClient struct {
	Channel chan string
	UserID  int
}

// SSEMessage represents a queued SSE message with ordering and targeting info
type SSEMessage struct {
	EventType    string
	Data         string
	Reserved     uint64     // Pre-reserved message ID
	TargetClient *SSEClient // nil = broadcast to all clients
}

// SSEHandler handles all Server-Sent Events functionality
type SSEHandler struct {
	templates         *template.Template
	gameService       services.GameService
	pickService       *services.PickService
	authService       *services.AuthService
	visibilityService *services.PickVisibilityService
	memoryScorer      *services.MemoryParlayScorer
	userRepo          *database.MongoUserRepository // Added for BroadcastPickUpdate fix
	sseClients        map[*SSEClient]bool
	clientsMutex      sync.RWMutex    // Protects sseClients map
	messageCounter    uint64          // Atomic counter for message sequencing
	messageQueue      chan SSEMessage // Ordered message queue
	heartbeatTicker   *time.Ticker    // Heartbeat timer
	stopHeartbeat     chan bool       // Channel to stop heartbeat
	stopMessageQueue  chan bool       // Channel to stop message processor
	config            *config.Config
}

// NewSSEHandler creates a new SSE handler
func NewSSEHandler(templates *template.Template, gameService services.GameService, cfg *config.Config) *SSEHandler {
	handler := &SSEHandler{
		templates:        templates,
		gameService:      gameService,
		sseClients:       make(map[*SSEClient]bool),
		messageQueue:     make(chan SSEMessage, 1000), // Buffered queue for message ordering
		stopHeartbeat:    make(chan bool),
		stopMessageQueue: make(chan bool),
		config:           cfg,
	}

	// Start message processor for ordered delivery
	go handler.messageProcessor()

	// Start heartbeat goroutine
	handler.startHeartbeat()

	return handler
}

// SetServices sets the required services
func (h *SSEHandler) SetServices(pickService *services.PickService, authService *services.AuthService, visibilityService *services.PickVisibilityService, memoryScorer *services.MemoryParlayScorer, userRepo *database.MongoUserRepository) {
	h.pickService = pickService
	h.authService = authService
	h.visibilityService = visibilityService
	h.memoryScorer = memoryScorer
	h.userRepo = userRepo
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
	// Get user from context (if authenticated)
	user := middleware.GetUserFromContext(r)
	userID := 0 // Default to user 0 if not authenticated
	if user != nil {
		userID = user.ID
	}

	logger := logging.WithPrefix("SSE")
	logger.Infof("New client connected from %s (UserID: %d)", r.RemoteAddr, userID)

	// Set SSE headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Cache-Control")

	// Create a new client
	client := &SSEClient{
		Channel: make(chan string, 100), // Buffer for messages
		UserID:  userID,
	}

	// Add client to the map (thread-safe)
	h.clientsMutex.Lock()
	h.sseClients[client] = true
	h.clientsMutex.Unlock()

	defer func() {
		h.clientsMutex.Lock()
		delete(h.sseClients, client)
		h.clientsMutex.Unlock()
		close(client.Channel)
		logger.Infof("Client disconnected (UserID: %d)", userID)
	}()

	// Flusher for real-time streaming
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "SSE not supported", http.StatusInternalServerError)
		return
	}

	// Send initial connection message using proper SSE format
	fmt.Fprintf(w, "event: connection\ndata: SSE connection established\n\n")
	flusher.Flush()

	// Listen for messages
	for {
		select {
		case message, ok := <-client.Channel:
			if !ok {
				return
			}
			// Message is already in proper SSE format (id:/event:/data:)
			// Just write it directly to the response
			fmt.Fprint(w, message)
			flusher.Flush()

		case <-r.Context().Done():
			logger.Debugf("Client context cancelled (UserID: %d)", userID)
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
		// Always broadcast game row updates
		h.BroadcastGameUpdate(event.GameID, event.Season, event.Week)

		// For state changes that affect picks, process pick results FIRST, then broadcast
		if event.UpdatedFields != nil {
			if _, hasState := event.UpdatedFields["state"]; hasState {
				// FIRST: Handle pick result processing and parlay score updates
				h.handleGameCompletion(event.Season, event.Week, event.GameID)

				// THEN: Broadcast pick state changes (now with calculated results)
				gameID, err := strconv.Atoi(event.GameID)
				if err == nil {
					h.BroadcastPickStateUpdate(gameID, event.Season, event.Week)
				}
			}
		}
	}

	// Handle weekly_picks collection changes (actual pick submissions, not game-driven updates)
	if event.Collection == "weekly_picks" && event.UserID > 0 {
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

// getNextMessageID returns the next atomic message ID for SSE ordering
func (h *SSEHandler) getNextMessageID() uint64 {
	return atomic.AddUint64(&h.messageCounter, 1)
}

// BroadcastToAllClients sends a message with sequence ID to all connected SSE clients via queue
func (h *SSEHandler) BroadcastToAllClients(eventType, data string) {
	if h.getClientCount() == 0 {
		return
	}

	// Reserve message ID and queue for ordered delivery
	msgID := h.getNextMessageID()
	message := SSEMessage{
		EventType:    eventType,
		Data:         compactHTMLForSSE(data),
		Reserved:     msgID,
		TargetClient: nil, // nil = broadcast to all clients
	}

	// Send to queue for ordered processing
	select {
	case h.messageQueue <- message:
		// Message queued successfully
	default:
		logger := logging.WithPrefix("SSE")
		logger.Warnf("Message queue full, dropping broadcast message %d", msgID)
	}
}

// sendMessageToClient sends a message with sequence ID to a specific client
func (h *SSEHandler) sendMessageToClient(client *SSEClient, messageData string) bool {
	select {
	case client.Channel <- messageData:
		return true
	default:
		return false
	}
}

// messageProcessor processes queued messages in order to prevent race conditions
func (h *SSEHandler) messageProcessor() {
	logger := logging.WithPrefix("SSE:MessageProcessor")
	logger.Debug("Message processor started")

	for {
		select {
		case message := <-h.messageQueue:
			// Process message in order
			if message.TargetClient != nil {
				// Send to specific client
				messageData := fmt.Sprintf("id: %d\nevent: %s\ndata: %s\n\n", message.Reserved, message.EventType, message.Data)
				h.sendMessageToClient(message.TargetClient, messageData)
			} else {
				// Broadcast to all clients
				h.broadcastDirectly(message.EventType, message.Data, message.Reserved)
			}
		case <-h.stopMessageQueue:
			logger.Debug("Message processor stopped")
			return
		}
	}
}

// broadcastDirectly sends message directly to all clients with pre-reserved ID
func (h *SSEHandler) broadcastDirectly(eventType, data string, messageID uint64) {
	messageData := fmt.Sprintf("id: %d\nevent: %s\ndata: %s\n\n", messageID, eventType, data)

	logger := logging.WithPrefix("SSE")
	clientCount := h.getClientCount()
	sentCount := 0

	h.forEachClient(func(client *SSEClient) {
		select {
		case client.Channel <- messageData:
			sentCount++
		default:
			logger.Warnf("Client channel full, skipping message %d", messageID)
		}
	})

	if clientCount > 0 {
		logger.Debugf("Broadcasted message %d (%s) to %d/%d clients", messageID, eventType, sentCount, clientCount)
	}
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

// BroadcastPickUpdate broadcasts pick updates for a SINGLE user's pick section
// Used when a user adds/removes picks (structural changes), not for game state changes
func (h *SSEHandler) BroadcastPickUpdate(userID, season, week int) {
	if h.pickService == nil {
		logger := logging.WithPrefix("SSE")
		logger.Warn("Pick service not available for pick update broadcast")
		return
	}

	if h.visibilityService == nil {
		logger := logging.WithPrefix("SSE")
		logger.Warn("Visibility service not available for pick update broadcast")
		return
	}

	logger := logging.WithPrefix("SSE:SingleUserUpdate")
	logger.Debugf("Broadcasting single user pick update for user %d, season %d, week %d", userID, season, week)

	ctx := context.Background()

	// Get only the specific user's picks
	userPicks, err := h.pickService.GetUserPicksForWeek(ctx, userID, season, week)
	if err != nil {
		logger.Errorf("Error fetching picks for user %d: %v", userID, err)
		return
	}

	// Get games for template context
	games, err := h.gameService.GetGamesBySeason(season)
	if err != nil {
		logger.Errorf("Error fetching games for user pick update: %v", err)
		return
	}

	// Filter games by week
	var weekGames []models.Game
	for _, game := range games {
		if game.Week == week {
			weekGames = append(weekGames, game)
		}
	}

	// Handle case where user has no picks
	if userPicks == nil {
		// Get user info to create empty picks structure
		users, err := h.userRepo.GetAllUsers()
		if err != nil {
			logger.Errorf("Error fetching users: %v", err)
			return
		}

		var userName string
		for _, u := range users {
			if u.ID == userID {
				userName = u.Name
				break
			}
		}

		userPicks = &models.UserPicks{
			UserID:   userID,
			UserName: userName,
			Picks:    []models.Pick{},
			Record: models.UserRecord{
				Wins:   0,
				Losses: 0,
				Pushes: 0,
			},
		}
	}

	// Enrich picks with game data
	for i := range userPicks.Picks {
		pick := &userPicks.Picks[i]
		if err := h.pickService.EnrichPickWithGameData(pick); err != nil {
			logger.Errorf("Failed to enrich pick for Game %d, User %d: %v", pick.GameID, pick.UserID, err)
			continue
		}
	}

	// Populate daily pick groups for modern seasons
	userPicks.PopulateDailyPickGroups(weekGames, season)

	// Check if there are any connected clients
	clientCount := h.getClientCount()
	if clientCount == 0 {
		logger.Debug("No SSE clients connected, skipping broadcast")
		return
	}

	// Send update to each client with visibility filtering
	sentCount := 0
	h.forEachClient(func(client *SSEClient) {
		viewingUserID := client.UserID

		// Apply visibility filtering - only show this user's picks if viewer can see them
		visibleUserPicks := []*models.UserPicks{}
		filteredPicks, err := h.visibilityService.FilterVisibleUserPicks(
			ctx,
			[]*models.UserPicks{userPicks},
			season,
			week,
			viewingUserID,
		)
		if err != nil {
			logger.Errorf("Error filtering picks for viewing user %d: %v", viewingUserID, err)
			return
		}

		// Only include this user's picks if they're visible to the viewer
		if len(filteredPicks) > 0 {
			visibleUserPicks = filteredPicks
		}

		// If no picks are visible to this viewer, skip
		if len(visibleUserPicks) == 0 {
			logger.Debugf("User %d's picks not visible to viewer %d, skipping", userID, viewingUserID)
			return
		}

		// Render the single user's pick section
		templateData := map[string]interface{}{
			"UserPicks":     visibleUserPicks[0],
			"Games":         weekGames,
			"IsCurrentUser": viewingUserID == userID,
			"Season":        season,
			"Week":          week,
			"UseOOBSwap":    true,
		}

		htmlBuffer := &strings.Builder{}
		if err := h.templates.ExecuteTemplate(htmlBuffer, "user-picks-block", templateData); err != nil {
			logger.Errorf("Error rendering user picks template for user %d: %v", userID, err)
			return
		}

		// Send to specific client
		htmlContent := compactHTMLForSSE(htmlBuffer.String())
		msgID := h.getNextMessageID()
		message := SSEMessage{
			EventType:    "user-section-updated",
			Data:         htmlContent,
			Reserved:     msgID,
			TargetClient: client,
		}

		select {
		case h.messageQueue <- message:
			sentCount++
			logger.Debugf("Queued single user pick update for user %d to viewer %d", userID, viewingUserID)
		default:
			logger.Warnf("Message queue full, dropping pick update for user %d", userID)
		}
	})

	logger.Infof("Broadcasted single user pick update for user %d to %d/%d clients", userID, sentCount, clientCount)
}

// BroadcastPickStateUpdate broadcasts targeted pick state changes for a specific game
// Used when games change state and affect multiple users' picks (e.g., scheduled → in_play)
func (h *SSEHandler) BroadcastPickStateUpdate(gameID, season, week int) {
	if h.pickService == nil || h.gameService == nil {
		logger := logging.WithPrefix("SSE")
		logger.Warn("Required services not available for pick state update broadcast")
		return
	}

	logger := logging.WithPrefix("SSE:PickStateUpdate")
	logger.Debugf("Broadcasting pick state update for game %d, season %d, week %d", gameID, season, week)

	ctx := context.Background()

	// Get the specific game that changed
	game, err := h.gameService.GetGameByID(gameID)
	if err != nil {
		logger.Errorf("Error fetching game %d: %v", gameID, err)
		return
	}

	// Get all user picks for this week to find picks affected by this game
	allUserPicks, err := h.pickService.GetAllUserPicksForWeek(ctx, season, week)
	if err != nil {
		logger.Errorf("Error fetching user picks for pick state update: %v", err)
		return
	}

	// Get games for template context
	games, err := h.gameService.GetGamesBySeason(season)
	if err != nil {
		logger.Errorf("Error fetching games for pick state update: %v", err)
		return
	}

	// Collect all picks affected by this game change
	var affectedPicks []models.Pick
	for _, userPicks := range allUserPicks {
		for _, pick := range userPicks.Picks {
			if pick.GameID == gameID {
				// Enrich pick with game data for template
				if err := h.pickService.EnrichPickWithGameData(&pick); err != nil {
					logger.Errorf("Failed to enrich pick for Game %d, User %d: %v", pick.GameID, pick.UserID, err)
					continue
				}
				affectedPicks = append(affectedPicks, pick)
			}
		}
	}

	if len(affectedPicks) == 0 {
		logger.Debugf("No picks affected by game %d state change", gameID)
		return
	}

	// Generate consolidated OOB updates for all affected picks
	htmlBuffer := &strings.Builder{}
	for _, pick := range affectedPicks {
		templateData := map[string]interface{}{
			"Pick":          &pick,
			"Games":         games,
			"Game":          game,
			"IsCurrentUser": false, // Will be filtered by client
			"UseOOBSwap":    true,  // Enable OOB swapping
		}

		// Use existing pick-item-update template for consistency
		if err := h.templates.ExecuteTemplate(htmlBuffer, "pick-item-update", templateData); err != nil {
			logger.Errorf("Error rendering pick-item-update for pick %d-%d: %v", pick.UserID, pick.GameID, err)
			continue
		}
	}

	// Send consolidated pick state update
	h.BroadcastToAllClients("pick-state-updated", htmlBuffer.String())
	logger.Infof("Broadcasted pick state update for game %d affecting %d picks", gameID, len(affectedPicks))
}

// broadcastGameUpdate broadcasts game updates for a specific game
func (h *SSEHandler) BroadcastGameUpdate(gameIDStr string, season, week int) {
	gameID, err := strconv.Atoi(gameIDStr)
	if err != nil {
		logger := logging.WithPrefix("SSE")
		logger.Errorf("Invalid game ID: %s", gameIDStr)
		return
	}

	// Get the specific game
	game, err := h.gameService.GetGameByID(gameID)
	if err != nil {
		logger := logging.WithPrefix("SSE")
		logger.Errorf("Error fetching game %d: %v", gameID, err)
		return
	}

	// Consolidate game updates to reduce rapid-fire SSE messages
	h.broadcastConsolidatedGameUpdate(game)
}

// broadcastConsolidatedGameUpdate sends consolidated updates to reduce SSE message volume
func (h *SSEHandler) broadcastConsolidatedGameUpdate(game *models.Game) {
	if game == nil {
		return
	}

	logger := logging.WithPrefix("SSE")

	// Use the complete game-row-update template for state transitions
	htmlBuffer := &strings.Builder{}
	templateData := struct {
		*models.Game
		DisplayIDTooltips bool
	}{
		Game:              game,
		DisplayIDTooltips: h.config != nil && h.config.App.DisplayIDTooltips,
	}
	if err := h.templates.ExecuteTemplate(htmlBuffer, "game-row-update", templateData); err != nil {
		logger.Errorf("Error rendering game-row-update template for game %d: %v", game.ID, err)
		return
	}

	// Send the complete game row update
	h.BroadcastToAllClients("game-state-update", htmlBuffer.String())
	logger.Debugf("Broadcasted complete game state update for game %d (state: %s)", game.ID, game.State)

	// Send pick item updates for all affected picks when game state changes
	h.broadcastPickUpdatesForGame(game)
}

// broadcastPickUpdatesForGame broadcasts consolidated pick item updates for all picks associated with a game
// CRITICAL: Now uses consolidated approach like game updates - single broadcast with all pick updates
func (h *SSEHandler) broadcastPickUpdatesForGame(game *models.Game) {
	if game == nil || h.pickService == nil {
		return
	}

	logger := logging.WithPrefix("SSE:PickGameUpdate")

	// Get all user picks for this week to find picks for this game
	ctx := context.Background()
	allUserPicks, err := h.pickService.GetAllUserPicksForWeek(ctx, game.Season, game.Week)
	if err != nil {
		logger.Errorf("Failed to get picks for game %d: %v", game.ID, err)
		return
	}

	// Get games array for template compatibility
	games, err := h.gameService.GetGamesBySeason(game.Season)
	if err != nil {
		logger.Errorf("Error fetching games for pick updates: %v", err)
		return
	}

	// Collect all picks for this game into a single consolidated update
	htmlBuffer := &strings.Builder{}
	pickCount := 0

	for _, userPicks := range allUserPicks {
		for _, pick := range userPicks.Picks {
			if pick.GameID == game.ID {
				// Create template data for each pick
				templateData := map[string]interface{}{
					"Pick":          &pick,
					"Games":         games,
					"IsCurrentUser": false, // Will be handled by client-side filtering
				}

				// Render the pick-item-update template (includes both pick-item AND live-expansion with OOB)
				if err := h.templates.ExecuteTemplate(htmlBuffer, "pick-item-update", templateData); err != nil {
					logger.Errorf("Error rendering pick-item-update for pick %d-%d: %v", pick.UserID, pick.GameID, err)
					continue
				}

				pickCount++
			}
		}
	}

	if pickCount > 0 {
		// Send single consolidated update with all pick updates for this game
		h.BroadcastToAllClients("pick-item-updated", htmlBuffer.String())
		logger.Debugf("Broadcasted consolidated pick updates for %d picks associated with game %d (state: %s)", pickCount, game.ID, game.State)
	}
}

// BroadcastParlayScoreUpdate broadcasts parlay score updates for a specific season/week
// Rebuilt to match current cumulative scoring implementation using MemoryParlayScorer
func (h *SSEHandler) BroadcastParlayScoreUpdate(season, week int) {
	logger := logging.WithPrefix("SSE:ParlayScore")
	logger.Debugf("Broadcasting parlay score update for season %d, week %d", season, week)

	if h.pickService == nil {
		logger.Warn("Pick service not available for parlay score broadcast")
		return
	}

	if h.memoryScorer == nil {
		logger.Warn("Memory scorer not available for parlay score broadcast")
		return
	}

	ctx := context.Background()

	// Get all user picks for this week to build club scores display
	userPicks, err := h.pickService.GetAllUserPicksForWeek(ctx, season, week)
	if err != nil {
		logger.Errorf("Failed to get user picks for club score update: %v", err)
		return
	}

	// Populate parlay scores using the same logic as PickService (CRITICAL for consistency)
	for _, up := range userPicks {
		// Get season total up to current week for ParlayPoints (cumulative)
		seasonTotal := h.memoryScorer.GetUserSeasonTotal(season, week, up.UserID)
		up.Record.ParlayPoints = seasonTotal

		// Get current week's points for WeeklyPoints display
		if weekParlayScore, exists := h.memoryScorer.GetUserScore(season, week, up.UserID); exists {
			up.Record.WeeklyPoints = weekParlayScore.TotalPoints
		} else {
			up.Record.WeeklyPoints = 0
		}

		logger.Debugf("User %d scores - Season total: %d, Week %d: %d",
			up.UserID, up.Record.ParlayPoints, week, up.Record.WeeklyPoints)
	}

	// Create template data
	templateData := map[string]interface{}{
		"UserPicks": userPicks,
	}

	// Render the club-scores-content template
	htmlBuffer := &strings.Builder{}
	if err := h.templates.ExecuteTemplate(htmlBuffer, "club-scores-content", templateData); err != nil {
		logger.Errorf("Error rendering club-scores template: %v", err)
		return
	}

	// Create hx-swap-oob update for club-scores div
	oobHTML := fmt.Sprintf(`<div class="club-scores" id="club-scores" hx-swap-oob="true">%s</div>`, htmlBuffer.String())

	// Send the HTML update via SSE
	h.BroadcastToAllClients("parlay-scores-updated", oobHTML)

	logger.Infof("Broadcasted club scores update to %d clients for season %d, week %d", h.getClientCount(), season, week)
}

// BroadcastPickContainerRefresh broadcasts complete pick-container updates for visibility changes
// This is used by VisibilityTimerService when pick visibility cutoffs are reached
func (h *SSEHandler) BroadcastPickContainerRefresh(season, week int) {
	logger := logging.WithPrefix("SSE:PickVisibility")
	logger.Infof("Broadcasting full pick container refresh for season %d, week %d", season, week)

	if h.pickService == nil {
		logger.Warn("Pick service not available for pick container refresh")
		return
	}

	ctx := context.Background()

	// Get all user picks for the specified week with updated visibility
	userPicks, err := h.pickService.GetAllUserPicksForWeek(ctx, season, week)
	if err != nil {
		logger.Errorf("Failed to get user picks for visibility refresh: %v", err)
		return
	}

	// Apply pick visibility filtering for current time (this will show newly visible picks)
	if h.visibilityService != nil {
		// Use anonymous user ID (-1) to get the base visibility (could be enhanced per-user if needed)
		filteredUserPicks, err := h.visibilityService.FilterVisibleUserPicks(ctx, userPicks, season, week, -1)
		if err != nil {
			logger.Errorf("Failed to filter pick visibility for refresh, sending nothing: %v", err)
			return
		}
		userPicks = filteredUserPicks
		logger.Debugf("Applied pick visibility filtering for season %d, week %d", season, week)
	}

	// Create template data for pick container
	templateData := map[string]interface{}{
		"UserPicks": userPicks,
		"Season":    season,
		"Week":      week,
	}

	// Render the pick-container content with updated visibility
	htmlBuffer := &strings.Builder{}
	if err := h.templates.ExecuteTemplate(htmlBuffer, "picks-section", templateData); err != nil {
		logger.Errorf("Error rendering picks-section template for visibility refresh: %v", err)
		return
	}

	// Create hx-swap-oob update for pick-container div
	oobHTML := fmt.Sprintf(`<div class="pick-container" id="pick-container" hx-swap-oob="true">%s</div>`, htmlBuffer.String())

	// Send the HTML update via SSE
	h.BroadcastToAllClients("pick-container-refresh", oobHTML)

	logger.Infof("Broadcasted pick container refresh to %d clients for season %d, week %d", h.getClientCount(), season, week)
}

// handleGameCompletion handles game state change events to update pick results and recalculate parlay scores
func (h *SSEHandler) handleGameCompletion(season, week int, gameID string) {
	logger := logging.WithPrefix("SSE:GameStateChange")
	ctx := context.Background()

	if h.memoryScorer == nil || h.pickService == nil {
		logger.Warn("Memory scorer or pick service not available")
		return
	}

	// Get the current game to check its state
	gameIDInt, err := strconv.Atoi(gameID)
	if err != nil {
		logger.Errorf("Invalid game ID: %s", gameID)
		return
	}

	game, err := h.gameService.GetGameByID(gameIDInt)
	if err != nil {
		logger.Errorf("Failed to get game %s: %v", gameID, err)
		return
	}

	logger.Infof("Game %s state changed to %s for season %d, week %d - updating pick results", gameID, game.State, season, week)

	// CRITICAL: Update pick results in database based on new game state
	if game.IsSettled() {
		// Game completed, postponed or cancelled - grade its picks (void when called off)
		logger.Infof("Processing %s game %s", game.State, gameID)
		if err := h.pickService.ProcessGameCompletion(ctx, game); err != nil {
			logger.Errorf("Failed to process %s game %s: %v", game.State, gameID, err)
		} else {
			logger.Infof("Successfully updated pick results for %s game %s", game.State, gameID)
		}
	} else {
		// Game transitioned to an unsettled state (in_play or scheduled) - reset pick results to pending
		logger.Infof("Game %s transitioned to %s state - resetting pick results to pending", gameID, game.State)
		if err := h.pickService.ResetPickResultsForGame(ctx, game); err != nil {
			logger.Errorf("Failed to reset pick results for game %s: %v", gameID, err)
		} else {
			logger.Infof("Successfully reset pick results for game %s", gameID)
		}
	}

	// Recalculate in-memory parlay scores for each user who made picks this week
	allUserPicks, err := h.pickService.GetAllUserPicksForWeek(ctx, season, week)
	if err != nil {
		logger.Errorf("Failed to get user picks for week %d: %v", week, err)
		return
	}

	updatedCount := 0
	for _, userPicks := range allUserPicks {
		_, err := h.memoryScorer.RecalculateUserScore(ctx, season, week, userPicks.UserID)
		if err != nil {
			logger.Errorf("Failed to recalculate score for user %d: %v", userPicks.UserID, err)
			continue
		}
		updatedCount++
	}

	logger.Infof("Recalculated in-memory parlay scores for %d users", updatedCount)

	// Broadcast the updated scores via SSE (club scores - in-memory only)
	if updatedCount > 0 {
		h.BroadcastParlayScoreUpdate(season, week)
	}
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
