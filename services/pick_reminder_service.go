package services

import (
	"bytes"
	"context"
	"fmt"
	htmltemplate "html/template"
	"nfl-app-go/database"
	"nfl-app-go/logging"
	"nfl-app-go/models"
	texttemplate "text/template"
	"time"
)

// PickReminderService handles automated pick reminder emails
type PickReminderService struct {
	emailService  *EmailService
	userRepo      *database.MongoUserRepository
	pickService   *PickService
	gameService   GameService
	currentSeason int
	logger        *logging.Logger
}

// NewPickReminderService creates a new pick reminder service
func NewPickReminderService(
	emailService *EmailService,
	userRepo *database.MongoUserRepository,
	pickService *PickService,
	gameService GameService,
	currentSeason int,
) *PickReminderService {
	return &PickReminderService{
		emailService:  emailService,
		userRepo:      userRepo,
		pickService:   pickService,
		gameService:   gameService,
		currentSeason: currentSeason,
		logger:        logging.WithPrefix("PickReminder"),
	}
}

// StartScheduler starts the automated pick reminder scheduler
// Checks at 12PM PT on weekdays and 8AM PT on weekends
func (prs *PickReminderService) StartScheduler(ctx context.Context) {
	if !prs.emailService.IsConfigured() {
		prs.logger.Warn("Email service not configured, pick reminders disabled")
		return
	}

	prs.logger.Info("Starting pick reminder scheduler (12PM PT weekdays, 8AM PT weekends)")

	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				prs.logger.Info("Pick reminder scheduler stopped")
				return
			case <-ticker.C:
				// Get current time in Pacific timezone
				pacificLoc := models.GetPacificTimeLocation()
				now := time.Now().In(pacificLoc)
				hour := now.Hour()
				weekday := now.Weekday()

				shouldCheck := false

				// Weekdays (Mon-Fri): check at 12PM PT
				if weekday >= time.Monday && weekday <= time.Friday {
					if hour == 12 {
						shouldCheck = true
					}
				}

				// Weekends (Sat-Sun): check at 8AM PT
				if weekday == time.Saturday || weekday == time.Sunday {
					if hour == 8 {
						shouldCheck = true
					}
				}

				if shouldCheck {
					prs.logger.Infof("Running pick reminder check for %s at %d:00 PT", now.Weekday(), hour)
					prs.checkAndNotifyUsers(now)
				}
			}
		}
	}()
}

// checkAndNotifyUsers checks all users and sends reminders to those missing picks
func (prs *PickReminderService) checkAndNotifyUsers(checkTime time.Time) {
	ctx := context.Background()

	// Get Pacific date (YYYY-MM-DD)
	pacificLoc := models.GetPacificTimeLocation()
	pacificDate := checkTime.In(pacificLoc).Format("2006-01-02")

	// Get all games for current season
	games, err := prs.gameService.GetGamesBySeason(prs.currentSeason)
	if err != nil {
		prs.logger.Errorf("Failed to get games: %v", err)
		return
	}

	// Filter games happening "today" in Pacific time
	todaysGames := prs.filterGamesByDate(games, pacificDate)
	if len(todaysGames) == 0 {
		prs.logger.Debugf("No games scheduled for %s", pacificDate)
		return
	}

	// Get current week from first game
	currentWeek := todaysGames[0].Week

	prs.logger.Infof("Checking pick reminders for %d games on %s (Week %d)", len(todaysGames), pacificDate, currentWeek)

	// Get all users
	users, err := prs.userRepo.GetAllUsers()
	if err != nil {
		prs.logger.Errorf("Failed to get users: %v", err)
		return
	}

	remindersSent := 0

	// Check each user
	for _, user := range users {
		// Get user's picks for this week
		userPicks, err := prs.pickService.GetUserPicksForWeek(ctx, user.ID, prs.currentSeason, currentWeek)
		if err != nil {
			prs.logger.Warnf("Failed to get picks for user %d: %v", user.ID, err)
			continue
		}

		// Group picks by day (userPicks.Picks contains the []Pick slice)
		dailyGroups := models.GroupPicksByDay(userPicks.Picks, games)

		// Check if user has picks for today
		todaysPicks := dailyGroups[pacificDate]

		// For modern seasons (2025+), need at least 2 picks per day
		shouldRemind := false
		if models.IsModernSeason(prs.currentSeason) {
			if len(todaysPicks) < 2 {
				shouldRemind = true
				prs.logger.Debugf("User %d (%s) has %d picks for today (need 2+)", user.ID, user.Name, len(todaysPicks))
			}
		} else {
			// Legacy: just check if any picks exist
			if len(todaysPicks) == 0 {
				shouldRemind = true
				prs.logger.Debugf("User %d (%s) has no picks for today", user.ID, user.Name)
			}
		}

		if shouldRemind {
			err := prs.sendPickReminder(user, todaysGames, len(todaysPicks))
			if err != nil {
				prs.logger.Errorf("Failed to send reminder to %s: %v", user.Email, err)
			} else {
				prs.logger.Infof("Sent pick reminder to %s (%d picks, %d games today)", user.Email, len(todaysPicks), len(todaysGames))
				remindersSent++
			}
		}
	}

	prs.logger.Infof("Pick reminder check complete: %d reminders sent", remindersSent)
}

