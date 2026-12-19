package analytics

// TrendsSection is the league-wide trends and how games finish. Ticket 04
// builds it.
type TrendsSection struct{}

// BuildTrends builds the trends for the scope.
func BuildTrends(s Scope) TrendsSection { return TrendsSection{} }
