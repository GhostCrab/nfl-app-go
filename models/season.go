package models

// FirstSeasonWithData is the earliest NFL season the club has games and picks
// for. It is the only place that knows it: every list of seasons comes from
// SeasonsWithData.
const FirstSeasonWithData = 2023

// SeasonsWithData lists every season with data, oldest first: from
// FirstSeasonWithData through currentSeason (CURRENT_SEASON), so a new season
// joins every list when the configured season moves forward.
func SeasonsWithData(currentSeason int) []int {
	var seasons []int
	for season := FirstSeasonWithData; season <= currentSeason; season++ {
		seasons = append(seasons, season)
	}
	return seasons
}

// IsSeasonWithData reports whether season is one SeasonsWithData lists for
// currentSeason: from FirstSeasonWithData through currentSeason.
func IsSeasonWithData(season, currentSeason int) bool {
	return season >= FirstSeasonWithData && season <= currentSeason
}
