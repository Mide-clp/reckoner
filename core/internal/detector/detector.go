// Package detector is the narrative detector. It uses fixed rules, no AI,
// and runs once a day. For each screened CoinGecko category, it:
//   - reads the members as frozen that day, and their daily histories;
//   - fires three signals against Bitcoin;
//   - places the category in a stage;
//   - gives each call 3 to 5 conditions, with thresholds set by rule at the call.
//
// The measures are RelBTC, VolumeRatio, LeaderFires, BasketBreadth and
// CategoryBreakout. Each has a fixed threshold.
package detector

import (
	"math"
	"sort"
	"time"
)

// Point is one coin (or the whole market) on one UTC day.
type Point struct {
	Day       time.Time
	Price     float64
	MarketCap float64
	Volume    float64
}

// Series is one coin's days, oldest first.
type Series []Point

// Day truncates to the UTC day.
func Day(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// At is the point on day exactly.
func (s Series) At(day time.Time) (Point, bool) {
	day = Day(day)
	i := sort.Search(len(s), func(i int) bool { return !s[i].Day.Before(day) })
	if i < len(s) && s[i].Day.Equal(day) {
		return s[i], true
	}
	return Point{}, false
}

// Near is the point on day or, failing that, the day before (the whole
// market's history ends a day early).
func (s Series) Near(day time.Time) (Point, bool) {
	if p, ok := s.At(day); ok {
		return p, true
	}
	return s.At(Day(day).AddDate(0, 0, -1))
}

func back(day time.Time, n int) time.Time { return Day(day).AddDate(0, 0, -n) }

// Thresholds are the signal settings.
type Thresholds struct {
	LeaderRelBTC   float64 // percent ahead of Bitcoin over 30 days
	LeaderVolRatio float64 // last 7 days' volume over the last 30 days'
	LeaderMinMcap  float64 // USD
	BreadthMedian  float64 // the median member's lead over Bitcoin, 30 days, percent
	BreadthUp      float64 // a member is "up" when this far ahead of Bitcoin, percent
	BreadthShare   float64 // percent of members up
	ShareRise      float64 // percent rise in the category's share of the market over 30 days
	ShareVolRatio  float64 // the category's 7-day over 30-day volume
	MinMembers     int     // members with 30 days of history for breadth
	FadeLead30     float64 // fading: the basket was this far ahead of Bitcoin over 30 days
	FadeLag7       float64 // fading: and this far behind it over the last 7 (negative)
}

// Defaults are the detector's thresholds; the fading pair marks a
// narrative that is fading.
var Defaults = Thresholds{LeaderRelBTC: 30, LeaderVolRatio: 1.5, LeaderMinMcap: 1e9, BreadthMedian: 20, BreadthUp: 10, BreadthShare: 50,
	ShareRise: 25, ShareVolRatio: 1.5, MinMembers: 3, FadeLead30: 20, FadeLag7: -10}

// RelBTC is the coin's n-day move against Bitcoin at day, in percent:
// ((P_D / P_{D-n}) / (B_D / B_{D-n}) - 1) * 100.
func RelBTC(coin, btc Series, day time.Time, n int) (float64, bool) {
	p1, ok1 := coin.At(day)
	p0, ok0 := coin.At(back(day, n))
	b1, ok2 := btc.At(day)
	b0, ok3 := btc.At(back(day, n))
	if !ok0 || !ok1 || !ok2 || !ok3 || p0.Price <= 0 || p1.Price <= 0 || b0.Price <= 0 || b1.Price <= 0 {
		return 0, false
	}
	return ((p1.Price/p0.Price)/(b1.Price/b0.Price) - 1) * 100, true
}

func meanVolume(s Series, day time.Time, n int) (float64, bool) {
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

// VolumeRatio is the last 7 days' average volume over the last 30 days'.
func VolumeRatio(s Series, day time.Time) (float64, bool) {
	v7, ok1 := meanVolume(s, day, 7)
	v30, ok2 := meanVolume(s, day, 30)
	if !ok1 || !ok2 || v30 <= 0 {
		return 0, false
	}
	return v7 / v30, true
}

// FallFromHigh is how far the price is under its highest close of the last
// 90 days, in percent (0 at a new high).
func FallFromHigh(s Series, day time.Time) (float64, bool) {
	now, ok := s.At(day)
	if !ok || now.Price <= 0 {
		return 0, false
	}
	hi := 0.0
	for k := 0; k <= 90; k++ {
		if p, ok := s.At(back(day, k)); ok && p.Price > hi {
			hi = p.Price
		}
	}
	return (1 - now.Price/hi) * 100, true
}

// Coin is one member's numbers on a day.
type Coin struct {
	ID        string  `json:"id"`
	Rank      int     `json:"rank"`
	MarketCap float64 `json:"market_cap"`
	Volume    float64 `json:"volume"`
	Rel30     float64 `json:"rel_btc_30d"`
	Has30     bool    `json:"has_30d"`
	Rel7      float64 `json:"rel_btc_7d"`
	Has7      bool    `json:"has_7d"`
	VolRatio  float64 `json:"vol_ratio"`
	HasVol    bool    `json:"has_vol"`
	Fall      float64 `json:"fall_from_high"`
	HasFall   bool    `json:"has_fall"`
	Leader    bool    `json:"leader_fires"`
}

// Numbers reads one member on day.
func Numbers(id string, rank int, s, btc Series, day time.Time, t Thresholds) Coin {
	c := Coin{ID: id, Rank: rank}
	if p, ok := s.At(day); ok {
		c.MarketCap, c.Volume = p.MarketCap, p.Volume
	}
	c.Rel30, c.Has30 = RelBTC(s, btc, day, 30)
	c.Rel7, c.Has7 = RelBTC(s, btc, day, 7)
	c.VolRatio, c.HasVol = VolumeRatio(s, day)
	c.Fall, c.HasFall = FallFromHigh(s, day)
	c.Leader = c.Has30 && c.HasVol && c.MarketCap >= t.LeaderMinMcap && c.Rel30 >= t.LeaderRelBTC && c.VolRatio >= t.LeaderVolRatio
	return c
}

// Median of xs; false when empty.
func Median(xs []float64) (float64, bool) {
	if len(xs) == 0 {
		return 0, false
	}
	c := append([]float64(nil), xs...)
	sort.Float64s(c)
	m := len(c) / 2
	if len(c)%2 == 1 {
		return c[m], true
	}
	return (c[m-1] + c[m]) / 2, true
}

func mean(xs []float64) (float64, bool) {
	if len(xs) == 0 {
		return 0, false
	}
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs)), true
}

