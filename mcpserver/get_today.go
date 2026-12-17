package mcpserver

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"nfl-app-go/models"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TodayResult is get_today's structured content.
type TodayResult struct {
	Today       string   `json:"today" jsonschema:"today's Pacific-time date, YYYY-MM-DD"`
	HasGames    bool     `json:"has_games" jsonschema:"whether any game kicks off today (Pacific time)"`
	GameDay     *GameDay `json:"game_day,omitempty" jsonschema:"today's Game Day; present only when has_games is true"`
	NextGameDay *GameDay `json:"next_game_day,omitempty" jsonschema:"the next Game Day this season; present only when has_games is false and one remains"`
}

// GameDay is one Pacific-time date's games, the club member's picks on them,
// and the Daily Parlay and Pick Alert they add up to.
type GameDay struct {
	Date           string      `json:"date" jsonschema:"the Game Day's Pacific-time date, YYYY-MM-DD"`
	Week           int         `json:"week" jsonschema:"the NFL week the Game Day's games belong to"`
	FirstKickoff   string      `json:"first_kickoff" jsonschema:"the earliest kickoff, RFC 3339 with the Pacific offset"`
	LineLocked     bool        `json:"line_locked" jsonschema:"whether the Game Day's week's Locked Line has taken effect; until it does, posted spreads and totals can still move"`
	LineLocksAt    string      `json:"line_locks_at" jsonschema:"when the Game Day's week's Locked Line takes effect, RFC 3339 with the Pacific offset. Every pick in the week is graded against it"`
	Games          []Game      `json:"games" jsonschema:"the Game Day's games in kickoff order"`
	MyPicks        []Pick      `json:"my_picks" jsonschema:"the club member's picks on this Game Day"`
	UnstartedGames int         `json:"unstarted_games" jsonschema:"how many of the Game Day's games have not kicked off"`
	DailyParlay    DailyParlay `json:"daily_parlay"`
	PickAlert      PickAlert   `json:"pick_alert"`

	lock lineLock // the week's Locked Line, for the text summary
}

// Game is one game as an agent sees it.
type Game struct {
	GameID         int      `json:"game_id"`
	Matchup        string   `json:"matchup" jsonschema:"AWAY @ HOME team abbreviations"`
	Away           string   `json:"away"`
	Home           string   `json:"home"`
	Kickoff        string   `json:"kickoff" jsonschema:"kickoff time, RFC 3339 with the Pacific offset"`
	KickoffDisplay string   `json:"kickoff_display" jsonschema:"kickoff time for people, for example 5:15 PM PT"`
	HomeSpread     *float64 `json:"home_spread,omitempty" jsonschema:"the home team's point spread; negative means the home team is favored. Absent when no line is posted"`
	Spread         string   `json:"spread,omitempty" jsonschema:"the favorite and its spread, for example KC -3.5, or PK"`
	Total          *float64 `json:"total,omitempty" jsonschema:"the over/under total. Absent when no line is posted"`
	State          string   `json:"state" jsonschema:"scheduled, in_play, completed, postponed or cancelled. Picks lock once a game leaves scheduled, and picks on a postponed or cancelled game are void"`
	Score          *Score   `json:"score,omitempty" jsonschema:"present once the game is in play or completed"`
}

// Score is a game's score.
type Score struct {
	Away int `json:"away"`
	Home int `json:"home"`
}

// Pick is one of the club member's picks as an agent sees it.
type Pick struct {
	GameID    int    `json:"game_id"`
	Matchup   string `json:"matchup"`
	PickType  string `json:"pick_type" jsonschema:"spread or over_under"`
	Side      string `json:"side" jsonschema:"the team abbreviation for a Spread Pick, or over or under"`
	Result    string `json:"result" jsonschema:"pending, win, loss, push, or void when the game was postponed or cancelled (a void pick scores like a push)"`
	GameState string `json:"game_state" jsonschema:"the picked game's state"`
}

// ParlayStatus is where a Game Day's Daily Parlay stands.
type ParlayStatus string

const (
	ParlayNotEligible ParlayStatus = "not_eligible" // fewer than two picks
	ParlayPending     ParlayStatus = "pending"
	ParlayWon         ParlayStatus = "won"
	ParlayLost        ParlayStatus = "lost"
	ParlayPush        ParlayStatus = "push" // every pick pushed or void
)

