package analytics

import "sort"

// divisions is fixed in code: the app stores no divisions.
var divisions = map[string]string{
	"BUF": "AFC East", "MIA": "AFC East", "NE": "AFC East", "NYJ": "AFC East",
	"BAL": "AFC North", "CIN": "AFC North", "CLE": "AFC North", "PIT": "AFC North",
	"HOU": "AFC South", "IND": "AFC South", "JAX": "AFC South", "TEN": "AFC South",
	"DEN": "AFC West", "KC": "AFC West", "LV": "AFC West", "LAC": "AFC West",
	"DAL": "NFC East", "NYG": "NFC East", "PHI": "NFC East", "WSH": "NFC East",
	"CHI": "NFC North", "DET": "NFC North", "GB": "NFC North", "MIN": "NFC North",
	"ATL": "NFC South", "CAR": "NFC South", "NO": "NFC South", "TB": "NFC South",
	"ARI": "NFC West", "LAR": "NFC West", "SF": "NFC West", "SEA": "NFC West",
}

// allTeams lists the 32 teams alphabetically.
func allTeams() []string {
	var out []string
	for team := range divisions {
		out = append(out, team)
	}
	sort.Strings(out)
	return out
}

// Division names a team's division, e.g. "NFC East" ("" for an unknown team).
// WAS and WSH are both Washington.
func Division(team string) string { return divisions[Team(team)] }

// SameDivision reports whether two teams share a division.
func SameDivision(a, b string) bool {
	d := Division(a)
	return d != "" && d == Division(b)
}