// Measures are a category's numbers on a day: its members', the three
// signals and what the stage and conditions read.
type Measures struct {
	Members int `json:"members"`
	// Leader breakout: a member above $1bn at least 30% ahead of Bitcoin
	// over 30 days on 1.5 times its month's volume. Leader is the largest
	// such member; with none, the member furthest ahead of Bitcoin over 30
	// days among the five largest.
	LeaderFires bool    `json:"leader_fires"`
	Leader      string  `json:"leader,omitempty"`
	LeaderFall  float64 `json:"leader_fall_from_high"`
	HasLeader   bool    `json:"has_leader"`
	// Breadth: the median member's lead over Bitcoin over 30 days and the
	// share of members more than 10% ahead; fires at a median of 20% or more
	// with half or more up, over 3 or more members.
	Median30     float64 `json:"median_rel_btc_30d"`
	BreadthShare float64 `json:"breadth_share"`
	Breadth30    int     `json:"breadth_members"`
	BreadthFires bool    `json:"breadth_fires"`
	// Category share breakout: two tests must pass.
	//   - The members' combined value, as a share of the whole market, rises 25% or more over 30 days.
	//   - The members' combined 7-day volume is 1.5 times their 30-day volume or more.
	Share      float64 `json:"share"`
	ShareRise  float64 `json:"share_rise_30d"`
	HasShare   bool    `json:"has_share"`
	BasketVol  float64 `json:"basket_vol_ratio"`
	HasBasketV bool    `json:"has_basket_vol"`
	ShareFires bool    `json:"share_fires"`
	// The equal-weighted basket against Bitcoin: the mean member move.
	Basket7      float64 `json:"basket_rel_btc_7d"`
	Has7         bool    `json:"has_7d"`
	Basket30     float64 `json:"basket_rel_btc_30d"`
	Has30        bool    `json:"has_30d"`
	MedianVolRat float64 `json:"median_vol_ratio"`
	HasVolRat    bool    `json:"has_vol_ratio"`
	Fired        int     `json:"signals_fired"`
	Coins        []Coin  `json:"coins"`
}