// DailyParlay is how a Game Day's picks score.
type DailyParlay struct {
	Status ParlayStatus `json:"status" jsonschema:"not_eligible (fewer than two picks), pending, won, lost, or push (every pick pushed or void)"`
	Points int          `json:"points" jsonschema:"points earned: the number of winning picks once the Daily Parlay is won, otherwise 0"`
}

// PickAlert warns that the club member's Daily Parlay needs more picks while
// there is still time to make them.
type PickAlert struct {
	Active         bool `json:"active" jsonschema:"true when the member has fewer than two picks on the Game Day and at least one of its games has not kicked off"`
	PicksMade      int  `json:"picks_made"`
	PicksNeeded    int  `json:"picks_needed" jsonschema:"picks still needed to reach the two-pick minimum"`
	UnstartedGames int  `json:"unstarted_games"`
}

func addGetToday(server *mcp.Server, opts Options) {
	mcp.AddTool(server, &mcp.Tool{
		Name:  "get_today",
		Title: "Today's Game Day",
		Description: "Describe today's Game Day (Pacific time) for the signed-in club member: each game with kickoff, " +
			"spread, total, state and score; the member's picks today; how many games have not kicked off; the Daily " +
			"Parlay status and points; and the Pick Alert. A Pick Alert is active when the member has fewer than two " +
			"picks today and at least one of today's games has not kicked off; a Spread Pick and an Over/Under Pick on " +
			"one game count as two. On a day with no games, has_games is false and next_game_day describes the next " +
			"Game Day, including the Pick Alert it would raise. Each Game Day reports its week's line_locked and " +
			"line_locks_at: every pick in the week is graded against the week's Locked Line, the spread and total " +
			"frozen at line_locks_at (Wednesday 10 PM PT before the week's first game, or Tuesday 11:59 PM PT when the " +
			"week opens on a Wednesday). Until then posted lines can still move, and making a pick does not lock a line. " +
			"Today's Game Day is always past its week's lock; next_game_day's week may not be.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(false)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, TodayResult, error) {
		result, err := today(ctx, opts)
		if err != nil {
			return nil, TodayResult{}, err
		}
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: summarizeToday(result)}},
		}, result, nil
	})
}

func boolPtr(b bool) *bool { return &b }

func today(ctx context.Context, opts Options) (TodayResult, error) {
	games, err := opts.Club.SeasonGames(ctx, opts.Season)
	if err != nil {
		return TodayResult{}, fmt.Errorf("could not load the %d schedule: %w", opts.Season, err)
	}
	date := pacificDate(opts.Now())
	byDate := gamesByPacificDate(games)

	result := TodayResult{Today: date}
	if todays := byDate[date]; len(todays) > 0 {
		day, err := buildGameDay(ctx, opts, games, date, todays)
		if err != nil {
			return TodayResult{}, err
		}
		result.HasGames = true
		result.GameDay = &day
		return result, nil
	}
	if next := nextDateAfter(byDate, date); next != "" {
		day, err := buildGameDay(ctx, opts, games, next, byDate[next])
		if err != nil {
			return TodayResult{}, err
		}
		result.NextGameDay = &day
	}
	return result, nil
}

func pacificDate(t time.Time) string {
	return t.In(models.GetPacificTimeLocation()).Format("2006-01-02")
}

// gamesByPacificDate groups games into Game Days, each in kickoff order.
func gamesByPacificDate(games []models.Game) map[string][]models.Game {
	byDate := make(map[string][]models.Game)
	for _, g := range games {
		d := g.GetGameDateInPacific()
		byDate[d] = append(byDate[d], g)
	}
	for _, day := range byDate {
		sort.SliceStable(day, func(i, j int) bool { return day[i].Date.Before(day[j].Date) })
	}
	return byDate
}

// nextDateAfter returns the earliest Game Day date after date, or "" if none.
func nextDateAfter(byDate map[string][]models.Game, date string) string {
	next := ""
	for d := range byDate {
		if d > date && (next == "" || d < next) {
			next = d
		}
	}
	return next
}

