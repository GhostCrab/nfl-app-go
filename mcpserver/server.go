package mcpserver

import (
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Options configures one MCP server, which serves exactly one club member.
type Options struct {
	Club     ClubData
	Season   int              // the configured current season; tools never read other seasons
	MemberID int              // the club member every tool acts as
	Now      func() time.Time // the clock; defaults to time.Now
}

// NewServer builds an MCP server that acts as opts.MemberID and no one else.
// The HTTP handler builds one per session, from the authenticated identity.
func NewServer(opts Options) *mcp.Server {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	server := mcp.NewServer(
		&mcp.Implementation{Name: "nfl-parlay-club", Title: "NFL Parlay Club", Version: "1.0.0"},
		&mcp.ServerOptions{Instructions: instructions},
	)
	addGetToday(server, opts)
	addListGames(server, opts)
	addGetMyPicks(server, opts)
	addGetClubPicks(server, opts)
	addGetStandings(server, opts)
	addSetPick(server, opts)
	addRemovePick(server, opts)
	return server
}

// instructions are sent to every agent when it connects, so it can reason about
// the club without the club member explaining the rules.
const instructions = `NFL Parlay Club: a pick'em pool for NFL games. You act for one club member, the one who signed in, and only for them.

Rules:
- Picks: a Spread Pick takes one team to cover the point spread; an Over/Under Pick says the combined score lands over or under the posted total. A game can carry one Spread Pick and one Over/Under Pick from the same club member.
- Game Days: games are grouped by their kickoff date in Pacific time (America/Los_Angeles). "Today" always means today's Pacific-time date, and every kickoff time is given in Pacific time.
- Daily Parlays: each Game Day's picks are scored together as a Daily Parlay. A Daily Parlay needs at least two picks on that Game Day; a Spread Pick and an Over/Under Pick on one game count as two. Any losing pick zeroes the day, and the day scores nothing while any of its picks is still pending. A push neither scores nor fails the day, but it still counts toward the two-pick minimum. A pick on a game that is postponed or cancelled is void, and scores like a push. A won Daily Parlay earns one point per winning pick.
- Pick Alert: raised when the club member has fewer than two picks on today's Game Day and at least one of today's games has not kicked off yet, so there is still time to save the Daily Parlay.
- Kickoff locks: a pick can be made, changed or removed only until its game kicks off.
- Locked Lines: every pick in a week is graded against that week's Locked Line, the spread and total frozen at Wednesday 10 PM PT before the week's first game (Tuesday 11:59 PM PT when the week opens on a Wednesday). Until then the posted lines can still move. Making a pick does not lock a line, so never tell the club member a pick is locked in at the number they saw.`
