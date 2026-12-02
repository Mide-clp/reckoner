package narratives

import (
	"math"
	"testing"
	"time"
)

var d0 = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

func series(caps ...float64) Series {
	var s Series
	for i, c := range caps {
		s = append(s, Point{Day: d0.AddDate(0, 0, i), MarketCap: c, Volume: c / 10})
	}
	return s
}

func TestShareChangeFromTwoSnapshots(t *testing.T) {
	all := map[string]Series{
		"memes": series(100, 100, 100, 100, 100, 100, 100, 150),
		"ai":    series(100, 100, 100, 100, 100, 100, 100, 50),
	}
	day := d0.AddDate(0, 0, 7)
	pts, ok := ShareChange(all, "memes", day, 7)
	if !ok || math.Abs(pts-25) > 1e-9 {
		t.Fatalf("got %v %v, want +25 points", pts, ok)
	}
	if _, ok := ShareChange(all, "memes", day, 8); ok {
		t.Fatal("a change without the earlier reading must not be printed")
	}
}

func TestRelSOL(t *testing.T) {
	s := series(100, 120)
	sol := map[time.Time]float64{d0: 200, d0.AddDate(0, 0, 1): 220}
	v, ok := RelSOL(s, sol, d0.AddDate(0, 0, 1), 1)
	want := (1.2/1.1 - 1) * 100
	if !ok || math.Abs(v-want) > 1e-9 {
		t.Fatalf("got %v want %v", v, want)
	}
}

func TestIndexedStartsAt100(t *testing.T) {
	s := series(100, 110, 121)
	sol := map[time.Time]float64{d0: 1, d0.AddDate(0, 0, 1): 1, d0.AddDate(0, 0, 2): 1.1}
	pts := Indexed(s, sol, d0.AddDate(0, 0, 2), 2)
	if len(pts) != 3 || pts[0].V != 100 || pts[1].V != 110 || pts[2].V != 110 {
		t.Fatalf("%+v", pts)
	}
}
