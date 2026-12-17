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
// and picks. ServiceClubData adapts it over the app's existing services.
type ClubData interface {
	// SeasonGames returns every game in a season, in any order.
	SeasonGames(ctx context.Context, season int) ([]models.Game, error)
	// MemberPicks returns a club member's stored picks for one week. A week
	// with no picks returns an empty slice and no error.
	MemberPicks(ctx context.Context, memberID, season, week int) ([]models.Pick, error)
}
