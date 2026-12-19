package analytics

import (
	"testing"

	"nfl-app-go/models"
)

// DET over three weeks: a home favorite that covers and goes over, a road
// underdog that misses and goes under, and a pick'em tie that pushes both.
func detThreeWeeks(t *testing.T) []models.Game {
	return []models.Game{
		final(t, 1, 2026, 1, "2026-09-13 10:00", "GB", 20, "DET", 27, -3, 44),
		final(t, 2, 2026, 2, "2026-09-20 10:00", "DET", 17, "CHI", 20, -2.5, 41),
		final(t, 3, 2026, 3, "2026-09-27 10:00", "GB", 24, "DET", 24, 0, 48),
		final(t, 4, 2026, 4, "2026-10-04 10:00", "DET", 30, "MIN", 3, 7, 40),
	}
}

func TestTeamStatsFromGradedGames(t *testing.T) {
	stats := TeamStatsFor(detThreeWeeks(t)[:3])
	det := stats["DET"]

	checks := []struct {
		name      string
		got, want string
	}{
		{"cover", det.Cover.String(), "1-1-1"},
		{"as favorite", det.Favorite.String(), "1-0"},
		{"as underdog", det.Underdog.String(), "0-1"},
		{"at home", det.Home.String(), "1-0-1"},
		{"on the road", det.Road.String(), "0-1"},
		{"overs", det.Over.String(), "1-1-1"},
		{"won-lost", det.WonLost.String(), "1-1-1"},
		{"avg cover", Signed(det.AvgCover()), "+1.2"},
		{"last 3 margin", Signed(det.Last3Margin()), "+1.3"},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("DET %s = %s; want %s", c.name, c.got, c.want)
		}
	}
	// Opponents: GB lost and tied (25%), CHI won (100%), GB again: 50%.
	if det.SOS() != 50 {
		t.Errorf("DET strength of schedule %d%%; want 50%%", det.SOS())
	}
}

// Last-3 margin reads only the three latest games.
func TestTeamStatsLastThreeIsTheLatestThree(t *testing.T) {
	det := TeamStatsFor(detThreeWeeks(t))["DET"]
	// Weeks 2-4: -3, 0, +27.
	if got := Signed(det.Last3Margin()); got != "+8.0" {
		t.Errorf("DET last 3 margin %s; want +8.0", got)
	}
}

func TestSigned(t *testing.T) {
	for v, want := range map[float64]string{1.26: "+1.3", -0.04: "0.0", 0: "0.0", -2.5: "-2.5"} {
		if got := Signed(v); got != want {
			t.Errorf("Signed(%v) = %q; want %q", v, got, want)
		}
	}
}
