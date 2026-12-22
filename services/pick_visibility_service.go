package services

import (
	"context"
	"nfl-app-go/models"
	"time"
)

// PickVisibilityService is the filter the live updates, analytics and /mcp pass
// other members' picks through until they read ClubPicks, which replaces it. It
// judges by the same Reveal Time rules.
type PickVisibilityService struct {
	gameService GameService
	now         func() time.Time
}

// NewPickVisibilityService creates the filter. now is the clock Reveal Time is
// judged by: time.Now in main, a fixed moment in tests.
func NewPickVisibilityService(gameService GameService, now func() time.Time) *PickVisibilityService {
	return &PickVisibilityService{gameService: gameService, now: now}
}

// GetCurrentTime returns the moment picks are judged at.
func (s *PickVisibilityService) GetCurrentTime() time.Time {
	return s.now()
}

// FilterVisibleUserPicks is FilterForViewer for a caller that has only a member
// ID, so never for Admin Mode. viewingUserID is -1 for no particular member.
func (s *PickVisibilityService) FilterVisibleUserPicks(ctx context.Context, userPicks []*models.UserPicks, season, week int, viewingUserID int) ([]*models.UserPicks, error) {
	return s.FilterForViewer(ctx, userPicks, season, week, MemberViewer(viewingUserID))
}

// FilterForViewer keeps the picks the viewer may see and counts the rest by day.
// Picks on games outside the week are dropped.
func (s *PickVisibilityService) FilterForViewer(ctx context.Context, userPicks []*models.UserPicks, season, week int, viewer Viewer) ([]*models.UserPicks, error) {
	games, err := s.weekGames(season, week)
	if err != nil {
		return nil, err
	}
	gameByID := make(map[int]models.Game, len(games))
	for _, game := range games {
		gameByID[game.ID] = game
	}
	now := s.now()
	visible := func(picks []models.Pick) []models.Pick {
		kept, _ := judge(viewer, picks, gameByID, now)
		return kept
	}

	filteredUserPicks := make([]*models.UserPicks, 0, len(userPicks))
	for _, entry := range userPicks {
		if entry == nil {
			continue
		}
		filtered := &models.UserPicks{
			UserID:             entry.UserID,
			UserName:           entry.UserName,
			Record:             entry.Record,
			Picks:              visible(entry.Picks),
			SpreadPicks:        visible(entry.SpreadPicks),
			OverUnderPicks:     visible(entry.OverUnderPicks),
			BonusThursdayPicks: visible(entry.BonusThursdayPicks),
			BonusFridayPicks:   visible(entry.BonusFridayPicks),
			DailyPickGroups:    make(map[string][]models.Pick),
		}
		// A pick can sit in several of the entry's lists: count it once.
		all := append([]models.Pick{}, entry.Picks...)
		all = append(all, entry.BonusThursdayPicks...)
		all = append(all, entry.BonusFridayPicks...)
		for day, picks := range entry.DailyPickGroups {
			all = append(all, picks...)
			if kept := visible(picks); len(kept) > 0 {
				filtered.DailyPickGroups[day] = kept
			}
		}
		_, hidden := judge(viewer, distinctPicks(all), gameByID, now)
		filtered.HiddenPickCounts = countHidden(hidden)

		filteredUserPicks = append(filteredUserPicks, filtered)
	}
	return filteredUserPicks, nil
}

func distinctPicks(picks []models.Pick) []models.Pick {
	seen := make(map[[3]int]bool, len(picks))
	var out []models.Pick
	for _, pick := range picks {
		key := [3]int{pick.UserID, pick.GameID, pick.TeamID}
		if !seen[key] {
			seen[key] = true
			out = append(out, pick)
		}
	}
	return out
}

// weekGames returns the games of one week of a season.
func (s *PickVisibilityService) weekGames(season, week int) ([]models.Game, error) {
	all, err := s.gameService.GetGamesBySeason(season)
	if err != nil {
		return nil, err
	}
	var games []models.Game
	for _, game := range all {
		if game.Week == week {
			games = append(games, game)
		}
	}
	return games, nil
}

// GetNextVisibilityChange returns the week's next Reveal Time, or nil when it
// has none to come.
func (s *PickVisibilityService) GetNextVisibilityChange(ctx context.Context, season, week int) (*time.Time, error) {
	games, err := s.weekGames(season, week)
	if err != nil {
		return nil, err
	}
	now := s.now()
	var next *time.Time
	for _, game := range games {
		if isRevealed(game, now) || game.Date.IsZero() {
			continue
		}
		if at := revealTime(game); next == nil || at.Before(*next) {
			next = &at
		}
	}
	return next, nil
}

// ShouldTriggerVisibilityUpdate reports whether any of the week's games reached
// its Reveal Time since lastCheck.
func (s *PickVisibilityService) ShouldTriggerVisibilityUpdate(ctx context.Context, season, week int, lastCheck time.Time) (bool, error) {
	games, err := s.weekGames(season, week)
	if err != nil {
		return false, err
	}
	now := s.now()
	for _, game := range games {
		if revealsBetween(game, lastCheck, now) {
			return true, nil
		}
	}
	return false, nil
}
