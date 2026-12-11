package detector

import (
	"math"
	"testing"
	"time"
)

var d0 = time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)

// line makes a series of 91 days ending on d0: price p(k) where k is days
// back from d0, market cap price*1000, volume v(k).
func line(p func(k int) float64, v func(k int) float64) Series {
	var s Series
	for k := 90; k >= 0; k-- {
		s = append(s, Point{Day: d0.AddDate(0, 0, -k), Price: p(k), MarketCap: p(k) * 1000, Volume: v(k)})
	}
	return s
}

func flat(x float64) func(int) float64 { return func(int) float64 { return x } }

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// Bitcoin flat at 100. A coin at 10 thirty days ago and 15 today is 50%
// ahead; at 12 seven days ago it is 25% ahead over 7 days.
func TestRelBTC(t *testing.T) {
	btc := line(flat(100), flat(1))
	coin := line(func(k int) float64 {
		switch {
		case k == 0:
			return 15
		case k <= 7:
			return 12
		}
		return 10
	}, flat(1))
	if r, ok := RelBTC(coin, btc, d0, 30); !ok || !near(r, 50) {
		t.Errorf("30d %v", r)
	}
	if r, ok := RelBTC(coin, btc, d0, 7); !ok || !near(r, 25) {
		t.Errorf("7d %v", r)
	}
	// Bitcoin doubling over 30 days: the same coin is (1.5/2 - 1) = 25% behind
	btc2 := line(func(k int) float64 {
		if k == 0 {
			return 200
		}
		return 100
	}, flat(1))
	if r, _ := RelBTC(coin, btc2, d0, 30); !near(r, -25) {
		t.Errorf("against a doubling Bitcoin %v", r)
	}
	if _, ok := RelBTC(coin[:len(coin)-1], btc, d0, 30); ok {
		t.Error("no point today should not read")
	}
}

// Volume 3 a day for the last 7 days and 1 before: 7-day mean 3, 30-day
// mean (7*3 + 23*1)/30 = 44/30, ratio 3/(44/30) = 90/44.
func TestVolumeRatioAndFall(t *testing.T) {
	s := line(func(k int) float64 {
		if k == 40 {
			return 200 // the 90-day high
		}
		return 150
	}, func(k int) float64 {
		if k < 7 {
			return 3
		}
		return 1
	})
	if r, ok := VolumeRatio(s, d0); !ok || !near(r, 90.0/44) {
		t.Errorf("ratio %v", r)
	}
	if f, ok := FallFromHigh(s, d0); !ok || !near(f, 25) {
		t.Errorf("fall %v, want 25 (150 against a high of 200)", f)
	}
}

// Four members, Bitcoin flat:
//
//	a: $2bn, 10 → 14 (+40% over 30 days), volume 3 then 1 (ratio 90/44 ≈ 2.05): leader fires
//	b: 10 → 13 (+30%)    c: 10 → 12.5 (+25%)    d: 10 → 9 (-10%)
//
// Median of 40, 30, 25, -10 is 27.5; 3 of 4 are more than 10% ahead (75%):
// breadth fires. The market is flat at 10,000,000,000,000 so the share rises
// as the members do: caps 14+13+12.5+9 = 48.5 against 40 (in thousands of
// price units), +21.25%: under 25%, share does not fire. Two signals:
// building.
func TestCategoryBuilding(t *testing.T) {
	btc := line(flat(100), flat(1))
	market := line(flat(1e10), flat(1))
	mk := func(to float64, hot bool) Series {
		return line(func(k int) float64 {
			if k == 0 {
				return to
			}
			return 10
		}, func(k int) float64 {
			if hot && k < 7 {
				return 3
			}
			return 1
		})
	}
	a := mk(14, true)
	for i := range a {
		a[i].MarketCap = 2e9
	}
	series := map[string]Series{"a": a, "b": mk(13, false), "c": mk(12.5, false), "d": mk(9, false)}
	// a's cap is 2e9 on both days, so the share is (2e9 + 13000 + 12500 + 9000) / (2e9 + 30000) of
	// the 30-day-old share: under 1% rise
	m := Category([]string{"a", "b", "c", "d"}, series, btc, market, d0, Defaults)
	if !m.LeaderFires || m.Leader != "a" {
		t.Errorf("leader %v %s", m.LeaderFires, m.Leader)
	}
	if !near(m.Median30, 27.5) || !near(m.BreadthShare, 75) || !m.BreadthFires {
		t.Errorf("breadth %v %v %v", m.Median30, m.BreadthShare, m.BreadthFires)
	}
	if m.ShareFires {
		t.Errorf("share should not fire: %v", m.ShareRise)
	}
	if m.Fired != 2 || Stage(m, Defaults) != Building {
		t.Errorf("fired %d stage %s", m.Fired, Stage(m, Defaults))
	}
	// mean 30-day move (40+30+25-10)/4 = 21.25
	if !near(m.Basket30, 21.25) {
		t.Errorf("basket 30d %v", m.Basket30)
	}
	cs := Conditions(Building, m)
	// breadth threshold: half of 75 is 37.5, down to 35
	if len(cs) < 3 || len(cs) > 5 || cs[0].Key != KeyBreadth || cs[0].Threshold != 35 {
		t.Errorf("conditions %+v", cs)
	}
}

