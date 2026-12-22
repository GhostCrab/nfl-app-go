package mcpserver

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ClubPicksResult is get_club_picks' structured content.
type ClubPicksResult struct {
	Season  int              `json:"season"`
	Week    int              `json:"week"`
	Members []ClubMemberWeek `json:"members" jsonschema:"other club members with picks this week, by name. The signed-in club member is never listed; their picks come from get_my_picks"`
}

// ClubMemberWeek is another club member's picks for a week, as the website
// shows them to the signed-in club member right now.
type ClubMemberWeek struct {
	Name        string        `json:"name"`
	HiddenPicks int           `json:"hidden_picks" jsonschema:"picks this club member has made that stay hidden until their reveal time, as on the website"`
	GameDays    []ClubGameDay `json:"game_days" jsonschema:"the Game Days on which this club member has visible picks, in date order"`
}

// ClubGameDay is another club member's visible picks on one Game Day.
type ClubGameDay struct {
	Date  string `json:"date" jsonschema:"the Game Day's Pacific-time date, YYYY-MM-DD"`
	Picks []Pick `json:"picks" jsonschema:"the visible picks, in kickoff order"`
}

func addGetClubPicks(server *mcp.Server, opts Options) {
	mcp.AddTool(server, &mcp.Tool{
		Name:  "get_club_picks",
		Title: "Other club members' picks for a week",
		Description: "List other club members' picks for a week of the current season, defaulting to the current " +
			"week, exactly as the website shows them to the signed-in club member right now. Picks stay hidden until " +
			"their reveal time (for most games, the morning of the Game Day or kickoff), and a hidden pick is never " +
			"returned: each club member's hidden_picks says only how many are still hidden. Picks are grouped by Game " +
			"Day (Pacific-time date). The signed-in club member's own picks are not included; use get_my_picks.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(false)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in WeekInput) (*mcp.CallToolResult, ClubPicksResult, error) {
		result, summary, err := clubPicks(ctx, opts, in.Week)
		if err != nil {
			return nil, ClubPicksResult{}, err
		}
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: summary}},
		}, result, nil
	})
}

// clubPicks builds get_club_picks' structured content and its text summary.
// Every pick it returns came from the port, which withholds hidden ones; it
// only drops and regroups, never adds.
func clubPicks(ctx context.Context, opts Options, requestedWeek int) (ClubPicksResult, string, error) {
	games, err := opts.Club.SeasonGames(ctx, opts.Season)
	if err != nil {
		return ClubPicksResult{}, "", fmt.Errorf("could not load the %d schedule: %w", opts.Season, err)
	}
	week, err := resolveWeek(opts, games, requestedWeek)
	if err != nil {
		return ClubPicksResult{}, "", err
	}
	members, err := opts.Club.VisiblePicks(ctx, opts.Season, week, opts.MemberID)
	if err != nil {
		return ClubPicksResult{}, "", fmt.Errorf("could not load the club's week %d picks: %w", week, err)
	}

	byDate := gamesByPacificDate(gamesInWeek(games, week))
	dates := make([]string, 0, len(byDate))
	for d := range byDate {
		dates = append(dates, d)
	}
	sort.Strings(dates)

	result := ClubPicksResult{Season: opts.Season, Week: week, Members: []ClubMemberWeek{}}
	sort.SliceStable(members, func(i, j int) bool { return members[i].Name < members[j].Name })
	visible, hidden := 0, 0
	var lines strings.Builder
	for _, m := range members {
		if m.MemberID == opts.MemberID {
			continue // the member's own picks belong to get_my_picks
		}
		entry := ClubMemberWeek{Name: m.Name, HiddenPicks: m.Hidden, GameDays: []ClubGameDay{}}
		shown := 0
		for _, date := range dates {
			dayPicks := picksOn(m.Picks, byDate[date])
			if len(dayPicks) == 0 {
				continue
			}
			entry.GameDays = append(entry.GameDays, ClubGameDay{Date: date, Picks: toPicks(dayPicks, byDate[date])})
			shown += len(dayPicks)
		}
		if shown == 0 && m.Hidden == 0 {
			continue
		}
		result.Members = append(result.Members, entry)
		fmt.Fprintf(&lines, " %s: %s visible, %d hidden.", m.Name, plural(shown, "pick"), m.Hidden)
		visible += shown
		hidden += m.Hidden
	}
	summary := fmt.Sprintf("Week %d (%d): %s from %s, %d visible and %d hidden until their reveal time.%s",
		week, opts.Season, plural(visible+hidden, "pick"), plural(len(result.Members), "other club member"),
		visible, hidden, lines.String())
	return result, summary, nil
}
