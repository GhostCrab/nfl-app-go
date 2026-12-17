package mcpserver

import (
	"context"
	"fmt"
	"time"

	"nfl-app-go/models"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// WeekGamesResult is list_games' structured content.
type WeekGamesResult struct {
	Season      int    `json:"season"`
	Week        int    `json:"week"`
	LineLocked  bool   `json:"line_locked" jsonschema:"whether the week's Locked Line has taken effect; until it does, posted spreads and totals can still move"`
	LineLocksAt string `json:"line_locks_at" jsonschema:"when the week's Locked Line takes effect, RFC 3339 with the Pacific offset"`
	Games       []Game `json:"games" jsonschema:"the week's games in kickoff order"`
}

func addListGames(server *mcp.Server, opts Options) {
	mcp.AddTool(server, &mcp.Tool{
		Name:  "list_games",
		Title: "Games for a week",
		Description: "List the games for a week of the current season, defaulting to the current week. Each game has " +
			"its teams, kickoff (Pacific time), spread, total, state, and score once in play or final. The week " +
			"reports line_locked and line_locks_at: every pick in the week is graded against the week's Locked Line, " +
			"the spread and total frozen at line_locks_at (Wednesday 10 PM PT before the week's first game, or Tuesday " +
			"11:59 PM PT when the week opens on a Wednesday). Until then posted lines can still move, and making a " +
			"pick does not lock a line. Picks lock at their game's kickoff.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(false)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in WeekInput) (*mcp.CallToolResult, WeekGamesResult, error) {
		games, err := opts.Club.SeasonGames(ctx, opts.Season)
		if err != nil {
			return nil, WeekGamesResult{}, fmt.Errorf("could not load the %d schedule: %w", opts.Season, err)
		}
		week, err := resolveWeek(opts, games, in.Week)
		if err != nil {
			return nil, WeekGamesResult{}, err
		}
		// resolveWeek guarantees the week has games, so it has a lock time.
		lockAt, _ := models.LockedLineTime(week, games)
		weekGames := gamesInWeek(games, week)

		result := WeekGamesResult{
			Season:      opts.Season,
			Week:        week,
			LineLocked:  models.IsLineLocked(week, games, opts.Now()),
			LineLocksAt: pacificRFC3339(lockAt),
			Games:       make([]Game, 0, len(weekGames)),
		}
		for _, g := range weekGames {
			result.Games = append(result.Games, toGame(g))
		}
		summary := fmt.Sprintf("Week %d (%d): %s, first kickoff %s %s. %s",
			week, opts.Season, plural(len(weekGames), "game"),
			pacificDay(weekGames[0].Date), pacificClock(weekGames[0].Date), describeLock(result.LineLocked, lockAt))
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: summary}},
		}, result, nil
	})
}

// describeLock says when a week's lines lock, for text summaries.
func describeLock(locked bool, lockAt time.Time) string {
	when := pacificDay(lockAt) + ", " + pacificClock(lockAt)
	if locked {
		return "Lines locked " + when + "; every pick this week is graded against the Locked Line."
	}
	return "Lines lock " + when + "; until then spreads and totals can still move."
}
