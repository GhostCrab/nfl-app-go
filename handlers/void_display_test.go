package handlers_test

import (
	"strings"
	"testing"

	"nfl-app-go/models"
)

// Render tests for how the site shows a game called off: the real templates,
// executed with the data the dashboard and the SSE handler hand them.

func cancelledGame() models.Game {
	return models.Game{ID: sunNYJatBUF, Season: season, Week: week, Away: "NYJ", Home: "BUF",
		Date: sundayAt(13), State: models.GameStateCancelled, Odds: &models.Odds{Spread: -3, OU: 44.5}}
}

func TestAVoidPickReadsVoid(t *testing.T) {
	game := cancelledGame()
	// One pick of each shape the templates draw: away and home Spread Picks,
	// the Over and the Under.
	picks := []models.Pick{
		{UserID: memberID, GameID: game.ID, TeamID: team("NYJ"), TeamName: "NYJ", PickType: models.PickTypeSpread, Result: models.PickResultVoid},
		{UserID: memberID, GameID: game.ID, TeamID: team("BUF"), TeamName: "BUF", PickType: models.PickTypeSpread, Result: models.PickResultVoid},
		{UserID: memberID, GameID: game.ID, TeamID: 99, TeamName: "Over 44.5", PickType: models.PickTypeOverUnder, Result: models.PickResultVoid},
		{UserID: memberID, GameID: game.ID, TeamID: 98, TeamName: "Under 44.5", PickType: models.PickTypeOverUnder, Result: models.PickResultVoid},
	}
	templates := parseTemplates(t)
	for name, live := range map[string]bool{"the page's row": false, "a live update's row": true} {
		for _, pick := range picks {
			var out strings.Builder
			data := map[string]interface{}{"Pick": pick, "Games": []models.Game{game}, "UseOOBSwap": live}
			if err := templates.ExecuteTemplate(&out, "unified-pick-item", data); err != nil {
				t.Fatalf("render %s: %v", name, err)
			}
			html := out.String()
			if !strings.Contains(html, "void-pick-class") || !strings.Contains(html, ">Void</span>") {
				t.Errorf("%s for the void %s pick on %s does not read Void in its own class:\n%s", name, pick.PickType, pick.TeamName, html)
			}
		}
	}
}

func TestACalledOffGameReadsPostponedOrCancelled(t *testing.T) {
	templates := parseTemplates(t)
	for state, want := range map[models.GameState]string{
		models.GameStatePostponed: "Postponed",
		models.GameStateCancelled: "Cancelled",
	} {
		game := cancelledGame()
		game.State = state
		// The SSE handler's single-row update, and the page's game grid.
		rendered := map[string]interface{}{
			"game-row":  map[string]interface{}{"Game": &game, "DisplayIDTooltips": false, "UseOOBSwap": true},
			"game-grid": map[string]interface{}{"Games": []models.Game{game}, "DisplayIDTooltips": false},
		}
		for name, data := range rendered {
			var out strings.Builder
			if err := templates.ExecuteTemplate(&out, name, data); err != nil {
				t.Fatalf("render %s: %v", name, err)
			}
			if !strings.Contains(out.String(), `<div class="game-time">`+want+`</div>`) {
				t.Errorf("%s for a %s game does not read %s:\n%s", name, state, want, out.String())
			}
		}
	}
}
