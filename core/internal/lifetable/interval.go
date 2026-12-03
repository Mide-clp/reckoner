package lifetable

import "math"

// Carried from crypto-research-harness: meme/core/internal/memegate/score/wilson.go
// (Wilson, Z90) and meme/core/internal/model/retro.go (Interval, MinSample).

// Z90 is the normal quantile of a two-sided 90% interval.
const Z90 = 1.6449

// MinSample is the fewest launches a share is printed from. Below it the
// figure is empty with TooFew as its reason.
const MinSample = 30

// TooFew is the reason a share is not printed.
const TooFew = "too few launches"

// ReasonNotYet is the reason when no launch is old enough for the age yet.
const ReasonNotYet = "not yet old enough"

// Interval is a two-sided interval, served as [lo, hi].
type Interval [2]float64

// Wilson is the Wilson score interval of k successes in n trials at z.
// With n = 0 it is the whole range.
func Wilson(k, n int, z float64) (lo, hi float64) {
	if n <= 0 {
		return 0, 1
	}
	p := float64(k) / float64(n)
	nn := float64(n)
	den := 1 + z*z/nn
	mid := p + z*z/(2*nn)
	half := z * math.Sqrt(p*(1-p)/nn+z*z/(4*nn*nn))
	return math.Max(0, (mid-half)/den), math.Min(1, (mid+half)/den)
}

// Share is one printed share: k of n with its 90% range. Value, Lo and Hi
// are nil under MinSample, and Reason then says why.
type Share struct {
	K      int      `json:"k"`
	N      int      `json:"n"`
	Value  *float64 `json:"value"`
	Lo     *float64 `json:"lo"`
	Hi     *float64 `json:"hi"`
	Reason string   `json:"reason,omitempty"`
}

// NewShare applies the one rule for every share in the app.
func NewShare(k, n int) Share {
	s := Share{K: k, N: n}
	if n < MinSample {
		s.Reason = TooFew
		return s
	}
	v := float64(k) / float64(n)
	lo, hi := Wilson(k, n, Z90)
	s.Value, s.Lo, s.Hi = &v, &lo, &hi
	return s
}
