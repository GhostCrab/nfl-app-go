// Package analytics computes the Analytics page: NFL team and club records as
// they stood Going into Week, as pure functions over games and picks.
package analytics

import "strconv"

// Record is a W-L-P record: covers, non-covers and pushes against the spread,
// or overs, unders and pushes against the total, or a club member's wins,
// losses and pushes. Void results never enter a record.
type Record struct{ W, L, P int }

// Add grades one result by its margin: above zero is a W, below a L, zero a P.
func (r *Record) Add(margin float64) {
	switch {
	case margin > 0:
		r.W++
	case margin < 0:
		r.L++
	default:
		r.P++
	}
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
