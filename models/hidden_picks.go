package models

import "time"

// HiddenPickDays lists the days a season's hidden picks are counted under, in
// the order an NFL week plays them. Seasons before 2025 count Sunday and Monday
// as one day. A Tuesday game is one moved back from the weekend, so it closes
// the week.
func HiddenPickDays(season int) []string {
	if IsModernSeason(season) {
		return []string{"Wednesday", "Thursday", "Friday", "Saturday", "Sunday", "Monday", "Tuesday"}
	}
	return []string{"Wednesday", "Thursday", "Friday", "Saturday", legacySundayMonday, "Tuesday"}
}

const legacySundayMonday = "Sunday/Monday"

// HiddenPickDay is the HiddenPickDays entry a hidden pick on the game counts
// under, by the Pacific-time day of its posted start.
func HiddenPickDay(game Game) string {
	day := game.Date.In(GetPacificTimeLocation()).Weekday()
	if !IsModernSeason(game.Season) && (day == time.Sunday || day == time.Monday) {
		return legacySundayMonday
	}
	return day.String()
}
