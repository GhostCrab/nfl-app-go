package services

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"nfl-app-go/logging"
	"nfl-app-go/models"
)

type oddsStandIn func(*http.Request) (*http.Response, error)

func (f oddsStandIn) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Lines ESPN hasn't posted yet are routine, and logging them as errors buried
// the real failures: 784 of a day's 785 errors on the live site (2026-12-28).
func TestOnlyAFailedOddsFetchIsLoggedAsAnError(t *testing.T) {
	respond := func(status int, body string) oddsStandIn {
		return func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
		}
	}
	for _, tc := range []struct {
		name  string
		espn  oddsStandIn
		level string
	}{
		{"no line posted yet", respond(http.StatusOK, `{"items":[]}`), "INFO"},
		{"ESPN refuses", respond(http.StatusInternalServerError, ""), "ERROR"},
		{"an answer that isn't odds", respond(http.StatusOK, "<html>"), "ERROR"},
		{"no connection", func(*http.Request) (*http.Response, error) { return nil, errors.New("connection reset") }, "ERROR"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logged bytes.Buffer
			espn := NewESPNService()
			espn.client = &http.Client{Transport: tc.espn}
			espn.logger = logging.New(logging.Config{Level: "info", Output: &logged})

			games := espn.EnrichGamesWithOdds([]models.Game{{ID: 7, State: models.GameStateScheduled}})

			if games[0].Odds != nil {
				t.Errorf("the game got odds %+v; want none", games[0].Odds)
			}
			var about []string
			for _, line := range strings.Split(logged.String(), "\n") {
				if strings.Contains(line, "Game 7") && !strings.Contains(line, "Fetching") {
					about = append(about, line)
				}
			}
			if len(about) != 1 || !strings.HasPrefix(about[0], tc.level) {
				t.Errorf("logged %q; want one %s line", about, tc.level)
			}
		})
	}
}
