package lifetable

import (
	"math"
	"testing"
	"time"
)

func f(x float64) *float64 { return &x }
func n(x int) *int         { return &x }

var asOf = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

// launch builds a launch born `ago` before asOf with reserves by age; a
// missing key means no reading row.
func launch(id int64, ago time.Duration, reserves map[string]float64) Launch {
	l := Launch{ID: id, Launchpad: "pump-fun", BornAt: asOf.Add(-ago), Readings: map[string]Reading{}}
	for k, v := range reserves {
		r := Reading{Age: k, Status: StatusOK, ReserveUSD: f(v), Swaps24h: n(1)}
		if v < 0 {
			r = Reading{Age: k, Status: StatusMissing}
		}
		l.Readings[k] = r
	}
	return l
}

func TestWilsonHandComputed(t *testing.T) {
	// Values computed by hand from the Wilson formula at z = 1.6449.
	cases := []struct {
		k, n   int
		lo, hi float64
	}{
		{0, 10, 0, 0.21296},
		{5, 10, 0.26927, 0.73073},
		{10, 10, 0.78704, 1},
		{31, 1000, 0.023, 0.04169},
		{1, 100, 0.00224, 0.04358},
	}
	for _, c := range cases {
		lo, hi := Wilson(c.k, c.n, Z90)
		if math.Abs(lo-c.lo) > 0.0006 || math.Abs(hi-c.hi) > 0.0006 {
			t.Errorf("Wilson(%d,%d) = %.5f, %.5f; want %.5f, %.5f", c.k, c.n, lo, hi, c.lo, c.hi)
		}
	}
}

func TestShareUnderMinSample(t *testing.T) {
	s := NewShare(3, 29)
	if s.Value != nil || s.Reason != TooFew {
		t.Fatalf("29 launches printed a share: %+v", s)
	}
	s = NewShare(3, 30)
	if s.Value == nil || *s.Value != 0.1 || s.Lo == nil || s.Hi == nil {
		t.Fatalf("30 launches printed no share: %+v", s)
	}
}

func TestComputeHandBuiltCohort(t *testing.T) {
	d, _ := DefinitionByKey("liquid_5k")
	var ls []Launch
	// 40 launches 8 days old: 20 die at 1 h, 10 at 24 h, 10 live to 7 d.
	for i := 0; i < 40; i++ {
		r := map[string]float64{"1h": 9000, "6h": 9000, "24h": 9000, "3d": 9000, "7d": 9000}
		switch {
		case i < 20:
			r["1h"] = 100
		case i < 30:
			r["24h"] = -1 // pool no longer returned: dead
		}
		ls = append(ls, launch(int64(i+1), 8*24*time.Hour, r))
	}
	// 10 launches 2 hours old: read at 1 h only, all alive. Not old enough
	// for 6 h on; never counted as alive there.
	for i := 0; i < 10; i++ {
		ls = append(ls, launch(int64(100+i), 2*time.Hour, map[string]float64{"1h": 9000}))
	}
	tb := Compute(ls, d, asOf)
	if tb.N != 50 {
		t.Fatalf("n = %d", tb.N)
	}
	want := []struct{ atRisk, deaths, alive, notYet int }{
		{50, 20, 30, 0},  // 1h
		{40, 0, 20, 10},  // 6h
		{40, 10, 10, 10}, // 24h
		{40, 0, 10, 10},  // 3d
		{40, 0, 10, 10},  // 7d
		{0, 0, 0, 50},    // 30d
	}
	for i, w := range want {
		r := tb.Rows[i]
		if r.AtRisk != w.atRisk || r.Deaths != w.deaths || r.Alive != w.alive || r.NotYet != w.notYet {
			t.Errorf("%s: got at risk %d, deaths %d, alive %d, not yet %d; want %+v", r.Age, r.AtRisk, r.Deaths, r.Alive, r.NotYet, w)
		}
	}
	if s := tb.Rows[0].Survival; s == nil || *s != 0.6 {
		t.Errorf("1h survival %v", s)
	}
	if s := tb.Rows[1].Survival; s == nil || *s != 0.5 {
		t.Errorf("6h survival %v", s)
	}
	if tb.HalfLife != "6h" {
		t.Errorf("half-life %q, want 6h", tb.HalfLife)
	}
	if tb.Rows[5].Survival != nil || tb.Rows[5].Reason != ReasonNotYet {
		t.Errorf("30d should print nothing: %+v", tb.Rows[5])
	}
	// The same input gives the same hash.
	if Compute(ls, d, asOf).InputHash != tb.InputHash {
		t.Error("hash not stable")
	}
}

