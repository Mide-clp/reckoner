package reportcard

import (
	"fmt"
	"math"
	"testing"
)

func f(x float64) *float64 { return &x }

func rd(h, status string, price, reserve *float64) Reading {
	return Reading{Horizon: h, Status: status, Price: price, Reserve: reserve}
}

func near(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-12 {
		t.Errorf("%s = %.15g, want %.15g", name, got, want)
	}
}

// Prices 1 -> 1.1, 2 -> 1.0, 4 -> 4 at 24h: +10%, -50%, 0.
// Mean = (0.1 - 0.5 + 0) / 3 = -0.4/3 = -0.13333...
func TestMeanThreeTokens(t *testing.T) {
	ts := []Token{
		{ID: "a", Price0: f(1), Readings: []Reading{rd("24h", "ok", f(1.1), nil)}},
		{ID: "b", Price0: f(2), Readings: []Reading{rd("24h", "ok", f(1.0), nil)}},
		{ID: "c", Price0: f(4), Readings: []Reading{rd("24h", "ok", f(4), nil)}},
	}
	c := Compute(ts, 1)
	if c.Tokens != 3 || c.At["24h"].N != 3 {
		t.Fatalf("tokens %d n24 %d, want 3 and 3", c.Tokens, c.At["24h"].N)
	}
	near(t, "mean24", c.At["24h"].Mean, -0.4/3)
}

// Five tokens:
//
//	A: 1 -> 1h 1.2 (+0.2), 24h 1.1 (+0.1)
//	B: 2 -> 1h 1.0 (-0.5), 24h 1.0 (-0.5)
//	C: 4 -> 24h 4 (0)
//	D: 10 -> 24h missing with price 20: left out
//	E: 2 -> 24h late 3 (+0.5): late is used
//
// 24h: 0.1 - 0.5 + 0 + 0.5 = 0.1 over 4 = 0.025, N = 4.
// 1h: 0.2 - 0.5 = -0.3 over 2 = -0.15, N = 2. 6h: N = 0.
func TestMissingLeftOutLateUsed(t *testing.T) {
	ts := []Token{
		{ID: "A", Price0: f(1), Readings: []Reading{rd("1h", "ok", f(1.2), nil), rd("24h", "ok", f(1.1), nil)}},
		{ID: "B", Price0: f(2), Readings: []Reading{rd("1h", "ok", f(1.0), nil), rd("24h", "ok", f(1.0), nil)}},
		{ID: "C", Price0: f(4), Readings: []Reading{rd("24h", "ok", f(4), nil)}},
		{ID: "D", Price0: f(10), Readings: []Reading{rd("24h", "missing", f(20), nil)}},
		{ID: "E", Price0: f(2), Readings: []Reading{rd("24h", "late", f(3), nil)}},
	}
	c := Compute(ts, 1)
	if c.Tokens != 5 {
		t.Errorf("tokens = %d, want 5", c.Tokens)
	}
	if c.At["24h"].N != 4 || c.At["1h"].N != 2 || c.At["6h"].N != 0 {
		t.Errorf("n = %d/%d/%d, want 2/0/4", c.At["1h"].N, c.At["6h"].N, c.At["24h"].N)
	}
	near(t, "mean24", c.At["24h"].Mean, 0.025)
	near(t, "mean1", c.At["1h"].Mean, -0.15)
}

