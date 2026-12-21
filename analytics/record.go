// Package analytics computes the Analytics page: NFL team and club records as
// they stood Going into Week, as pure functions over games and picks.
package analytics

import (
	"strconv"

	"nfl-app-go/models"
)

// Record is a W-L-P record: covers, non-covers and pushes against the spread,
// or overs, unders and pushes against the total, or a club member's wins,
// losses and pushes. Void results never enter a record.
type Record struct{ W, L, P int }

// outcome grades a margin: above zero is "W", below "L", zero "P".
func outcome(margin float64) string {
	switch {
	case margin > 0:
		return "W"
	case margin < 0:
		return "L"
	}
	return "P"
}

// Add grades one result by its margin (see outcome).
func (r *Record) Add(margin float64) {
	switch outcome(margin) {
	case "W":
		r.W++
	case "L":
		r.L++
	default:
		r.P++
	}
}

// pickMargin turns a club pick's result into a margin for Add: a win 1, a
// loss -1, a push 0. graded is false for a Void or pending pick, which enters
// no record.
func pickMargin(res models.PickResult) (margin float64, graded bool) {
	switch res {
	case models.PickResultWin:
		return 1, true
	case models.PickResultLoss:
		return -1, true
	case models.PickResultPush:
		return 0, true
	}
	return 0, false
}

// Total counts every result, pushes included.
func (r Record) Total() int { return r.W + r.L + r.P }

// Decided counts the results that are not pushes.
func (r Record) Decided() int { return r.W + r.L }

// Has reports whether the record holds any decided result.
func (r Record) Has() bool { return r.Decided() > 0 }

// Pct is W ÷ (W + L): Cover % or Over %, pushes left out. 0 with nothing decided.
func (r Record) Pct() float64 {
	if r.Decided() == 0 {
		return 0
	}
	return float64(r.W) / float64(r.Decided())
}

// PctInt is Pct as a whole percentage, rounded.
func (r Record) PctInt() int { return int(r.Pct()*100 + 0.5) }

// String reads "7-3", or "7-3-1" with pushes.
func (r Record) String() string {
	s := strconv.Itoa(r.W) + "-" + strconv.Itoa(r.L)
	if r.P > 0 {
		s += "-" + strconv.Itoa(r.P)
	}
	return s
}
