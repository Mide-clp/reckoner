// Package reportcard builds a list's report card. It starts from each
// token's first appearance on a list and its readings 1, 6 and 24 hours
// later. It gives:
//   - the average price change at each horizon;
//   - a bootstrap 95% range for the 24-hour average;
//   - the share of tokens gone within 24 hours.
//
// It builds the same card for the comparison draws, so both read side by
// side. It uses no database and no network.
package reportcard

import (
	"math"
	"math/rand/v2"
	"sort"
)

// MinTokens is the fewest tokens at a horizon before an average may be shown.
const MinTokens = 30

// Resamples is the number of bootstrap draws behind the 24-hour range.
const Resamples = 2000

// Horizons are the three follow-up readings, in order.
var Horizons = []string{"1h", "6h", "24h"}

// Reading statuses. Only ok and late readings are used.
const (
	StatusOK      = "ok"
	StatusLate    = "late"
	StatusMissing = "missing"
	StatusDue     = "due" // not taken yet
)

// GoneUnderUSD is the pool money below which a token counts as gone.
const GoneUnderUSD = 1000.0

// Reading is one follow-up reading of a token.
type Reading struct {
	Horizon string // "1h", "6h" or "24h"
	Status  string // "ok", "late" or "missing"
	Price   *float64
	Reserve *float64 // pool money in USD; nil when there is no pool
}

// Token is one first appearance on a list, with its follow-up readings.
type Token struct {
	ID       string
	Price0   *float64 // price at first appearance
	Reserve0 *float64 // pool money at first appearance; nil for CoinGecko coins
	Readings []Reading
}

// WideRange is a limit on the width of a likely range, in points over 100
// (5 = 500 points). Past this width, a list shows its middle token, not its
// average.
const WideRange = 5.0

// Wide says whether c's day-later range is so wide that its middle token
// says more than its average.
func (c Card) Wide() bool { return c.HasRange && c.Hi24-c.Lo24 > WideRange }

// Horizon is the average price change at one horizon.
type Horizon struct {
	N      int     // tokens with a usable start and reading
	Mean   float64 // plain mean of price_h/price_0 - 1
	Median float64 // the middle token's change, for a list one token's jump would swamp
	TooFew bool    // N < MinTokens: do not present Mean
	// Of the N tokens, the ones whose market was still there at this
	// reading (not counted as -100%): how many, how many went up and down,
	// their middle change, and their typical move (the middle of the
	// changes' sizes, up or down).
	Trading       int
	Up, Down      int
	MedianTrading float64
	Typical       float64
	// Stale tokens are not in N: the price is exactly the starting price,
	// so nobody traded and the reading says nothing.
	Stale int
}

// Card is one list's report card.
type Card struct {
	Tokens    int                // appearances included
	At        map[string]Horizon // keyed by "1h", "6h", "24h"
	Lo24      float64            // bootstrap 2.5th percentile of the 24h mean
	Hi24      float64            // bootstrap 97.5th percentile of the 24h mean
	HasRange  bool               // false when fewer than 2 tokens at 24h
	Gone      int                // tokens gone within 24 hours
	GoneOf    int                // tokens the gone share is taken over
	GoneShare float64            // Gone / GoneOf, 0 when GoneOf is 0
}

// Comparison sets a list's card beside its comparison group's.
type Comparison struct {
	List    Card
	Control Card
	Diff24  float64 // list 24h mean minus comparison 24h mean
	HasDiff bool    // both sides have at least one token at 24h
}

// usable reports whether a reading may be used (ok or late).
func usable(r Reading) bool {
	return r.Status == StatusOK || r.Status == StatusLate
}

// reading returns the token's first usable reading at horizon h.
func (t Token) reading(h string) (Reading, bool) {
	for _, r := range t.Readings {
		if r.Horizon == h && usable(r) {
			return r, true
		}
	}
	return Reading{}, false
}