// Starting reserve 50,000 unless noted.
//
//	G1: 6h ok 900 (under $1,000), 24h missing -> gone, counted
//	G2: 24h ok 5,000 (exactly 10% of 50,000) -> gone, counted
//	G3: 24h ok 5,001 (just over 10%) -> not gone, counted
//	G4: coin, no reserve at all -> left out
//	G5: 1h ok 40,000, 24h missing -> not gone, no 24h -> left out
//	G6: start 20,000, 1h late 1,500 (7.5%, over $1,000) -> gone, counted
//	G7: 6h missing showing 10 (ignored), 24h ok 30,000 -> not gone, counted
//
// Gone = G1, G2, G6 = 3. Of = 3 + G3 + G7 = 5. Share = 0.6.
func TestGone(t *testing.T) {
	ts := []Token{
		{ID: "G1", Price0: f(1), Reserve0: f(50000), Readings: []Reading{rd("6h", "ok", f(1), f(900)), rd("24h", "missing", nil, nil)}},
		{ID: "G2", Price0: f(1), Reserve0: f(50000), Readings: []Reading{rd("24h", "ok", f(1), f(5000))}},
		{ID: "G3", Price0: f(1), Reserve0: f(50000), Readings: []Reading{rd("24h", "ok", f(1), f(5001))}},
		{ID: "G4", Price0: f(1), Readings: []Reading{rd("24h", "ok", f(1), nil)}},
		{ID: "G5", Price0: f(1), Reserve0: f(50000), Readings: []Reading{rd("1h", "ok", f(1), f(40000)), rd("24h", "missing", nil, nil)}},
		{ID: "G6", Price0: f(1), Reserve0: f(20000), Readings: []Reading{rd("1h", "late", f(1), f(1500)), rd("24h", "missing", nil, nil)}},
		// under a day old: gone already, but left out until its day-later check is taken
		{ID: "G8", Price0: f(1), Reserve0: f(20000), Readings: []Reading{rd("1h", "ok", f(1), f(500)), rd("24h", "due", nil, nil)}},
		{ID: "G7", Price0: f(1), Reserve0: f(50000), Readings: []Reading{rd("6h", "missing", nil, f(10)), rd("24h", "ok", f(1), f(30000))}},
	}
	c := Compute(ts, 1)
	if c.Gone != 3 || c.GoneOf != 5 {
		t.Errorf("gone %d of %d, want 3 of 5", c.Gone, c.GoneOf)
	}
	near(t, "share", c.GoneShare, 0.6)
}

// Only coins (no reserve): nothing to judge, share stays 0 with GoneOf 0.
func TestGoneCoinsOnly(t *testing.T) {
	ts := []Token{
		{ID: "c1", Price0: f(1), Readings: []Reading{rd("24h", "ok", f(0.5), nil)}},
		{ID: "c2", Price0: f(1), Readings: []Reading{rd("24h", "ok", f(2), nil)}},
	}
	c := Compute(ts, 1)
	if c.Gone != 0 || c.GoneOf != 0 || c.GoneShare != 0 {
		t.Errorf("gone %d of %d share %v, want 0 of 0 share 0", c.Gone, c.GoneOf, c.GoneShare)
	}
}

func flat(n int) []Token {
	ts := make([]Token, n)
	for i := range ts {
		ts[i] = Token{ID: fmt.Sprint(i), Price0: f(4), Readings: []Reading{
			rd("1h", "ok", f(5), nil), rd("24h", "ok", f(5), nil),
		}}
	}
	return ts
}

// 29 tokens is too few; 30 is enough. The mean (+25%) is still computed.
func TestTooFew(t *testing.T) {
	c29 := Compute(flat(29), 1)
	if !c29.At["24h"].TooFew || !c29.At["1h"].TooFew || c29.At["24h"].N != 29 {
		t.Errorf("29 tokens: %+v, want TooFew with N 29", c29.At["24h"])
	}
	near(t, "mean29", c29.At["24h"].Mean, 0.25)
	c30 := Compute(flat(30), 1)
	if c30.At["24h"].TooFew || c30.At["1h"].TooFew || c30.At["24h"].N != 30 {
		t.Errorf("30 tokens: %+v, want not TooFew with N 30", c30.At["24h"])
	}
	if !c30.At["6h"].TooFew {
		t.Errorf("6h with no readings should be TooFew")
	}
}

