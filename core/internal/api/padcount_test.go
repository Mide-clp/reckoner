package api

import (
	"math"
	"testing"

	"github.com/mide-clp/reckoner/core/internal/publish"
)

// A token is at $2 at 1 hour in a pool holding $5,000.
//   - At 6 hours it is at $3 in a pool holding $4,000: 1.5 times.
//   - At 1 day its pool holds $0.90 and still reports $2,000,000. Nobody
//     can sell at that price, so it does not count.
//
// Its best price is 1.5 times. The same token with a pool of $0.50 at 1
// hour has no real price to rise from: it never rose. A token whose later
// prices are all lower never rose either.
func TestBestTimes(t *testing.T) {
	later := []priceCheck{{3, 4000}, {2000000, 0.9}}
	if got := bestTimes(priceCheck{2, 5000}, later); got != 1.5 {
		t.Errorf("best %v, want 1.5", got)
	}
	if got := bestTimes(priceCheck{2, 0.5}, later); got != 1 {
		t.Errorf("empty pool at 1 hour: %v, want 1", got)
	}
	if got := bestTimes(priceCheck{2, 5000}, []priceCheck{{1, 9000}, {0.5, 20000}}); got != 1 {
		t.Errorf("only fell: %v, want 1", got)
	}
	if got := bestTimes(priceCheck{2, 5000}, nil); got != 1 {
		t.Errorf("one check: %v, want 1", got)
	}
}

// Ten tokens: eight never rose (1), one reached 1.5 times and one 3 times.
// The middle token is between the 5th and the 6th, both 1: 1. The best tenth
// starts 0.9 x 9 = 8.1 places up, a tenth of the way from the 9th (1.5) to
// the 10th (3): 1.5 + 0.1 x 1.5 = 1.65.
func TestQuantile(t *testing.T) {
	xs := []float64{3, 1, 1, 1.5, 1, 1, 1, 1, 1, 1}
	if got := quantile(xs, 0.5); got != 1 {
		t.Errorf("middle %v, want 1", got)
	}
	if got := quantile(xs, 0.9); math.Abs(got-1.65) > 1e-12 {
		t.Errorf("best tenth %v, want 1.65", got)
	}
	if got := quantile([]float64{7}, 0.9); got != 7 {
		t.Errorf("one value %v, want 7", got)
	}
}

// 29 tokens give no number; 30 do. Of 30 tokens, 27 never rose and 3
// reached 2 times: the middle is 1 and the best tenth starts 26.1 places
// up, a tenth of the way from the 27th (1) to the 28th (2): 1.1.
func TestBestOfNeedsThirty(t *testing.T) {
	var xs []float64
	for i := 0; i < 26; i++ {
		xs = append(xs, 1)
	}
	xs = append(xs, 2, 2, 2)
	if d := bestOf("2026-12-07", xs); d.N != 29 || d.Middle != nil || d.TopTenth != nil {
		t.Errorf("29 tokens: %+v", d)
	}
	d := bestOf("2026-12-07", append(xs, 1))
	if d.N != 30 || d.Middle == nil || *d.Middle != 1 || math.Abs(*d.TopTenth-1.1) > 1e-12 {
		t.Errorf("30 tokens: %+v", d)
	}
}

// Three tokens were on the trending list this week.
//   - Token A (pump.fun) through pool a1 on two days and pool a2 on one.
//   - Token B (pump.fun) through pool b1 once.
//   - Token C (no launchpad on record) through pool c1 on two days.
//
// Six appearances, three tokens: 2 of the 3 launched on pump.fun.
func TestTrendCountsTokensOnce(t *testing.T) {
	rows := []trendRow{
		{"a1", "A", "pump-fun"}, {"a1", "A", "pump-fun"}, {"a2", "A", "pump-fun"},
		{"b1", "B", "pump-fun"},
		{"c1", "C", ""}, {"c1", "C", ""},
	}
	n, of := trendCount(rows)
	if n["pump-fun"] != 2 || n[""] != 1 || n[publish.All] != 3 {
		t.Errorf("counts %v, want pump-fun 2, none 1, all 3", n)
	}
	if of["a2"] != "pump-fun" || of["c1"] != "" || len(of) != 4 {
		t.Errorf("pools %v", of)
	}
}

// Two launchpads, tokens at least a day old.
//   - big: 100 kept before every launch was read, 1 moved; 1,900 since,
//     19 moved.
//   - small: 100 kept before, 40 moved; 100 since, 40 moved.
//
// Before every launch was read each launchpad had 100 tokens checked, though
// big launches 19 times as many. Each launchpad alone counts all its tokens:
// big 20 of 2,000, small 80 of 200. All launchpads together count the tokens
// since every launch is read: 19 + 40 = 59 of 1,900 + 100 = 2,000. Adding the
// earlier ones would give 100 of 2,200.
func TestMovedCount(t *testing.T) {
	big := []movedPart{{"big", false, 100, 1}, {"big", true, 1900, 19}}
	small := []movedPart{{"small", false, 100, 40}, {"small", true, 100, 40}}
	if k, n := movedCount(big, false); k != 20 || n != 2000 {
		t.Errorf("big alone: %d of %d", k, n)
	}
	if k, n := movedCount(small, false); k != 80 || n != 200 {
		t.Errorf("small alone: %d of %d", k, n)
	}
	if k, n := movedCount(append(big, small...), true); k != 59 || n != 2000 {
		t.Errorf("all together: %d of %d, want 59 of 2000", k, n)
	}
	// with no launch read that way yet, the kept tokens are all there is
	if k, n := movedCount([]movedPart{big[0], small[0]}, true); k != 41 || n != 200 {
		t.Errorf("before every launch is read: %d of %d, want 41 of 200", k, n)
	}
	// a launchpad with most tokens moved and no hand check is left out of
	// all launchpads together: 19 of 1,900 remain
	odd := []movedPart{{"odd", true, 100, 90}}
	if k, n := movedCount(append(big, odd...), true); k != 19 || n != 1900 {
		t.Errorf("unchecked launchpad left out: %d of %d, want 19 of 1900", k, n)
	}
}