// buildGameDay describes one Game Day's games. seasonGames is the whole
// season, because the week's Locked Line depends on its first game, which may
// fall on an earlier Game Day.
func buildGameDay(ctx context.Context, opts Options, seasonGames []models.Game, date string, games []models.Game) (GameDay, error) {
	week := games[0].Week
	// The week has at least this Game Day's games, so it has a lock time.
	lock := weekLineLock(week, seasonGames, opts.Now())
	day := GameDay{
		Date:         date,
		Week:         week,
		FirstKickoff: pacificRFC3339(games[0].Date),
		LineLocked:   lock.locked,
		LineLocksAt:  pacificRFC3339(lock.at),
		Games:        make([]Game, 0, len(games)),
		lock:         lock,
	}
	for _, g := range games {
		day.Games = append(day.Games, toGame(g))
		if !g.PastKickoff() {
			day.UnstartedGames++
		}
	}

	picks, err := memberPicksOn(ctx, opts, games)
	if err != nil {
		return GameDay{}, err
	}
	day.MyPicks = toPicks(picks, games)
	day.DailyParlay = dailyParlay(picks)
	day.PickAlert = pickAlert(len(picks), day.UnstartedGames)
	return day, nil
}

// memberPicksOn returns the club member's picks on the given games, in the
// games' kickoff order, with each game's Spread Pick before its Over/Under Pick.
func memberPicksOn(ctx context.Context, opts Options, games []models.Game) ([]models.Pick, error) {
	weeks := make(map[int]bool)
	for _, g := range games {
		weeks[g.Week] = true
	}
	var picks []models.Pick
	for week := range weeks {
		weekPicks, err := opts.Club.MemberPicks(ctx, opts.MemberID, opts.Season, week)
		if err != nil {
			return nil, fmt.Errorf("could not load your week %d picks: %w", week, err)
		}
		picks = append(picks, weekPicks...)
	}
	return picksOn(picks, games), nil
}

// picksOn returns the picks on the given games, in the games' order, with each
// game's Spread Pick before its Over/Under Pick.
func picksOn(picks []models.Pick, games []models.Game) []models.Pick {
	order := make(map[int]int, len(games))
	for i, g := range games {
		order[g.ID] = i
	}
	var on []models.Pick
	for _, p := range picks {
		if _, ok := order[p.GameID]; ok {
			on = append(on, p)
		}
	}
	sort.SliceStable(on, func(i, j int) bool {
		if order[on[i].GameID] != order[on[j].GameID] {
			return order[on[i].GameID] < order[on[j].GameID]
		}
		return pickType(on[i]) == models.PickTypeSpread && pickType(on[j]) != models.PickTypeSpread
	})
	return on
}

// pickAlert applies the Pick Alert rule: fewer than two picks on the Game Day
// while at least one of its games has not kicked off. Each pick counts, so a
// Spread Pick and an Over/Under Pick on one game make two.
func pickAlert(picksMade, unstartedGames int) PickAlert {
	needed := 2 - picksMade
	if needed < 0 {
		needed = 0
	}
	return PickAlert{
		Active:         needed > 0 && unstartedGames > 0,
		PicksMade:      picksMade,
		PicksNeeded:    needed,
		UnstartedGames: unstartedGames,
	}
}

// dailyParlay reports how a Game Day's picks score, using the same points rule
// as Daily Parlay scoring.
func dailyParlay(picks []models.Pick) DailyParlay {
	if len(picks) < 2 {
		return DailyParlay{Status: ParlayNotEligible}
	}
	pending, pushes := false, 0
	for _, p := range picks {
		switch p.Result {
		case models.PickResultLoss:
			return DailyParlay{Status: ParlayLost}
		case models.PickResultPush, models.PickResultVoid:
			pushes++
		case models.PickResultWin:
		default:
			pending = true
		}
	}
	switch {
	case pending:
		return DailyParlay{Status: ParlayPending}
	case pushes == len(picks):
		return DailyParlay{Status: ParlayPush}
	default:
		return DailyParlay{Status: ParlayWon, Points: models.CalculateDailyParlayPoints(picks)}
	}
}

func toGame(g models.Game) Game {
	out := Game{
		GameID:         g.ID,
		Matchup:        matchup(g),
		Away:           g.Away,
		Home:           g.Home,
		Kickoff:        pacificRFC3339(g.Date),
		KickoffDisplay: pacificClock(g.Date),
		State:          string(g.State),
	}
	if g.Odds != nil {
		homeSpread := g.Odds.Spread
		out.HomeSpread = &homeSpread
		out.Spread = spreadDisplay(g)
		if g.Odds.OU > 0 {
			total := g.Odds.OU
			out.Total = &total
		}
	}
	if g.State == models.GameStateInPlay || g.State == models.GameStateCompleted {
		out.Score = &Score{Away: g.AwayScore, Home: g.HomeScore}
	}
	return out
}

