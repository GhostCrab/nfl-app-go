package mcpserver

import (
	"context"
	"fmt"
	"strings"
	"time"

	"nfl-app-go/models"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// SetPickInput is set_pick's input.
type SetPickInput struct {
	GameID   int    `json:"game_id" jsonschema:"the game's game_id, as list_games and get_today give it"`
	PickType string `json:"pick_type" jsonschema:"spread for a Spread Pick, or over_under for an Over/Under Pick"`
	Side     string `json:"side" jsonschema:"for a Spread Pick, the abbreviation of one of the game's two teams; for an Over/Under Pick, over or under"`
}

// RemovePickInput is remove_pick's input.
type RemovePickInput struct {
	GameID   int    `json:"game_id" jsonschema:"the game's game_id, as list_games and get_today give it"`
	PickType string `json:"pick_type" jsonschema:"spread for the Spread Pick, or over_under for the Over/Under Pick"`
}

// PickAction is what a write tool did.
type PickAction string

const (
	PickCreated   PickAction = "created"
	PickChanged   PickAction = "changed"
	PickUnchanged PickAction = "unchanged"
	PickRemoved   PickAction = "removed"
	PickNotFound  PickAction = "not_found"
	PickRefused   PickAction = "refused" // the game has kicked off, or is off the board
)

// SetPickResult is set_pick's structured content.
type SetPickResult struct {
	Action      PickAction `json:"action" jsonschema:"created, changed, unchanged, or refused when the game has kicked off or has no line once the week's Locked Line has taken effect"`
	Reason      string     `json:"reason,omitempty" jsonschema:"why the pick was refused; present only when action is refused"`
	Previous    *Pick      `json:"previous,omitempty" jsonschema:"the club member's pick of this type on the game before the call; absent when there was none"`
	Current     *Pick      `json:"current,omitempty" jsonschema:"the club member's pick of this type on the game after the call; absent when there is none"`
	Season      int        `json:"season"`
	Week        int        `json:"week" jsonschema:"the NFL week the game belongs to"`
	LineLocked  bool       `json:"line_locked" jsonschema:"whether the week's Locked Line has taken effect; until it does, posted spreads and totals can still move"`
	LineLocksAt string     `json:"line_locks_at" jsonschema:"when the week's Locked Line takes effect, RFC 3339 with the Pacific offset. Every pick is graded against it, whenever the pick was made"`
}

// RemovePickResult is remove_pick's structured content.
type RemovePickResult struct {
	Action  PickAction `json:"action" jsonschema:"removed, not_found when there was no such pick, or refused when the game has kicked off or has no line once the week's Locked Line has taken effect"`
	Reason  string     `json:"reason,omitempty" jsonschema:"why the removal was refused; present only when action is refused"`
	Removed *Pick      `json:"removed,omitempty" jsonschema:"the pick that was removed; present only when action is removed"`
	Season  int        `json:"season"`
	Week    int        `json:"week" jsonschema:"the NFL week the game belongs to"`
}

func addSetPick(server *mcp.Server, opts Options) {
	mcp.AddTool(server, &mcp.Tool{
		Name:  "set_pick",
		Title: "Make or change a pick",
		Description: "Make or change one of the club member's picks on a game of the current season that has not " +
			"kicked off: a Spread Pick (pick_type spread, side one of the game's team abbreviations) or an Over/Under " +
			"Pick (pick_type over_under, side over or under). A game holds at most one Spread Pick and one Over/Under " +
			"Pick per club member, so setting a type the member already has switches it, and repeating a request " +
			"reports unchanged. Every other pick the member has is left as it is. Picks lock at kickoff: on a game " +
			"that has kicked off, action is refused with the reason. A game with no line once the week's Locked Line " +
			"has taken effect cannot be picked either. Making a pick does not lock a line: every pick in the week is " +
			"graded against the week's Locked Line (line_locked, line_locks_at).",
		InputSchema: pickInputSchema[SetPickInput](),
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:    false,
			IdempotentHint:  true,
			DestructiveHint: boolPtr(true), // switching a pick replaces the previous one
			OpenWorldHint:   boolPtr(false),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in SetPickInput) (*mcp.CallToolResult, SetPickResult, error) {
		result, summary, err := setPick(ctx, opts, in)
		if err != nil {
			return nil, SetPickResult{}, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: summary}}}, result, nil
	})
}

func addRemovePick(server *mcp.Server, opts Options) {
	mcp.AddTool(server, &mcp.Tool{
		Name:  "remove_pick",
		Title: "Remove a pick",
		Description: "Remove the club member's Spread Pick (pick_type spread) or Over/Under Pick (pick_type over_under) " +
			"from a game of the current season that has not kicked off. Every other pick the member has is left as " +
			"it is. Removing a pick the member doesn't have reports not_found. Picks lock at kickoff: on a game that " +
			"has kicked off, or that has no line once the week's Locked Line has taken effect, action is refused with " +
			"the reason.",
		InputSchema: pickInputSchema[RemovePickInput](),
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:    false,
			DestructiveHint: boolPtr(true),
			OpenWorldHint:   boolPtr(false),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in RemovePickInput) (*mcp.CallToolResult, RemovePickResult, error) {
		result, summary, err := removePick(ctx, opts, in)
		if err != nil {
			return nil, RemovePickResult{}, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: summary}}}, result, nil
	})
}

