package lifetable

import "time"

// Runners, carried in method from the harness's missed-runners review
// (meme/docs/reviews/2026-11-10-missed-runners.md, the definition) and
// meme/core/internal/fastlane/detect.go (Rule.Holds, the hold test as a
// model): a runner is measured from the first price, must hold over two
// readings in a row, and must be exitable.

// RunnerMultiple is how many times its first reading a price must stand.
const RunnerMultiple = 10.0

// RunnerFloorUSD is the least the pool must hold for the price to count.
const RunnerFloorUSD = 3000.0

// RunnerVerdict is what Runner decides for one launch.
type RunnerVerdict int

const (
	RunnerUnknown RunnerVerdict = iota // fewer than two readings after the first: left out
	RunnerNo
	RunnerYes
)

// Runner decides whether a launch is a runner at its reading ages: its
// price stood at ten times its first reading or more at two readings in a
// row, in a pool that held at least $3,000 each time. A spike between two
// readings is not seen.
func Runner(l Launch) RunnerVerdict {
	type pt struct {
		price, reserve float64
	}
	var pts []pt
	for _, a := range Ages {
		r, ok := l.Readings[a.Key]
		if !ok || r.Status != StatusOK || r.PriceUSD == nil || *r.PriceUSD <= 0 {
			continue
		}
		res := 0.0
		if r.ReserveUSD != nil {
			res = *r.ReserveUSD
		}
		pts = append(pts, pt{*r.PriceUSD, res})
	}
	if len(pts) < 3 {
		return RunnerUnknown
	}
	first := pts[0].price
	held := func(p pt) bool { return p.price >= RunnerMultiple*first && p.reserve >= RunnerFloorUSD }
	for i := 1; i+1 < len(pts); i++ {
		if held(pts[i]) && held(pts[i+1]) {
			return RunnerYes
		}
	}
	return RunnerNo
}

// Runners counts runners among launches with enough readings.
func Runners(ls []Launch) Share {
	k, n := 0, 0
	for _, l := range ls {
		switch Runner(l) {
		case RunnerYes:
			k++
			n++
		case RunnerNo:
			n++
		}
	}
	return NewShare(k, n)
}

// Funnel is the path from launched to listed.
type Funnel struct {
	Launched  int `json:"launched"`
	Graduated int `json:"graduated"`
	Liquid7d  int `json:"liquid_7d"`
	Listed    int `json:"listed"`
	// Old7d is how many launches were old enough and read at 7 days.
	Old7d int `json:"old_7d"`
}

// ComputeFunnel counts launched, graduated, liquid at 7 days (the 7-day
// reading at the $5,000 floor) and listed on CoinGecko by asOf.
func ComputeFunnel(ls []Launch, asOf time.Time) Funnel {
	d, _ := DefinitionByKey("liquid_5k")
	f := Funnel{Launched: len(ls)}
	for _, l := range ls {
		if l.GraduatedAt != nil && !l.GraduatedAt.After(asOf) {
			f.Graduated++
		}
		if l.Listed {
			f.Listed++
		}
		// from the 7-day reading itself, not the dead-is-final state:
		// a launch back above the floor at 7 days is liquid at 7 days
		if States(l, d, asOf)[4] == NotYet {
			continue
		}
		r, ok := l.Readings["7d"]
		if !ok || !usable(r) || (r.ObservedAt != nil && r.ObservedAt.After(asOf)) {
			continue
		}
		f.Old7d++
		if alive(r, d) {
			f.Liquid7d++
		}
	}
	return f
}