// Two members (breadth needs 3), too small to lead, flat volume, against a
// flat Bitcoin: each 10 → 16.25 → 13, so +30% over 30 days and -20% over
// the last 7. No signal fires; the basket ran and is rolling over: fading.
func TestFading(t *testing.T) {
	btc := line(flat(100), flat(1))
	market := line(flat(1e12), flat(1))
	mk := func() Series {
		return line(func(k int) float64 {
			switch {
			case k == 0:
				return 13 // 10 → 13: +30% over 30 days; 16.25 → 13: -20% over 7
			case k <= 7:
				return 16.25
			}
			return 10
		}, flat(1))
	}
	m := Category([]string{"x", "y"}, map[string]Series{"x": mk(), "y": mk()}, btc, market, d0, Defaults)
	if m.Fired != 0 || !near(m.Basket30, 30) || !near(m.Basket7, -20) {
		t.Fatalf("%+v", m)
	}
	if s := Stage(m, Defaults); s != Fading {
		t.Errorf("stage %q", s)
	}
	cs := Conditions(Fading, m)
	if len(cs) != 3 {
		t.Errorf("fading conditions %+v", cs)
	}
	// a week later the basket is 15% ahead over 7 days and volume is up:
	// two broken, the call ends
	checks, broken := CheckAll(cs, Measures{Basket7: 15, Has7: true, BreadthShare: 40, Breadth30: 2, MedianVolRat: 1.6, HasVolRat: true})
	if broken != 2 || Next(Fading, broken) != Ended || checks[1].Holds != true {
		t.Errorf("broken %d %+v", broken, checks)
	}
}

func TestNextAndUnread(t *testing.T) {
	if Next(Building, 1) != Building || Next(Building, 2) != Fading || Next(Emerging, 3) != Ended {
		t.Error("stage moves")
	}
	// a condition that cannot be read is not broken
	_, broken := CheckAll([]Condition{{Key: KeyFall, Op: "<=", Threshold: 30}}, Measures{})
	if broken != 0 {
		t.Error("unread counted as broken")
	}
	if !(Condition{Op: ">=", Threshold: 1}).Holds(1) || (Condition{Op: "<=", Threshold: 30}).Holds(30.01) {
		t.Error("holds at the threshold")
	}
}

// A fixed threshold already broken at the call moves just beyond the
// reading; one that holds stays as it is.
func TestConditionsHoldAtCall(t *testing.T) {
	m := Measures{BreadthShare: 60, Breadth30: 10, MedianVolRat: 0.92, HasVolRat: true, Basket7: -3, Has7: true, LeaderFall: 36, HasLeader: true, Share: 0.1, HasShare: true}
	got := map[string]float64{}
	for _, c := range Conditions(Emerging, m) {
		got[c.Key] = c.Threshold
		if !c.Holds(c.AtCall) {
			t.Errorf("%s broken at the call: %v %s %v", c.Key, c.AtCall, c.Op, c.Threshold)
		}
	}
	if !near(got[KeyVolume], 0.7) || got[KeyBasket7] != -10 || got[KeyFall] != 50 {
		t.Errorf("%v", got)
	}
}

// A narrative was named with top coin a and the sign "a is no more than 30%
// under its 90-day high". Today a is at 80 after a high of 100: 20% under.
// Today's top coin is b, at 50 after a high of 100: 50% under. Read on b the
// sign is hit. Read on a, the coin it was set on, it holds. A coin with no
// price today is not read, and a sign not read is not counted as hit.
func TestSignReadsTheNamedTopCoin(t *testing.T) {
	a := line(func(k int) float64 {
		if k == 0 {
			return 80
		}
		return 100
	}, flat(1))
	b := line(func(k int) float64 {
		if k == 0 {
			return 50
		}
		return 100
	}, flat(1))
	today := Measures{Leader: "b"}
	today.LeaderFall, today.HasLeader = FallFromHigh(b, d0)
	sign := []Condition{{Key: KeyFall, Op: "<=", Threshold: 30, AtCall: 0}}
	if _, broken := CheckAll(sign, today); broken != 1 {
		t.Fatalf("on today's top coin: %d hit, want 1", broken)
	}
	m := today.WithLeader("a", a, d0)
	checks, broken := CheckAll(sign, m)
	if broken != 0 || !checks[0].Read || !near(checks[0].Value, 20) || m.Leader != "a" {
		t.Errorf("on the named top coin: %d hit, value %v, read %v", broken, checks[0].Value, checks[0].Read)
	}
	gone := today.WithLeader("a", nil, d0)
	checks, broken = CheckAll(sign, gone)
	if broken != 0 || checks[0].Read {
		t.Errorf("no price today: %d hit, read %v", broken, checks[0].Read)
	}
}