func TestBootstrap(t *testing.T) {
	// Changes +0.1, -0.5, 0, +0.5, -0.2, +0.3: mean 0.2/6 = 0.0333...
	prices := [][2]float64{{1, 1.1}, {2, 1}, {4, 4}, {2, 3}, {5, 4}, {10, 13}}
	var ts []Token
	for i, p := range prices {
		ts = append(ts, Token{ID: fmt.Sprint(i), Price0: f(p[0]), Readings: []Reading{rd("24h", "ok", f(p[1]), nil)}})
	}
	a, b := Compute(ts, 42), Compute(ts, 42)
	if !a.HasRange || a.Lo24 != b.Lo24 || a.Hi24 != b.Hi24 {
		t.Errorf("same seed gave %v..%v and %v..%v", a.Lo24, a.Hi24, b.Lo24, b.Hi24)
	}
	m := a.At["24h"].Mean
	near(t, "mean", m, 0.2/6)
	if !(a.Lo24 < m && m < a.Hi24) {
		t.Errorf("range %v..%v does not contain mean %v", a.Lo24, a.Hi24, m)
	}
	// Bounded by the smallest and largest change.
	if a.Lo24 < -0.5 || a.Hi24 > 0.5 {
		t.Errorf("range %v..%v outside -0.5..0.5", a.Lo24, a.Hi24)
	}

	// Five identical changes of +25%: every resample mean is 0.25.
	same := Compute(flat(5), 7)
	if !same.HasRange || same.Lo24 != 0.25 || same.Hi24 != 0.25 {
		t.Errorf("identical changes: range %v..%v, want 0.25..0.25", same.Lo24, same.Hi24)
	}

	// One token at 24h: no range.
	if one := Compute(flat(1), 7); one.HasRange {
		t.Errorf("one token should have no range")
	}
}

// List: +0.1, -0.5, 0 -> mean -0.4/3.
// Comparison: 2 -> 2.5 (+0.25), 4 -> 3 (-0.25), 1 -> 1.3 (+0.3) -> mean 0.1.
// Difference = -0.4/3 - 0.1 = -0.2333...
func TestCompare(t *testing.T) {
	mk := func(ps [][2]float64) []Token {
		var ts []Token
		for i, p := range ps {
			ts = append(ts, Token{ID: fmt.Sprint(i), Price0: f(p[0]), Readings: []Reading{rd("24h", "ok", f(p[1]), nil)}})
		}
		return ts
	}
	list := mk([][2]float64{{1, 1.1}, {2, 1}, {4, 4}})
	ctrl := mk([][2]float64{{2, 2.5}, {4, 3}, {1, 1.3}})
	c := Compare(list, list, ctrl, 3)
	near(t, "list mean", c.List.At["24h"].Mean, -0.4/3)
	near(t, "control mean", c.Control.At["24h"].Mean, 0.1)
	if !c.HasDiff {
		t.Fatalf("HasDiff false")
	}
	near(t, "diff", c.Diff24, -0.4/3-0.1)

	if e := Compare(list, list, nil, 3); e.HasDiff {
		t.Errorf("empty comparison should have no difference")
	}
}

// [1 2 3 4 5]: h = 4p.
//
//	p 0     -> 1
//	p 0.1   -> h 0.4 -> 1 + 0.4*1 = 1.4
//	p 0.25  -> h 1   -> 2
//	p 0.5   -> h 2   -> 3
//	p 0.975 -> h 3.9 -> 4 + 0.9*1 = 4.9
//	p 1     -> 5
//
// [10 20], p 0.025 -> h 0.025 -> 10 + 0.025*10 = 10.25.
func TestPercentile(t *testing.T) {
	xs := []float64{1, 2, 3, 4, 5}
	for _, c := range []struct{ p, want float64 }{
		{0, 1}, {0.1, 1.4}, {0.25, 2}, {0.5, 3}, {0.975, 4.9}, {1, 5},
	} {
		near(t, fmt.Sprintf("p%v", c.p), Percentile(xs, c.p), c.want)
	}
	near(t, "two", Percentile([]float64{10, 20}, 0.025), 10.25)
	near(t, "one", Percentile([]float64{7}, 0.5), 7)
	near(t, "empty", Percentile(nil, 0.5), 0)
}

