package detector

import (
	"testing"
	"time"
)

// Worked by hand. Called on 5 Dec; 7 days later, 12 Dec.
//
//	a: 10 → 15 (+50%)   b: 4 → 3 (−25%)   c: 2 → no price on 12 Dec, last 1 on 10 Dec (−50%)
//	d: no price on 5 Dec: left out of the priced members
//
// Basket (0.5 − 0.25 − 0.5) / 3 = −0.0833…; Bitcoin 100 → 110, +10%;
// against Bitcoin (1 − 0.0833…) / 1.1 − 1 = −0.1666…
func TestRecord(t *testing.T) {
	c0 := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	pt := func(d int, p float64) Point { return Point{Day: c0.AddDate(0, 0, d), Price: p} }
	series := map[string]Series{
		"a": {pt(0, 10), pt(7, 15)},
		"b": {pt(0, 4), pt(7, 3)},
		"c": {pt(0, 2), pt(5, 1)},
		"d": {pt(7, 9)},
	}
	btc := Series{pt(0, 100), pt(7, 110)}
	o, ok := Record([]string{"a", "b", "c", "d"}, series, btc, c0, 7)
	if !ok || o.Coins != 4 || o.Priced != 3 || o.Complete {
		t.Fatalf("%+v", o)
	}
	if !near(o.Basket, -0.25/3) || !near(o.Bitcoin, 0.1) || !near(o.VsBTC, (1-0.25/3)/1.1-1) || o.BeatBTC {
		t.Errorf("%+v", o)
	}
	// a coin whose last price is more than 7 days before the end is not priced
	if _, ok := Settle(Series{pt(0, 1)}, c0.AddDate(0, 0, 8)); ok {
		t.Error("stale price counted")
	}
	// no Bitcoin price at the end: no outcome
	if _, ok := Record([]string{"a"}, series, Series{pt(0, 100)}, c0, 30); ok {
		t.Error("outcome without Bitcoin")
	}
}