// pickInputSchema infers a write tool's input schema and lists pick_type's two
// values, so an agent sees them without reading the description.
func pickInputSchema[In any]() *jsonschema.Schema {
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		panic(fmt.Sprintf("pick tool input schema: %v", err))
	}
	schema.Properties["pick_type"].Enum = []any{string(models.PickTypeSpread), string(models.PickTypeOverUnder)}
	return schema
}

// pickTarget is the game and pick type a write tool acts on, with the club
// member's stored picks for that game's week.
type pickTarget struct {
	game        models.Game
	seasonGames []models.Game // every game in the current season
	pickType    models.PickType
	weekPicks   []models.Pick
	existing    *models.Pick // the member's stored pick of this type on the game, if any
}

// loadTarget finds the game and decodes the pick type. An unknown game, a
// game outside the current season or an unknown pick type is an error.
func loadTarget(ctx context.Context, opts Options, gameID int, pickTypeIn string) (pickTarget, error) {
	var pickType models.PickType
	switch pickTypeIn {
	case string(models.PickTypeSpread):
		pickType = models.PickTypeSpread
	case string(models.PickTypeOverUnder):
		pickType = models.PickTypeOverUnder
	default:
		return pickTarget{}, fmt.Errorf("pick_type %q is not a pick type: use spread or over_under", pickTypeIn)
	}

	games, err := opts.Club.SeasonGames(ctx, opts.Season)
	if err != nil {
		return pickTarget{}, fmt.Errorf("could not load the %d schedule: %w", opts.Season, err)
	}
	t := pickTarget{seasonGames: games, pickType: pickType}
	found := false
	for _, g := range games {
		if g.ID == gameID {
			t.game, found = g, true
			break
		}
	}
	if !found {
		return pickTarget{}, fmt.Errorf("game %d is not a game in the %d season; list_games gives each game's game_id", gameID, opts.Season)
	}

	t.weekPicks, err = opts.Club.MemberPicks(ctx, opts.MemberID, opts.Season, t.game.Week)
	if err != nil {
		return pickTarget{}, fmt.Errorf("could not load your week %d picks: %w", t.game.Week, err)
	}
	for i, p := range t.weekPicks {
		if t.matches(p) {
			t.existing = &t.weekPicks[i]
			break
		}
	}
	return t, nil
}

// matches reports whether a stored pick is the member's pick of this type on this game.
func (t pickTarget) matches(p models.Pick) bool {
	return p.GameID == t.game.ID && t.pickType == models.DeterminePickTypeFromLegacyTeamID(p.TeamID)
}

// lockedReason says why a pick on the game can't be made, changed or removed,
// or returns "" while it is open to picks. The pick service holds the same
// locks: Kickoff, and a game off the board, with no line once its week's
// Locked Line has taken effect.
func (t pickTarget) lockedReason(now time.Time) string {
	if !t.game.PastKickoff() {
		if models.IsOffTheBoard(t.game, t.seasonGames, now) {
			return fmt.Sprintf("%s cannot be picked: it has no line, and week %d's Locked Line has taken effect, so it never will.",
				matchup(t.game), t.game.Week)
		}
		return ""
	}
	state := string(t.game.State)
	switch t.game.State {
	case models.GameStateInPlay:
		state = "in play"
	case models.GameStateCompleted:
		state = "final"
	}
	return fmt.Sprintf("Picks on %s are locked: the game is %s, and a pick can be made, changed or removed only before kickoff.",
		matchup(t.game), state)
}

// storedAfterWrite re-reads the member's week once a write has landed and
// returns their stored pick of this type on the game, or nil. A game that
// kicked off after the tool read it keeps its stored pick, so the write may
// not have changed it.
func (t pickTarget) storedAfterWrite(ctx context.Context, opts Options) (*models.Pick, error) {
	picks, err := opts.Club.MemberPicks(ctx, opts.MemberID, opts.Season, t.game.Week)
	if err != nil {
		return nil, fmt.Errorf("saved, but could not read your week %d picks back: %w", t.game.Week, err)
	}
	for i := range picks {
		if t.matches(picks[i]) {
			return &picks[i], nil
		}
	}
	return nil, nil
}

// beatenByKickoff is the reason given when the game kicked off between the
// tool reading it and the write landing.
func (t pickTarget) beatenByKickoff() string {
	return fmt.Sprintf("%s kicked off before the change could be saved, and picks lock at kickoff, so the pick is as it was.", matchup(t.game))
}

// replacing returns the member's week picks with this game's pick of this
// type taken out and replacement, if any, put in its place.
func (t pickTarget) replacing(replacement *models.Pick) []models.Pick {
	out := make([]models.Pick, 0, len(t.weekPicks)+1)
	for _, p := range t.weekPicks {
		if t.matches(p) {
			continue
		}
		out = append(out, p)
	}
	if replacement != nil {
		out = append(out, *replacement)
	}
	return out
}