// Hand-worked: a pool drained to $5 at 1 hour reads 27,000 times its start;
// it counts -100% at 1 hour and at 24 hours (gone from then on), and its 6
// hour reading is missing, so it is not counted there. A coin with no pool
// is never drained.
func TestDrainedCountsAsLoss(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	drained := Token{Price0: f(1), Reserve0: f(20000), Readings: []Reading{
		{Horizon: "1h", Status: StatusOK, Price: f(27000), Reserve: f(5)},
		{Horizon: "6h", Status: StatusMissing},
		{Horizon: "24h", Status: StatusOK, Price: f(3), Reserve: f(2000)},
	}}
	coin := Token{Price0: f(2), Readings: []Reading{{Horizon: "1h", Status: StatusOK, Price: f(3)}}}
	if c, ok := drained.Change("1h"); !ok || c != -1 {
		t.Errorf("1h: %v %v", c, ok)
	}
	if _, ok := drained.Change("6h"); ok {
		t.Error("6h counted")
	}
	if c, _ := drained.Change("24h"); c != -1 {
		t.Errorf("24h: %v", c)
	}
	if c, _ := coin.Change("1h"); c != 0.5 {
		t.Errorf("coin: %v", c)
	}
}

// Hand-worked: a pool whose pool money went from $20,000 to $40,000 may
// read up to 4 times its price (10 times that with slack: 40). A reading of
// 34 times is kept; one of 16,000 times is left out. A coin is never
// checked this way.
func TestImpossibleReadingLeftOut(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	pool := func(x float64) Token {
		return Token{Price0: f(1), Reserve0: f(20000), Readings: []Reading{{Horizon: "1h", Status: StatusOK, Price: f(x), Reserve: f(40000)}}}
	}
	if c, ok := pool(34).Change("1h"); !ok || c != 33 {
		t.Errorf("34x: %v %v", c, ok)
	}
	if _, ok := pool(16000).Change("1h"); ok {
		t.Error("16,000x counted")
	}
	coin := Token{Price0: f(1), Readings: []Reading{{Horizon: "1h", Status: StatusOK, Price: f(500)}}}
	if c, _ := coin.Change("1h"); c != 499 {
		t.Errorf("coin: %v", c)
	}
}

// TestMedianIgnoresOneJump: one token's huge jump moves the mean, not the middle token.
func TestMedianIgnoresOneJump(t *testing.T) {
	xs := []float64{-0.5, -0.4, -0.3, 5000}
	if m := median(xs); m != -0.35 {
		t.Errorf("median %v, want -0.35", m)
	}
	if xs[3] != 5000 {
		t.Error("median changed its input")
	}
	if median(nil) != 0 {
		t.Error("empty median not 0")
	}
}