// spreadDisplay names the favorite and its spread, for example "KC -3.5".
func spreadDisplay(g models.Game) string {
	switch s := g.Odds.Spread; {
	case s < 0:
		return g.Home + " " + strconv.FormatFloat(s, 'f', -1, 64)
	case s > 0:
		return g.Away + " -" + strconv.FormatFloat(s, 'f', -1, 64)
	default:
		return "PK"
	}
}

// toPicks describes picks on the given games, which must include each pick's game.
func toPicks(picks []models.Pick, games []models.Game) []Pick {
	gameByID := make(map[int]models.Game, len(games))
	for _, g := range games {
		gameByID[g.ID] = g
	}
	out := make([]Pick, 0, len(picks))
	for _, p := range picks {
		out = append(out, toPick(p, gameByID[p.GameID]))
	}
	return out
}

func toPick(p models.Pick, g models.Game) Pick {
	return Pick{
		GameID:    p.GameID,
		Matchup:   matchup(g),
		PickType:  string(pickType(p)),
		Side:      pickSide(p, g),
		Result:    string(p.Result),
		GameState: string(g.State),
	}
}

// pickType decodes a stored pick's type from its team ID, the storage format's
// source of truth; the stored pick_type is derived from it and could drift.
func pickType(p models.Pick) models.PickType {
	return models.DeterminePickTypeFromLegacyTeamID(p.TeamID)
}

// pickSide decodes a stored pick's side: over or under for an Over/Under Pick,
// otherwise the team its team ID names, spelled as the game spells it.
func pickSide(p models.Pick, g models.Game) string {
	if side := models.OverUnderSideFromLegacyTeamID(p.TeamID); side != "" {
		return side
	}
	if team := teamInGame(g, p.TeamID); team != "" {
		return team
	}
	if abbr, ok := models.TeamAbbreviation(p.TeamID); ok {
		return abbr
	}
	return fmt.Sprintf("team %d", p.TeamID)
}

// teamInGame returns whichever of the game's teams has the ESPN team ID,
// spelled as the game spells it, or "" when neither does.
func teamInGame(g models.Game, teamID int) string {
	for _, team := range []string{g.Away, g.Home} {
		if id, ok := models.ESPNTeamID(team); ok && id == teamID {
			return team
		}
	}
	return ""
}

func matchup(g models.Game) string { return g.Away + " @ " + g.Home }

// summarizeToday is get_today's short text, which simple agents can relay verbatim.
func summarizeToday(r TodayResult) string {
	switch {
	case r.HasGames:
		return fmt.Sprintf("Today (%s, week %d): %s", r.Today, r.GameDay.Week, describeGameDay(*r.GameDay, false))
	case r.NextGameDay != nil:
		d := r.NextGameDay
		return fmt.Sprintf("No games today (%s). Next Game Day: %s %s (week %d): %s",
			r.Today, weekdayOf(d.Date), d.Date, d.Week, describeGameDay(*d, true))
	default:
		return fmt.Sprintf("No games today (%s), and no Game Days remain this season.", r.Today)
	}
}

func describeGameDay(d GameDay, upcoming bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s, first kickoff %s. You have %s",
		plural(len(d.Games), "game"), d.Games[0].KickoffDisplay, plural(len(d.MyPicks), "pick"))
	if !upcoming {
		fmt.Fprintf(&b, "; Daily Parlay %s", describeDailyParlay(d.DailyParlay))
	}
	b.WriteString(".")
	if d.PickAlert.Active {
		if upcoming {
			b.WriteString(" That would raise a Pick Alert:")
		} else {
			b.WriteString(" Pick Alert:")
		}
		fmt.Fprintf(&b, " %s needed, and %s not kicked off yet.",
			plural(d.PickAlert.PicksNeeded, "more pick"), describeUnstarted(d.PickAlert.UnstartedGames))
	}
	b.WriteString(" " + d.lock.describe())
	return b.String()
}

func describeDailyParlay(p DailyParlay) string {
	switch p.Status {
	case ParlayWon:
		return "won, " + plural(p.Points, "point")
	case ParlayNotEligible:
		return "not eligible (fewer than two picks)"
	case ParlayPush:
		return "pushed, 0 points"
	default:
		return string(p.Status)
	}
}

func describeUnstarted(n int) string {
	if n == 1 {
		return "1 game has"
	}
	return fmt.Sprintf("%d games have", n)
}

func weekdayOf(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return ""
	}
	return t.Weekday().String()
}

func plural(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
