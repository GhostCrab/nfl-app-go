package services_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"nfl-app-go/services"
)

// writeLegacySeason writes one season's legacy games and picks files: a single
// week 1 game, and one Spread Pick on it by member 0.
func writeLegacySeason(t *testing.T, dir string, season, gameID int) {
	t.Helper()
	files := map[string]string{
		fmt.Sprintf("%d_games", season): fmt.Sprintf(`[{"id":%d,"date":"%d-09-12T17:00Z","week":1,"away":"DET","home":"GB","state":4,"awayScore":27,"homeScore":20,"odds":{"spread":-3,"ou":47.5},"quarter":4}]`, gameID, season),
		fmt.Sprintf("%d_picks", season): fmt.Sprintf(`[{"user":0,"game":%d,"team":8}]`, gameID),
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
}

func TestLegacyImportRunsThroughTheCurrentSeasonAndSkipsSeasonsWithoutFiles(t *testing.T) {
	store := newClubStore(t)
	dir := t.TempDir()
	// Only the newly configured season and the one after it have legacy files;
	// every season before it has none.
	writeLegacySeason(t, dir, newSeason, 801)
	writeLegacySeason(t, dir, newSeason+1, 802)
	importer := services.NewLegacyImportService(store.games, store.members, store.weeklyPicks, nil)

	if err := importer.ImportAllLegacyData(dir, newSeason); err != nil {
		t.Fatalf("ImportAllLegacyData(through %d) with no files for earlier seasons: %v", newSeason, err)
	}

	games, err := store.games.GetGamesByWeekSeason(1, newSeason)
	if err != nil {
		t.Fatalf("read imported games: %v", err)
	}
	if len(games) != 1 || games[0].ID != 801 {
		t.Errorf("week 1 of %d holds %d games after import, want game 801 from the legacy file", newSeason, len(games))
	}
	picks, err := store.weeklyPicks.FindBySeason(context.Background(), newSeason)
	if err != nil {
		t.Fatalf("read imported picks: %v", err)
	}
	if len(picks) != 1 || len(picks[0].Picks) != 1 || picks[0].Picks[0].GameID != 801 {
		t.Errorf("season %d holds %d weekly pick documents after import, want member 0's pick on game 801", newSeason, len(picks))
	}

	later, err := store.games.GetGamesByWeekSeason(1, newSeason+1)
	if err != nil {
		t.Fatalf("read games after the current season: %v", err)
	}
	if len(later) != 0 {
		t.Errorf("importing through %d imported %d games from %d; seasons after the current one are not imported", newSeason, len(later), newSeason+1)
	}
}