// Compute builds the card for one list. The seed fixes the bootstrap, so
// the same tokens and seed always give the same range.
func Compute(ts []Token, seed uint64) Card {
	c := Card{Tokens: len(ts), At: make(map[string]Horizon, len(Horizons))}
	var changes24 []float64
	for _, h := range Horizons {
		ch, lost, stale := changes(ts, h)
		hz := Horizon{N: len(ch), Mean: mean(ch), Median: median(ch), TooFew: len(ch) < MinTokens, Stale: stale}
		var trading, sizes []float64
		for i, v := range ch {
			if lost[i] {
				continue
			}
			trading, sizes = append(trading, v), append(sizes, math.Abs(v))
			if v > 0 {
				hz.Up++
			} else if v < 0 {
				hz.Down++
			}
		}
		hz.Trading, hz.MedianTrading, hz.Typical = len(trading), median(trading), median(sizes)
		c.At[h] = hz
		if h == "24h" {
			changes24 = ch
		}
	}
	if len(changes24) >= 2 {
		c.Lo24, c.Hi24 = Bootstrap(changes24, Resamples, seed)
		c.HasRange = true
	}
	c.Gone, c.GoneOf = gone(ts)
	if c.GoneOf > 0 {
		c.GoneShare = float64(c.Gone) / float64(c.GoneOf)
	}
	return c
}

// Compare builds both cards and the difference of their 24-hour averages.
func Compare(list, control []Token, seed uint64) Comparison {
	out := Comparison{List: Compute(list, seed), Control: Compute(control, seed)}
	if out.List.At["24h"].N > 0 && out.Control.At["24h"].N > 0 {
		out.Diff24 = out.List.At["24h"].Mean - out.Control.At["24h"].Mean
		out.HasDiff = true
	}
	return out
}

// changes returns price_h/price_0 - 1 for each token with a start price
// above 0 and an ok or late reading at h with a price above 0.
//
// A pool with under $1,000 at h, or at an earlier reading, counts as -100%.
// A buyer cannot sell for much from it. Also, a nearly empty pool reports
// a price that nobody can get. Such pools can read 27,000 times their start
// one hour later, or a ten-thousandth of it. The reading must exist at h.
// Thus a token without a reading at h is not counted there.
//
// lost marks the changes that are such -100%s. A pool's price exactly equal
// to its starting price is stale: nobody traded, so the token is counted in
// stale and has no change. A coin's price comes from many markets, so an
// equal one is a real 0%.
func changes(ts []Token, h string) (out []float64, lost []bool, stale int) {
	for _, t := range ts {
		if t.Price0 == nil || *t.Price0 <= 0 {
			continue
		}
		r, ok := t.reading(h)
		if !ok {
			continue
		}
		if t.drainedBy(h) {
			out, lost = append(out, -1), append(lost, true)
			continue
		}
		if r.Price == nil || *r.Price <= 0 || impossible(t, r) {
			continue
		}
		if t.Reserve0 != nil && *r.Price == *t.Price0 {
			stale++
			continue
		}
		out, lost = append(out, *r.Price / *t.Price0 - 1), append(lost, false)
	}
	return out, lost, stale
}

// drainedBy reports whether a usable reading at h or before found the pool
// under $1,000. Coins (no pool) are never drained.
func (t Token) drainedBy(h string) bool {
	if t.Reserve0 == nil {
		return false
	}
	for _, x := range Horizons {
		if r, ok := t.reading(x); ok && r.Reserve != nil && *r.Reserve < GoneUnderUSD {
			return true
		}
		if x == h {
			break
		}
	}
	return false
}

// gone counts the tokens gone within 24 hours, and the tokens it counts over.
//
// A token is gone when an ok or late reading at 1h, 6h or 24h shows one of:
//   - pool money under $1,000;
//   - pool money at 10% or less of its value at first appearance (a 90% loss).
//
// A token counts in the denominator when all of these are true:
//   - it has a starting pool money;
//   - its 24h reading is taken (read or missed, not still due);
//   - it has a usable 24h reading with pool money, or it was gone at an earlier reading.
//
// A token under a day old is left out, even when it is gone. Early deaths
// counted before the survivors are a day old overstate the share. Tokens
// without pool money (CoinGecko coins, Reserve0 nil) are left out. A missing
// reading never counts as gone. A token with only missing later readings is
// left out, not counted as dead.
func gone(ts []Token) (n, of int) {
	for _, t := range ts {
		isGone, known, old := t.goneAt()
		if !known || !old {
			continue
		}
		of++
		if isGone {
			n++
		}
	}
	return n, of
}