// Category reads a category's members (largest first) on day. series
// holds each member's days, btc Bitcoin's and market the whole market's.
func Category(ids []string, series map[string]Series, btc, market Series, day time.Time, t Thresholds) Measures {
	m := Measures{Members: len(ids)}
	var rel30, rel7, vr []float64
	up := 0
	for i, id := range ids {
		c := Numbers(id, i+1, series[id], btc, day, t)
		m.Coins = append(m.Coins, c)
		if c.Has30 {
			rel30 = append(rel30, c.Rel30)
			if c.Rel30 > t.BreadthUp {
				up++
			}
		}
		if c.Has7 {
			rel7 = append(rel7, c.Rel7)
		}
		if c.HasVol {
			vr = append(vr, c.VolRatio)
		}
	}
	// leader
	best := -1
	for i, c := range m.Coins {
		if c.Leader && (best < 0 || c.MarketCap > m.Coins[best].MarketCap) {
			best = i
		}
	}
	m.LeaderFires = best >= 0
	if best < 0 {
		for i, c := range m.Coins {
			if i < 5 && c.Has30 && (best < 0 || c.Rel30 > m.Coins[best].Rel30) {
				best = i
			}
		}
	}
	if best >= 0 {
		m.Leader = m.Coins[best].ID
		m.LeaderFall, m.HasLeader = m.Coins[best].Fall, m.Coins[best].HasFall
	}
	// breadth
	m.Breadth30 = len(rel30)
	if med, ok := Median(rel30); ok {
		m.Median30 = med
		m.BreadthShare = 100 * float64(up) / float64(len(rel30))
		m.BreadthFires = len(rel30) >= t.MinMembers && med >= t.BreadthMedian && m.BreadthShare >= t.BreadthShare
	}
	m.Basket30, m.Has30 = mean(rel30)
	m.Basket7, m.Has7 = mean(rel7)
	m.MedianVolRat, m.HasVolRat = Median(vr)
	// category share: the members with history on both days
	var cap0, cap1 float64
	for _, id := range ids {
		p1, ok1 := series[id].At(day)
		p0, ok0 := series[id].At(back(day, 30))
		if ok1 && ok0 && p1.MarketCap > 0 && p0.MarketCap > 0 {
			cap1 += p1.MarketCap
			cap0 += p0.MarketCap
		}
	}
	g1, ok1 := market.Near(day)
	g0, ok0 := market.Near(back(day, 30))
	if ok1 && ok0 && g1.MarketCap > 0 && g0.MarketCap > 0 && cap0 > 0 {
		m.Share = cap1 / g1.MarketCap
		m.ShareRise = ((cap1/g1.MarketCap)/(cap0/g0.MarketCap) - 1) * 100
		m.HasShare = true
	}
	var v7, v30 float64
	okv := false
	for _, id := range ids {
		s := series[id]
		a, ok7 := meanVolume(s, day, 7)
		b, ok30 := meanVolume(s, day, 30)
		if ok7 && ok30 {
			v7 += a
			v30 += b
			okv = true
		}
	}
	if okv && v30 > 0 {
		m.BasketVol, m.HasBasketV = v7/v30, true
	}
	m.ShareFires = m.HasShare && m.HasBasketV && m.ShareRise >= t.ShareRise && m.BasketVol >= t.ShareVolRatio
	for _, f := range []bool{m.LeaderFires, m.BreadthFires, m.ShareFires} {
		if f {
			m.Fired++
		}
	}
	return m
}

// Stages.
const (
	Emerging = "emerging"
	Building = "building"
	Fading   = "fading"
	Ended    = "ended"
)

// Stage places a category from the day's numbers only:
//   - building: two or three signals fire;
//   - emerging: one signal fires;
//   - fading: no signal fires, and the equal-weighted basket is 20% or more
//     ahead of Bitcoin over 30 days, but 10% or more behind it over 7 days.
//
// Otherwise the stage is "". Only broken call conditions give Ended (see Next).
func Stage(m Measures, t Thresholds) string {
	switch {
	case m.Fired >= 2:
		return Building
	case m.Fired == 1:
		return Emerging
	case m.Has30 && m.Has7 && m.Basket30 >= t.FadeLead30 && m.Basket7 <= t.FadeLag7:
		return Fading
	}
	return ""
}

// Condition is one kill condition: the call holds while Value Op Threshold.
type Condition struct {
	Key       string  `json:"key"`
	Op        string  `json:"op"` // ">=" or "<="
	Threshold float64 `json:"threshold"`
	AtCall    float64 `json:"at_call"`
}

// Holds checks the condition against today's value.
func (c Condition) Holds(v float64) bool {
	if c.Op == "<=" {
		return v <= c.Threshold
	}
	return v >= c.Threshold
}

// Condition keys (the fixed set).
const (
	KeyBreadth = "breadth_share"         // percent of members more than 10% ahead of Bitcoin over 30 days
	KeyVolume  = "median_vol_ratio"      // the median member's 7-day over 30-day volume
	KeyBasket7 = "basket_rel_btc_7d"     // the equal-weighted basket against Bitcoin over 7 days, percent
	KeyFall    = "leader_fall_from_high" // the leader's fall from its 90-day high, percent
	KeyShare   = "share"                 // the members' share of the whole market
)