// filterGamesByDate returns games happening on a specific Pacific date
func (prs *PickReminderService) filterGamesByDate(games []models.Game, pacificDate string) []models.Game {
	var todaysGames []models.Game
	for _, game := range games {
		if game.GetGameDateInPacific() == pacificDate {
			todaysGames = append(todaysGames, game)
		}
	}
	return todaysGames
}

// sendPickReminder sends a reminder email to a user
func (prs *PickReminderService) sendPickReminder(user models.User, games []models.Game, currentPickCount int) error {
	subject, textBody, htmlBody, err := renderPickReminder(user.Name, games, currentPickCount, models.IsModernSeason(prs.currentSeason), "https://nfl.ryanpielow.com") // TODO: Make URL configurable
	if err != nil {
		return err
	}
	return prs.emailService.sendEmail(user.Email, subject, textBody, htmlBody)
}

const pickReminderHTML = `<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Picks needed for today</title>
    <style>
        body { font-family: Arial, sans-serif; line-height: 1.6; margin: 0; padding: 20px; background-color: #f4f4f4; color: #333; }
        .container { max-width: 600px; margin: 0 auto; background: white; padding: 24px; border-radius: 8px; }
        .games { background-color: #f8f9fa; padding: 12px 16px; border-radius: 4px; margin: 16px 0; }
        .game { margin: 4px 0; }
        .button { display: inline-block; padding: 12px 24px; background-color: #3b82f6; color: white; text-decoration: none; border-radius: 4px; font-weight: bold; }
        .footer { font-size: 0.9em; color: #666; margin-top: 24px; padding-top: 16px; border-top: 1px solid #eee; }
    </style>
</head>
<body>
    <div class="container">
        <p>Hi {{.Name}},</p>

        <p>{{.Status}}</p>

        <div class="games">
            <strong>Today's games</strong>
            {{range .Games}}<div class="game">{{.Away}} @ {{.Home}}, {{.Time}}</div>
            {{end}}
        </div>

        <p>Picks lock at each game's kickoff.</p>

        <p><a href="{{.AppURL}}" class="button">Make your picks</a></p>

        <div class="footer">NFL Parlay Club</div>
    </div>
</body>
</html>`

const pickReminderText = `Hi {{.Name}},

{{.Status}}

Today's games:
{{range .Games}}{{.Away}} @ {{.Home}}, {{.Time}}
{{end}}
Picks lock at each game's kickoff.

Make your picks: {{.AppURL}}

NFL Parlay Club
`

type pickReminderGame struct {
	Away string
	Home string
	Time string
}

// pickReminderStatus says where the member stands on today's picks.
func pickReminderStatus(currentPickCount int, isModernSeason bool) string {
	if !isModernSeason {
		return "You haven't made any picks for today's games yet."
	}
	switch currentPickCount {
	case 0:
		return "You haven't made any picks for today's games yet. You need at least 2 for the day to count toward your score."
	case 1:
		return "You have 1 pick in for today's games. You need at least 2 for the day to count toward your score."
	default:
		return fmt.Sprintf("You have %d picks in for today's games. You need at least 2 for the day to count toward your score.", currentPickCount)
	}
}

// renderPickReminder builds the subject, plain text and HTML of a pick reminder.
func renderPickReminder(name string, games []models.Game, currentPickCount int, isModernSeason bool, appURL string) (subject, textBody, htmlBody string, err error) {
	pacificLoc := models.GetPacificTimeLocation()
	gameInfos := make([]pickReminderGame, len(games))
	for i, game := range games {
		gameInfos[i] = pickReminderGame{
			Away: game.Away,
			Home: game.Home,
			Time: game.Date.In(pacificLoc).Format("3:04 PM") + " PT",
		}
	}

	data := struct {
		Name   string
		Status string
		Games  []pickReminderGame
		AppURL string
	}{
		Name:   name,
		Status: pickReminderStatus(currentPickCount, isModernSeason),
		Games:  gameInfos,
		AppURL: appURL,
	}

	htmlTmpl, err := htmltemplate.New("pick-reminder-html").Parse(pickReminderHTML)
	if err != nil {
		return "", "", "", fmt.Errorf("parse pick reminder html: %w", err)
	}
	textTmpl, err := texttemplate.New("pick-reminder-text").Parse(pickReminderText)
	if err != nil {
		return "", "", "", fmt.Errorf("parse pick reminder text: %w", err)
	}
	var htmlBuf, textBuf bytes.Buffer
	if err := htmlTmpl.Execute(&htmlBuf, data); err != nil {
		return "", "", "", fmt.Errorf("render pick reminder html: %w", err)
	}
	if err := textTmpl.Execute(&textBuf, data); err != nil {
		return "", "", "", fmt.Errorf("render pick reminder text: %w", err)
	}
	return "Picks needed for today's games", textBuf.String(), htmlBuf.String(), nil
}
