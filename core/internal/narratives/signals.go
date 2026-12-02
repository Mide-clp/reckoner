// Package narratives is the pure maths behind the narratives page: each
// kept Solana sector's share of the tracked sectors, its change over 7
// days, its move against SOL over 30 days and its value indexed to 100.
//
// Carried from crypto-research-harness core/internal/themes: Day and back
// (signals.go), CategoryBreakout's share arithmetic (signals.go L418), RelBTC
// re-pointed at SOL (L69), VolumeRatio (L95) and basketSeries' index to 100
// against the benchmark (api.go L430). The harness filter Generic (scan.go
// L126) excluded solana-meme and every ecosystem category; Half-Life keeps
// exactly those, as a fixed list (the sectors table).
package narratives

import (
	"math"
	"sort"
	"time"
)

// Day truncates to the UTC day.
func Day(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func back(day time.Time, n int) time.Time { return day.AddDate(0, 0, -n) }

// Point is one sector-day.
type Point struct {
	Day       time.Time
	MarketCap float64
	Volume    float64
}

// Series is one sector's days, oldest first.
type Series []Point

// At finds a day.
func (s Series) At(day time.Time) (Point, bool) {
	day = Day(day)
	i := sort.Search(len(s), func(i int) bool { return !Day(s[i].Day).Before(day) })
	if i < len(s) && Day(s[i].Day).Equal(day) {
		return s[i], true
	}
	return Point{}, false
}

// Shares is each sector's share of the tracked total on day. A sector with
// no snapshot that day is left out of the total.
func Shares(all map[string]Series, day time.Time) map[string]float64 {
	total := 0.0
	caps := map[string]float64{}
	for id, s := range all {
		if p, ok := s.At(day); ok && p.MarketCap > 0 {
			caps[id] = p.MarketCap
			total += p.MarketCap
		}
	}
	out := map[string]float64{}
	if total <= 0 {
		return out
	}
	for id, c := range caps {
		out[id] = c / total
	}
	return out
}

// ShareChange is the change in a sector's share, in percentage points,
// over n days ending at day, computed from two stored snapshots (never from
// CoinGecko's own change field). ok is false without both readings.
func ShareChange(all map[string]Series, id string, day time.Time, n int) (pts float64, ok bool) {
	now := Shares(all, day)
	then := Shares(all, back(day, n))
	a, ok1 := now[id]
	b, ok2 := then[id]
	if !ok1 || !ok2 {
		return 0, false
	}
	return (a - b) * 100, true
}

// RelSOL is the sector's n-day change in value against SOL's price, in
// percent: ((V_D / V_{D-n}) / (S_D / S_{D-n}) - 1) * 100.
func RelSOL(s Series, sol map[time.Time]float64, day time.Time, n int) (float64, bool) {
	p1, ok1 := s.At(day)
	p0, ok0 := s.At(back(day, n))
	b1, ok2 := sol[Day(day)]
	b0, ok3 := sol[Day(back(day, n))]
	if !ok0 || !ok1 || !ok2 || !ok3 || p0.MarketCap <= 0 || b0 <= 0 || b1 <= 0 {
		return 0, false
	}
	return ((p1.MarketCap/p0.MarketCap)/(b1/b0) - 1) * 100, true
}

// VolumeRatio is the last 7 days' average volume over the last 30 days'.
func VolumeRatio(s Series, day time.Time) (float64, bool) {
	mean := func(n int) (float64, bool) {
		sum := 0.0
		for k := 0; k < n; k++ {
			p, ok := s.At(back(day, k))
			if !ok {
				return 0, false
			}
			sum += p.Volume
		}
		return sum / float64(n), true
	}
	v7, ok1 := mean(7)
	v30, ok2 := mean(30)
	if !ok1 || !ok2 || v30 <= 0 {
		return 0, false
	}
	return v7 / v30, true
}

// IndexPoint is one day of a sector's value against SOL, indexed to 100.
type IndexPoint struct {
	Day string  `json:"day"`
	V   float64 `json:"v"`
}

// Indexed is the sector's value over SOL, 100 on the first of the last
// days days that both exist.
func Indexed(s Series, sol map[time.Time]float64, day time.Time, days int) []IndexPoint {
	var out []IndexPoint
	var p0, b0 float64
	for k := days; k >= 0; k-- {
		d := back(Day(day), k)
		p, ok := s.At(d)
		b, okb := sol[d]
		if !ok || !okb || p.MarketCap <= 0 || b <= 0 {
			continue
		}
		if p0 == 0 {
			p0, b0 = p.MarketCap, b
		}
		v := (p.MarketCap / p0) / (b / b0) * 100
		out = append(out, IndexPoint{Day: d.Format("2006-01-02"), V: math.Round(v*100) / 100})
	}
	return out
}