// Value reads a condition's measure; false when it cannot be read.
func Value(key string, m Measures) (float64, bool) {
	switch key {
	case KeyBreadth:
		return m.BreadthShare, m.Breadth30 > 0
	case KeyVolume:
		return m.MedianVolRat, m.HasVolRat
	case KeyBasket7:
		return m.Basket7, m.Has7
	case KeyFall:
		return m.LeaderFall, m.HasLeader
	case KeyShare:
		return m.Share, m.HasShare
	}
	return 0, false
}

func floorTo(x, step float64) float64 { return math.Floor(x/step) * step }

func ceilTo(x, step float64) float64 { return math.Ceil(x/step) * step }

// Conditions are a call's conditions, set by rule from the numbers at the call.
// Emerging and building hold while all of these are true:
//   - breadth stays at half its value at the call or more (at least 10%, rounded down to 5);
//   - the median member's volume stays at its month's average or more (1.0);
//   - the basket is no more than 10% behind Bitcoin over 7 days;
//   - with a leader, the leader is less than 30% under its 90-day high;
//   - when it can be read, the members' market share stays at 4/5 of the call's or more.
//
// Fading holds while all of these are true:
//   - the basket is no more than 10% ahead of Bitcoin over 7 days;
//   - breadth stays at 50% or under;
//   - the median member's volume stays at 1.5 times its month's or under.
//
// Sometimes the call's own reading is already past a fixed threshold. Then the
// threshold moves just past the reading:
//   - volume: to 4/5 of the reading, rounded down to 0.1;
//   - basket and leader's fall: 10 points further than the reading, rounded to 5.
//
// Thus every condition holds on the day the call is made.
func Conditions(stage string, m Measures) []Condition {
	var out []Condition
	add := func(key, op string, th float64) {
		if v, ok := Value(key, m); ok {
			out = append(out, Condition{Key: key, Op: op, Threshold: th, AtCall: v})
		}
	}
	// A threshold that the call's reading already passes breaks on the day of
	// the call. Thus the threshold moves just past the reading. fix returns the
	// fixed threshold, or the moved one when the reading already passes it.
	fix := func(key, op string, fixed, moved float64) {
		if x, ok := Value(key, m); ok && !(Condition{Op: op, Threshold: fixed}).Holds(x) {
			fixed = moved
		}
		add(key, op, fixed)
	}
	v := func(key string) float64 { x, _ := Value(key, m); return x }
	switch stage {
	case Emerging, Building:
		add(KeyBreadth, ">=", math.Max(10, floorTo(m.BreadthShare/2, 5)))
		fix(KeyVolume, ">=", 1.0, math.Floor(v(KeyVolume)*0.8*10)/10)
		fix(KeyBasket7, ">=", -10, floorTo(v(KeyBasket7), 5)-10)
		fix(KeyFall, "<=", 30, ceilTo(v(KeyFall), 5)+10)
		add(KeyShare, ">=", m.Share*0.8)
	case Fading:
		fix(KeyBasket7, "<=", 10, ceilTo(v(KeyBasket7), 5)+10)
		fix(KeyBreadth, "<=", 50, ceilTo(v(KeyBreadth), 5)+10)
		fix(KeyVolume, "<=", 1.5, math.Ceil(v(KeyVolume)*1.25*10)/10)
	}
	return out
}

// WithLeader returns m with the leader's fall read on coin id. A narrative's
// sign is about the top coin it had on the day it was named. The day's top
// coin can be another one. With no price for id that day, the fall is not
// read.
func (m Measures) WithLeader(id string, s Series, day time.Time) Measures {
	m.Leader = id
	m.LeaderFall, m.HasLeader = FallFromHigh(s, day)
	return m
}

// Check is a condition read on a later day.
type Check struct {
	Condition
	Value float64 `json:"value"`
	Read  bool    `json:"read"`
	Holds bool    `json:"holds"`
}

// CheckAll reads every condition on today's measures. A condition that
// cannot be read is not counted as broken.
func CheckAll(cs []Condition, m Measures) (out []Check, broken int) {
	for _, c := range cs {
		v, ok := Value(c.Key, m)
		k := Check{Condition: c, Value: v, Read: ok, Holds: !ok || c.Holds(v)}
		if !k.Holds {
			broken++
		}
		out = append(out, k)
	}
	return out, broken
}

// Next moves a call's stage when two or more of its conditions are broken:
// building to fading, emerging and fading to ended. Fewer broken: no move.
func Next(stage string, broken int) string {
	if broken < 2 {
		return stage
	}
	switch stage {
	case Building:
		return Fading
	case Emerging, Fading:
		return Ended
	}
	return stage
}