// goneAt is the result for one token:
//   - gone: gone at any reading so far;
//   - known: it has pool money, and it is gone or has a usable 24h reading;
//   - old: its 24h reading is taken (read or missed, not still due).
func (t Token) goneAt() (isGone, known, old bool) {
	if t.Reserve0 == nil {
		return false, false, false
	}
	for _, r := range t.Readings {
		if r.Horizon == "24h" && r.Status != StatusDue {
			old = true
		}
	}
	r0 := *t.Reserve0
	has24 := false
	for _, h := range Horizons {
		r, ok := t.reading(h)
		if !ok || r.Reserve == nil {
			continue
		}
		if h == "24h" {
			has24 = true
		}
		// x*10 <= r0 keeps 5,000 of 50,000 exact in floating point.
		if *r.Reserve < GoneUnderUSD || *r.Reserve*10 <= r0 {
			isGone = true
		}
	}
	return isGone, isGone || has24, old
}

// median is the middle of xs (the mean of the two middle values when even),
// 0 when empty. xs is not changed.
func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	ys := append([]float64(nil), xs...)
	sort.Float64s(ys)
	return Percentile(ys, 0.5)
}

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

// Bootstrap returns the percentile bootstrap 95% range of the mean of xs:
// b resamples of len(xs) drawn with replacement, then the 2.5th and 97.5th
// percentiles of their means. It uses math/rand/v2 PCG seeded (seed, seed).
func Bootstrap(xs []float64, b int, seed uint64) (lo, hi float64) {
	if len(xs) == 0 || b <= 0 {
		return 0, 0
	}
	rng := rand.New(rand.NewPCG(seed, seed))
	means := make([]float64, b)
	n := len(xs)
	for i := range means {
		s := 0.0
		for range n {
			s += xs[rng.IntN(n)]
		}
		means[i] = s / float64(n)
	}
	sort.Float64s(means)
	return Percentile(means, 0.025), Percentile(means, 0.975)
}

// Percentile returns the p-th quantile (0..1) of sorted xs by linear
// interpolation between closest ranks: position h = (n-1)*p, then
// xs[floor(h)] + (h-floor(h)) * (xs[floor(h)+1] - xs[floor(h)]).
// This is Hyndman and Fan type 7 (numpy's default, Excel PERCENTILE.INC).
// xs must be sorted ascending; an empty slice gives 0.
func Percentile(xs []float64, p float64) float64 {
	n := len(xs)
	if n == 0 {
		return 0
	}
	if p <= 0 {
		return xs[0]
	}
	if p >= 1 {
		return xs[n-1]
	}
	h := float64(n-1) * p
	i := int(h)
	if i+1 >= n {
		return xs[n-1]
	}
	return xs[i] + (h-float64(i))*(xs[i+1]-xs[i])
}

// Change is the token's price change at horizon h, as the card counts it.
func (t Token) Change(h string) (float64, bool) {
	ch, _, _ := changes([]Token{t}, h)
	if len(ch) == 0 {
		return 0, false
	}
	return ch[0], true
}

// Gone says whether the token is gone within 24 hours so far; known is
// false when it has no pool money, or is not gone and has no 24h reading yet.
func (t Token) Gone() (isGone, known bool) {
	isGone, known, _ = t.goneAt()
	return isGone, known
}

// Slack is how far a pool's price rise may exceed what its pool money
// allows before the reading is taken as wrong.
const Slack = 10.0

// impossible reports a pool reading whose price rose far more than its pool
// money allows. In a constant-product pool the price moves with the square
// of the pool money (SOL's own price aside), and pulling liquidity lowers
// the money without raising the price. Real Trending readings stay
// between 0.7 and 2.2 times that bound. One reading at 5,884 times the
// bound alone moves the 1-hour average to +3,229%. Thus such a reading is
// left out, like a missing one.
func impossible(t Token, r Reading) bool {
	if t.Reserve0 == nil || r.Reserve == nil || *t.Reserve0 <= 0 || *r.Reserve <= 0 || t.Price0 == nil || r.Price == nil {
		return false
	}
	m := *r.Reserve / *t.Reserve0
	return *r.Price / *t.Price0 > Slack*m*m
}
