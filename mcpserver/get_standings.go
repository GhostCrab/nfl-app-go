package mcpserver

import (
	"context"
	"fmt"
	"sort"

	"nfl-app-go/models"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// StandingsResult is get_standings' structured content.
type StandingsResult struct {
	Season      int        `json:"season"`
	ThroughWeek int        `json:"through_week" jsonschema:"the current week, the same one list_games defaults to. It rolls forward as soon as a week's last game ends, so right after a week finishes week_points is 0. Points from later weeks never count"`
	Members     []Standing `json:"members" jsonschema:"every club member, highest points first; tied club members share a rank and are listed by name"`
}

// Standing is one club member's place in the season standings.
type Standing struct {
	Rank       int          `json:"rank" jsonschema:"1 for the leader; tied club members share a rank, and the next rank skips accordingly"`
	Name       string       `json:"name"`
	You        bool         `json:"you" jsonschema:"true for the signed-in club member"`
	Points     int          `json:"points" jsonschema:"season points through through_week: the sum of won Daily Parlays' points"`
	WeekPoints int          `json:"week_points" jsonschema:"points in through_week so far"`
	Weeks      []WeekPoints `json:"weeks" jsonschema:"points in each week from week 1 through through_week"`
}

// WeekPoints is a club member's points in one week.
type WeekPoints struct {
	Week   int `json:"week"`
	Points int `json:"points"`
}

func addGetStandings(server *mcp.Server, opts Options) {
	mcp.AddTool(server, &mcp.Tool{
		Name:  "get_standings",
		Title: "Club standings",
		Description: "Rank every club member by season points for the current season, through the current week, " +
			"with each club member's points week by week. Points come from won Daily Parlays: a Game Day's picks " +
			"score one point per winning pick when none lose or are pending and there are at least two. These are " +
			"the same scores the website shows.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(false)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, StandingsResult, error) {
		result, err := standings(ctx, opts)
		if err != nil {
			return nil, StandingsResult{}, err
		}
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: summarizeStandings(result)}},
		}, result, nil
	})
}

// standings ranks the club by points through the current week. Like the
// website, it never counts a week the season hasn't reached.
func standings(ctx context.Context, opts Options) (StandingsResult, error) {
	throughWeek, ok := models.CurrentWeek(opts.Season, opts.Now())
	if !ok {
		return StandingsResult{}, fmt.Errorf("the %d schedule is not loaded yet, so there is no current week", opts.Season)
	}
	scores, err := opts.Club.SeasonScores(ctx, opts.Season)
	if err != nil {
		return StandingsResult{}, fmt.Errorf("could not load the %d club scores: %w", opts.Season, err)
	}

	result := StandingsResult{Season: opts.Season, ThroughWeek: throughWeek, Members: make([]Standing, 0, len(scores))}
	for _, s := range scores {
		standing := Standing{Name: s.Name, You: s.MemberID == opts.MemberID, Weeks: make([]WeekPoints, 0, throughWeek)}
		for week := 1; week <= throughWeek; week++ {
			points := s.WeekPoints[week]
			standing.Weeks = append(standing.Weeks, WeekPoints{Week: week, Points: points})
			standing.Points += points
		}
		standing.WeekPoints = s.WeekPoints[throughWeek]
		result.Members = append(result.Members, standing)
	}
	sort.SliceStable(result.Members, func(i, j int) bool {
		a, b := result.Members[i], result.Members[j]
		if a.Points != b.Points {
			return a.Points > b.Points
		}
		return a.Name < b.Name
	})
	for i := range result.Members {
		if i > 0 && result.Members[i].Points == result.Members[i-1].Points {
			result.Members[i].Rank = result.Members[i-1].Rank
		} else {
			result.Members[i].Rank = i + 1
		}
	}
	return result, nil
}

// summarizeStandings is get_standings' short text: the leader and where the
// signed-in club member stands.
func summarizeStandings(r StandingsResult) string {
	head := fmt.Sprintf("%d standings through week %d:", r.Season, r.ThroughWeek)
	if len(r.Members) == 0 {
		return head + " no club members yet."
	}
	leader := r.Members[0]
	text := fmt.Sprintf("%s %s leads with %s.", head, leader.Name, plural(leader.Points, "point"))
	if tied(r.Members, 1) {
		text = fmt.Sprintf("%s %s and others are tied for the lead with %s.", head, leader.Name, plural(leader.Points, "point"))
	}
	for _, m := range r.Members {
		if !m.You {
			continue
		}
		place := ordinal(m.Rank)
		if tied(r.Members, m.Rank) {
			place = "tied for " + place
		}
		return fmt.Sprintf("%s You are %s of %d with %s (%d this week).", text, place, len(r.Members), plural(m.Points, "point"), m.WeekPoints)
	}
	return text
}

// tied reports whether more than one club member holds a rank.
func tied(members []Standing, rank int) bool {
	n := 0
	for _, m := range members {
		if m.Rank == rank {
			n++
		}
	}
	return n > 1
}

// ordinal spells a rank for people: 1st, 2nd, 3rd, 4th, 11th, 21st.
func ordinal(n int) string {
	suffix := "th"
	switch {
	case n%100 >= 11 && n%100 <= 13:
	case n%10 == 1:
		suffix = "st"
	case n%10 == 2:
		suffix = "nd"
	case n%10 == 3:
		suffix = "rd"
	}
	return fmt.Sprintf("%d%s", n, suffix)
}
