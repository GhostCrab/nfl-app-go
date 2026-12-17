package mcpserver

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// MyPicksResult is get_my_picks' structured content.
type MyPicksResult struct {
	Season   int         `json:"season"`
	Week     int         `json:"week"`
	Points   int         `json:"points" jsonschema:"the week's points so far: the sum of the Game Days' Daily Parlay points"`
	GameDays []MyGameDay `json:"game_days" jsonschema:"every Game Day in the week, in date order, including days without picks"`
}

// MyGameDay is the club member's picks on one Game Day and the Daily Parlay
// they add up to.
type MyGameDay struct {
	Date         string      `json:"date" jsonschema:"the Game Day's Pacific-time date, YYYY-MM-DD"`
	FirstKickoff string      `json:"first_kickoff" jsonschema:"the Game Day's earliest kickoff, RFC 3339 with the Pacific offset"`
	Picks        []Pick      `json:"picks" jsonschema:"the club member's picks on this Game Day, in kickoff order"`
	DailyParlay  DailyParlay `json:"daily_parlay"`
}

func addGetMyPicks(server *mcp.Server, opts Options) {
	mcp.AddTool(server, &mcp.Tool{
		Name:  "get_my_picks",
		Title: "My picks for a week",
		Description: "List the signed-in club member's picks for a week of the current season, defaulting to the " +
			"current week, grouped by Game Day (Pacific-time date). Each pick shows its game, whether it is a Spread " +
			"Pick or an Over/Under Pick, the side, and its result. Each Game Day shows its Daily Parlay status and " +
			"points: a Daily Parlay needs at least two picks, any loss or pending pick zeroes it, a push or a void pick " +
			"(on a game postponed or cancelled) counts toward the minimum without scoring, and a won Daily Parlay " +
			"earns one point per winning pick.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(false)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in WeekInput) (*mcp.CallToolResult, MyPicksResult, error) {
		result, summary, err := myPicks(ctx, opts, in.Week)
		if err != nil {
			return nil, MyPicksResult{}, err
		}
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: summary}},
		}, result, nil
	})
}

// myPicks builds get_my_picks' structured content and its short text summary.
func myPicks(ctx context.Context, opts Options, requestedWeek int) (MyPicksResult, string, error) {
	games, err := opts.Club.SeasonGames(ctx, opts.Season)
	if err != nil {
		return MyPicksResult{}, "", fmt.Errorf("could not load the %d schedule: %w", opts.Season, err)
	}
	week, err := resolveWeek(opts, games, requestedWeek)
	if err != nil {
		return MyPicksResult{}, "", err
	}
	picks, err := opts.Club.MemberPicks(ctx, opts.MemberID, opts.Season, week)
	if err != nil {
		return MyPicksResult{}, "", fmt.Errorf("could not load your week %d picks: %w", week, err)
	}

	byDate := gamesByPacificDate(gamesInWeek(games, week))
	dates := make([]string, 0, len(byDate))
	for d := range byDate {
		dates = append(dates, d)
	}
	sort.Strings(dates)

	result := MyPicksResult{Season: opts.Season, Week: week, GameDays: make([]MyGameDay, 0, len(dates))}
	var days strings.Builder
	picksMade := 0
	for _, date := range dates {
		dayGames := byDate[date]
		dayPicks := picksOn(picks, dayGames)
		day := MyGameDay{
			Date:         date,
			FirstKickoff: pacificRFC3339(dayGames[0].Date),
			Picks:        toPicks(dayPicks, dayGames),
			DailyParlay:  dailyParlay(dayPicks),
		}
		result.Points += day.DailyParlay.Points
		result.GameDays = append(result.GameDays, day)
		picksMade += len(dayPicks)
		fmt.Fprintf(&days, " %s: %s, Daily Parlay %s.",
			pacificDay(dayGames[0].Date), plural(len(dayPicks), "pick"), describeDailyParlay(day.DailyParlay))
	}
	summary := fmt.Sprintf("Week %d (%d): %s across %s, %s so far.%s",
		week, opts.Season, plural(picksMade, "pick"), plural(len(dates), "Game Day"), plural(result.Points, "point"), days.String())
	return result, summary, nil
}