// label names the pick for summaries, for example "DET @ KC Spread Pick".
func (t pickTarget) label() string {
	if t.pickType == models.PickTypeOverUnder {
		return matchup(t.game) + " Over/Under Pick"
	}
	return matchup(t.game) + " Spread Pick"
}

// teamIDForSide encodes the requested side as the team ID the pick is stored
// under. An invalid side for the pick type is an error.
func (t pickTarget) teamIDForSide(side string) (int, error) {
	if t.pickType == models.PickTypeOverUnder {
		id, ok := models.OverUnderLegacyTeamID(strings.ToLower(strings.TrimSpace(side)))
		if !ok {
			return 0, fmt.Errorf("an Over/Under Pick's side is over or under, not %q", side)
		}
		return id, nil
	}
	if id, ok := models.ESPNTeamID(strings.ToUpper(strings.TrimSpace(side))); ok && teamInGame(t.game, id) != "" {
		return id, nil
	}
	return 0, fmt.Errorf("%q is not a team in %s: a Spread Pick's side is %s or %s",
		side, matchup(t.game), t.game.Away, t.game.Home)
}

func setPick(ctx context.Context, opts Options, in SetPickInput) (SetPickResult, string, error) {
	t, err := loadTarget(ctx, opts, in.GameID, in.PickType)
	if err != nil {
		return SetPickResult{}, "", err
	}
	teamID, err := t.teamIDForSide(in.Side)
	if err != nil {
		return SetPickResult{}, "", err
	}

	// The week has a game, so it has a lock time.
	weekLock := weekLineLock(t.game.Week, t.seasonGames, opts.Now())
	result := SetPickResult{
		Season:      opts.Season,
		Week:        t.game.Week,
		LineLocked:  weekLock.locked,
		LineLocksAt: pacificRFC3339(weekLock.at),
	}
	if t.existing != nil {
		previous := toPick(*t.existing, t.game)
		result.Previous = &previous
		result.Current = &previous
	}
	lock := weekLock.describe()

	if reason := t.lockedReason(opts.Now()); reason != "" {
		result.Action, result.Reason = PickRefused, reason
		return result, reason, nil
	}
	if t.existing != nil && t.existing.TeamID == teamID {
		result.Action = PickUnchanged
		return result, fmt.Sprintf("%s is already %s; nothing changed. %s", t.label(), result.Current.Side, lock), nil
	}

	pick := models.Pick{
		GameID:   t.game.ID,
		TeamID:   teamID,
		PickType: t.pickType,
		Result:   models.PickResultPending,
		UserID:   opts.MemberID,
		Season:   opts.Season,
		Week:     t.game.Week,
		Source:   models.PickSourceAgent,
	}
	if err := opts.Club.ReplaceScheduledPicks(ctx, opts.MemberID, opts.Season, t.game.Week, t.replacing(&pick)); err != nil {
		return SetPickResult{}, "", fmt.Errorf("could not save your pick: %w", err)
	}
	stored, err := t.storedAfterWrite(ctx, opts)
	if err != nil {
		return SetPickResult{}, "", err
	}
	if stored == nil || stored.TeamID != teamID {
		result.Current = nil
		if stored != nil {
			kept := toPick(*stored, t.game)
			result.Current = &kept
		}
		result.Action, result.Reason = PickRefused, t.beatenByKickoff()
		return result, result.Reason, nil
	}
	current := toPick(pick, t.game)
	result.Current = &current
	if result.Previous == nil {
		result.Action = PickCreated
		return result, fmt.Sprintf("Made %s: %s. %s", t.label(), current.Side, lock), nil
	}
	result.Action = PickChanged
	return result, fmt.Sprintf("Changed %s from %s to %s. %s", t.label(), result.Previous.Side, current.Side, lock), nil
}

func removePick(ctx context.Context, opts Options, in RemovePickInput) (RemovePickResult, string, error) {
	t, err := loadTarget(ctx, opts, in.GameID, in.PickType)
	if err != nil {
		return RemovePickResult{}, "", err
	}
	result := RemovePickResult{Season: opts.Season, Week: t.game.Week}
	if reason := t.lockedReason(opts.Now()); reason != "" {
		result.Action, result.Reason = PickRefused, reason
		return result, reason, nil
	}
	if t.existing == nil {
		result.Action = PickNotFound
		return result, fmt.Sprintf("You have no %s, so there was nothing to remove.", t.label()), nil
	}

	if err := opts.Club.ReplaceScheduledPicks(ctx, opts.MemberID, opts.Season, t.game.Week, t.replacing(nil)); err != nil {
		return RemovePickResult{}, "", fmt.Errorf("could not remove your pick: %w", err)
	}
	if stored, err := t.storedAfterWrite(ctx, opts); err != nil {
		return RemovePickResult{}, "", err
	} else if stored != nil {
		result.Action, result.Reason = PickRefused, t.beatenByKickoff()
		return result, result.Reason, nil
	}
	removed := toPick(*t.existing, t.game)
	result.Action, result.Removed = PickRemoved, &removed
	return result, fmt.Sprintf("Removed %s (%s).", t.label(), removed.Side), nil
}
