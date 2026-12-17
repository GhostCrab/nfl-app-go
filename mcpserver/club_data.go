// Package mcpserver serves the Parlay Club to club members' AI agents over the
// Model Context Protocol. It owns the tool definitions, their schemas, the
// server instructions and the rules the tools apply (such as the Pick Alert).
//
// It reads club data through one narrow port, ClubData, rather than through
// concrete services, so the rules are testable with an in-memory fake.
package mcpserver

import (
	"context"

	"nfl-app-go/models"
)

// ClubData is the club data port: everything the MCP tools read about games
// and picks, and the one way they write picks. ServiceClubData adapts it over
// the app's existing services.
type ClubData interface {
	// SeasonGames returns every game in a season, in any order.
	SeasonGames(ctx context.Context, season int) ([]models.Game, error)
	// MemberPicks returns a club member's stored picks for one week. A week
	// with no picks returns an empty slice and no error.
	MemberPicks(ctx context.Context, memberID, season, week int) ([]models.Pick, error)
	// VisiblePicks returns every club member's picks for one week exactly as
	// the website would show them to viewerID right now: the site's visibility
	// filter has already withheld every pick whose reveal time hasn't come.
	// The viewer's own picks are included, since the site always shows them.
	VisiblePicks(ctx context.Context, season, week, viewerID int) ([]MemberPicks, error)
	// SeasonScores returns each club member's Daily Parlay points for every
	// scored week of a season, read from the in-memory parlay scorer.
	SeasonScores(ctx context.Context, season int) ([]MemberScores, error)
	// ReplaceScheduledPicks writes a club member's picks for one week through
	// the site's own pick write path. The member's picks on the week's
	// scheduled games become exactly the given picks on scheduled games. Picks
	// on games that have kicked off stay as stored, whatever picks says.
	ReplaceScheduledPicks(ctx context.Context, memberID, season, week int, picks []models.Pick) error
}

// MemberPicks is one club member's picks for a week, after visibility filtering.
type MemberPicks struct {
	MemberID int
	Name     string
	Picks    []models.Pick // only the picks the viewer may see
	Hidden   int           // how many of the member's picks the filter withheld
}

// MemberScores is one club member's points in a season, week by week.
type MemberScores struct {
	MemberID   int
	Name       string
	WeekPoints map[int]int // week -> points; weeks without a score are absent
}
