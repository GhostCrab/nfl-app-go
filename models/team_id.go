package models

// espnTeamIDs maps each team's abbreviation, as ESPN spells it, to its ESPN
// team ID: the ID a Spread Pick stores in its team_id.
var espnTeamIDs = map[string]int{
	"ATL": 1, "BUF": 2, "CHI": 3, "CIN": 4, "CLE": 5, "DAL": 6, "DEN": 7, "DET": 8,
	"GB": 9, "TEN": 10, "IND": 11, "KC": 12, "LV": 13, "LAR": 14, "MIA": 15, "MIN": 16,
	"NE": 17, "NO": 18, "NYG": 19, "NYJ": 20, "PHI": 21, "ARI": 22, "PIT": 23, "LAC": 24,
	"SF": 25, "SEA": 26, "TB": 27, "WSH": 28, "CAR": 29, "JAX": 30, "BAL": 33, "HOU": 34,
}

// teamAbbreviations is espnTeamIDs reversed.
var teamAbbreviations = func() map[int]string {
	out := make(map[int]string, len(espnTeamIDs))
	for abbr, id := range espnTeamIDs {
		out[id] = abbr
	}
	return out
}()

// ESPNTeamID returns the ESPN team ID for a team abbreviation. Washington is
// WSH in ESPN data and WAS in older data; both are accepted. ok is false for
// an unknown abbreviation.
func ESPNTeamID(abbr string) (id int, ok bool) {
	if abbr == "WAS" {
		abbr = "WSH"
	}
	id, ok = espnTeamIDs[abbr]
	return id, ok
}

// TeamAbbreviation returns the abbreviation ESPN uses for a team ID (WSH for
// Washington). ok is false for an unknown ID, including 98 and 99, the stored
// IDs of under and over.
func TeamAbbreviation(id int) (abbr string, ok bool) {
	abbr, ok = teamAbbreviations[id]
	return abbr, ok
}
