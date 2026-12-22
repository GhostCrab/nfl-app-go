package services

import (
	"context"
	"time"

	"nfl-app-go/logging"
)

// VisibilityTimerService shows picks on open dashboards when their Reveal Time
// comes. Every minute it asks ClubPicks which weeks had a Reveal Time since its
// last check, and refreshes those.
//
// It covers Reveal Times that pass. A pick that is revealed or hidden because its
// game changed (Kickoff, a new start time) goes out with that change, and a
// dashboard that lost its stream, as in a restart, refetches when it is back.
type VisibilityTimerService struct {
	clubPicks *ClubPicks
	season    int
	refresh   func(season, week int) error
	now       func() time.Time
	checked   time.Time // open dashboards show every reveal up to here
	stop      chan struct{}
	stopped   chan struct{}
}

// NewVisibilityTimerService creates the timer for a season. refresh sends open
// dashboards a week's picks as they may be seen now, and returns an error when
// some were sent nothing. now is time.Now in main.
func NewVisibilityTimerService(clubPicks *ClubPicks, season int, refresh func(season, week int) error, now func() time.Time) *VisibilityTimerService {
	return &VisibilityTimerService{
		clubPicks: clubPicks,
		season:    season,
		refresh:   refresh,
		now:       now,
		checked:   now(),
		stop:      make(chan struct{}),
		stopped:   make(chan struct{}),
	}
}

// Start checks every minute until Stop. Call it once.
func (s *VisibilityTimerService) Start() {
	go func() {
		defer close(s.stopped)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				s.Check(context.Background())
			case <-s.stop:
				return
			}
		}
	}()
	logging.Info("VisibilityTimerService: Started monitoring pick visibility changes")
}

// Stop ends the checks Start began and waits for one under way.
func (s *VisibilityTimerService) Stop() {
	close(s.stop)
	<-s.stopped
}

// Check refreshes the weeks with a Reveal Time since the last check. If the
// games can't be read or a refresh fails, the next check covers the same time
// again, so a reveal is late rather than lost. Start calls it; calls must not
// overlap.
func (s *VisibilityTimerService) Check(ctx context.Context) {
	now := s.now()
	weeks, err := s.clubPicks.RevealedBetween(ctx, s.season, s.checked, now)
	if err != nil {
		logging.Errorf("VisibilityTimerService: checking again next time: %v", err)
		return
	}
	failed := false
	for _, week := range weeks {
		logging.Infof("VisibilityTimerService: picks revealed in week %d, refreshing it", week)
		if err := s.refresh(s.season, week); err != nil {
			logging.Errorf("VisibilityTimerService: refreshing week %d again next time: %v", week, err)
			failed = true
		}
	}
	if !failed {
		s.checked = now
	}
}