// Hand-worked, five tokens a day later: one's market vanished (-100%), one
// did not trade (price unchanged: stale, left out), and three still trade
// at +10%, -20% and -4%. The average counts four tokens: (-100+10-20-4)/4 =
// -28.5%. Of the three still trading, one went up and two down, the middle
// change is -4%, and the typical move is the middle of 10, 20 and 4: 10%.
func TestTypicalMoveUpDownStale(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	tok := func(p, reserve float64) Token {
		return Token{Price0: f(1), Reserve0: f(50000), Readings: []Reading{{Horizon: "24h", Status: StatusOK, Price: f(p), Reserve: f(reserve)}}}
	}
	h := Compute([]Token{tok(5, 200), tok(1, 50000), tok(1.1, 50000), tok(0.8, 50000), tok(0.96, 50000)}, 1).At["24h"]
	if h.N != 4 || h.Stale != 1 || h.Trading != 3 || h.Up != 1 || h.Down != 2 {
		t.Fatalf("counts: %+v", h)
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	if !near(h.Mean, -0.285) || !near(h.MedianTrading, -0.04) || !near(h.Typical, 0.10) {
		t.Errorf("mean %v, middle of those trading %v, typical move %v", h.Mean, h.MedianTrading, h.Typical)
	}
	// a stale token has no change of its own
	if _, ok := tok(1, 50000).Change("24h"); ok {
		t.Error("a stale price was given as a 0% change")
	}
}

// A pool that was already empty when it appeared has no price a buyer could
// get, so nothing is counted from it.
//
//	a: pool, $0.001 at the start, price 0.000003 -> 12 with $5,900,000: left out
//	b: pool, start money not given, price 1 -> 70000 with $0: left out
//	c: pool, $20,000 at the start, price 1 -> 0.5 with $20,000: -50%
//	d: pool, $20,000 at the start, price 1 -> 3 with $200: lost, -100%
//	e: pool, $999 at the start, price 1 -> 1 with $999: left out
//
// Counted: c and d. Mean = (-0.5 - 1) / 2 = -0.75. Still trading: 1.
// Left out for an empty start: a, b, e = 3.
// Gone: d of c and d = 1 of 2. Counted the old way, a alone put the mean
// near +1,000,000 and b near +17,500.
func TestPoolEmptyAtFirstAppearance(t *testing.T) {
	at := func(p, r *float64) []Reading {
		return []Reading{{Horizon: "24h", Status: StatusOK, Price: p, Reserve: r}}
	}
	ts := []Token{
		{ID: "a", Pool: true, Price0: f(0.000003), Reserve0: f(0.001), Readings: at(f(12), f(5900000))},
		{ID: "b", Pool: true, Price0: f(1), Readings: at(f(70000), f(0))},
		{ID: "c", Pool: true, Price0: f(1), Reserve0: f(20000), Readings: at(f(0.5), f(20000))},
		{ID: "d", Pool: true, Price0: f(1), Reserve0: f(20000), Readings: at(f(3), f(200))},
		{ID: "e", Pool: true, Price0: f(1), Reserve0: f(999), Readings: at(f(1), f(999))},
	}
	c := Compute(ts, 1)
	h := c.At["24h"]
	if h.N != 2 || h.Trading != 1 || h.Stale != 0 {
		t.Fatalf("n %d, trading %d, stale %d, want 2, 1, 0", h.N, h.Trading, h.Stale)
	}
	near(t, "mean", h.Mean, -0.75)
	if c.Empty != 3 {
		t.Errorf("empty at the start = %d, want 3", c.Empty)
	}
	if c.Gone != 1 || c.GoneOf != 2 {
		t.Errorf("gone %d of %d, want 1 of 2", c.Gone, c.GoneOf)
	}
	for id, want := range map[string]string{"a": EmptyStart, "b": EmptyStart, "c": Counted, "d": Lost, "e": EmptyStart} {
		for _, x := range ts {
			if _, how := x.Outcome("24h"); x.ID == id && how != want {
				t.Errorf("%s: %q, want %q", id, how, want)
			}
		}
	}
	if g, known := ts[0].Gone(); g || known {
		t.Errorf("a pool empty at the start is not gone within the day")
	}
}

// A pool's reading without pool money cannot be told from an emptied
// pool's, so it is not counted. A coin has no pool money and is counted.
//
//	pool, $20,000 at the start, 1 -> 9 with no pool money given: left out
//	coin, 2 -> 3: +50%
func TestPoolReadingWithoutMoney(t *testing.T) {
	pool := Token{Pool: true, Price0: f(1), Reserve0: f(20000), Readings: []Reading{{Horizon: "1h", Status: StatusOK, Price: f(9)}}}
	coin := Token{Price0: f(2), Readings: []Reading{{Horizon: "1h", Status: StatusOK, Price: f(3)}}}
	h := Compute([]Token{pool, coin}, 1).At["1h"]
	if h.N != 1 {
		t.Fatalf("n = %d, want 1", h.N)
	}
	near(t, "mean", h.Mean, 0.5)
}

// The comparison group is read against the listed tokens that got a
// comparison pool, not against the whole list.
//
//	list: -100%, -100%, -10%, +30% -> mean -0.45
//	matched (the last two): mean +0.10
//	comparison: +10%, -10% -> mean 0
//	difference = 0.10 - 0 = 0.10, not -0.45
func TestCompareLikeWithLike(t *testing.T) {
	mk := func(ends ...float64) []Token {
		var ts []Token
		for i, p := range ends {
			ts = append(ts, Token{ID: fmt.Sprint(i), Price0: f(1), Readings: []Reading{rd("24h", "ok", f(p), nil)}})
		}
		return ts
	}
	lost := Token{Pool: true, Price0: f(1), Reserve0: f(5000), Readings: []Reading{rd("24h", "ok", f(1), f(0))}}
	matched := mk(0.9, 1.3)
	list := append([]Token{lost, lost}, matched...)
	c := Compare(list, matched, mk(1.1, 0.9), 3)
	near(t, "list mean", c.List.At["24h"].Mean, -0.45)
	near(t, "matched mean", c.Matched.At["24h"].Mean, 0.10)
	near(t, "difference", c.Diff24, 0.10)
}