func TestLateReadingLeftOut(t *testing.T) {
	d, _ := DefinitionByKey("liquid_5k")
	l := launch(1, 2*time.Hour, map[string]float64{"1h": 9000})
	r := l.Readings["1h"]
	r.Status = StatusLate
	l.Readings["1h"] = r
	if st := States(l, d, asOf)[0]; st != Unread {
		t.Fatalf("late reading counted: %v", st)
	}
}

func TestTradingDefinition(t *testing.T) {
	d, _ := DefinitionByKey("trading")
	l := launch(1, 2*time.Hour, map[string]float64{"1h": 10})
	if States(l, d, asOf)[0] != Alive {
		t.Fatal("a pool with swaps is trading")
	}
	r := l.Readings["1h"]
	r.Swaps24h = n(0)
	l.Readings["1h"] = r
	if States(l, d, asOf)[0] != Died {
		t.Fatal("a pool with no swaps is not trading")
	}
}

func TestHalfLifeOver30Days(t *testing.T) {
	rows := []Row{}
	for _, a := range Ages {
		rows = append(rows, Row{Age: a.Key, Survival: f(0.9)})
	}
	if k, _ := HalfLife(rows); k != "over_30d" {
		t.Fatalf("got %q", k)
	}
	rows[5].Survival = nil
	if k, _ := HalfLife(rows); k != "" {
		t.Fatalf("got %q, want unknown", k)
	}
}

func TestRunnerTwoInARow(t *testing.T) {
	mk := func(prices []float64, reserve float64) Launch {
		l := Launch{Readings: map[string]Reading{}}
		for i, p := range prices {
			if p == 0 {
				continue
			}
			l.Readings[Ages[i].Key] = Reading{Status: StatusOK, PriceUSD: f(p), ReserveUSD: f(reserve)}
		}
		return l
	}
	cases := []struct {
		name    string
		prices  []float64
		reserve float64
		want    RunnerVerdict
	}{
		{"held twice", []float64{1, 12, 11, 2}, 5000, RunnerYes},
		{"one spike", []float64{1, 12, 2, 11}, 5000, RunnerNo},
		{"too thin a pool", []float64{1, 12, 11, 12}, 2000, RunnerNo},
		{"just under 10x", []float64{1, 9.9, 10, 9.9}, 5000, RunnerNo},
		{"too few readings", []float64{1, 20}, 5000, RunnerUnknown},
		{"gap skipped", []float64{1, 0, 15, 15}, 5000, RunnerYes},
	}
	for _, c := range cases {
		if got := Runner(mk(c.prices, c.reserve)); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestDefinitionFor(t *testing.T) {
	if DefinitionFor(1000, "liquid") != "liquid_1k" || DefinitionFor(25000, "liquid") != "liquid_25k" ||
		DefinitionFor(5000, "trading") != "trading" || DefinitionFor(7, "") != "liquid_5k" {
		t.Fatal("mapping")
	}
}

// TestRevivedAndFunnel covers review finding 7: a launch under the floor at
// 1 hour and back above it at 7 days stays dead in the table (dead is
// final) but is counted as revived, and the funnel's "liquid at 7 days"
// reads the 7-day reading itself.
func TestRevivedAndFunnel(t *testing.T) {
	d, _ := DefinitionByKey("liquid_5k")
	week := 8 * 24 * time.Hour
	ls := []Launch{
		launch(1, week, map[string]float64{"1h": 100, "6h": 200, "24h": 9000, "3d": 300, "7d": 1e6}), // back at 24 h and 7 d
		launch(2, week, map[string]float64{"1h": 9000, "6h": 9000, "24h": 9000, "3d": 9000, "7d": 9000}),
		launch(3, week, map[string]float64{"1h": 100, "6h": 100, "24h": 100, "3d": 100, "7d": -1}),
	}
	tb := Compute(ls, d, asOf)
	r24, _ := tb.RowAt("24h")
	r7, _ := tb.RowAt("7d")
	if r24.Alive != 1 || r24.Revived != 1 || r7.Alive != 1 || r7.Revived != 1 {
		t.Errorf("24 h %+v, 7 d %+v; want one alive and one revived at each", r24, r7)
	}
	f := ComputeFunnel(ls, asOf)
	if f.Old7d != 3 || f.Liquid7d != 2 {
		t.Errorf("funnel %+v; want 2 of 3 liquid at 7 days", f)
	}
}
