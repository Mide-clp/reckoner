package detector

import "time"

// Outcome is one call's result after a horizon (A8): its coins as frozen
// on the day of the call, counted equally, against Bitcoin.
type Outcome struct {
	Days     int     `json:"days"`
	Coins    int     `json:"coins"`    // members at the call
	Priced   int     `json:"priced"`   // members with a price at the call and one at the end
	Basket   float64 `json:"basket"`   // the equal-weighted move of its coins
	Bitcoin  float64 `json:"bitcoin"`  // Bitcoin's move
	VsBTC    float64 `json:"vs_btc"`   // (1 + Basket) / (1 + Bitcoin) - 1
	BeatBTC  bool    `json:"beat_btc"` // VsBTC > 0
	Complete bool    `json:"complete"` // every member priced at both ends
}

// Settle is the price a coin is counted at on day: its point that day, or
// its last point in the 7 days before when it has none (a coin that stops
// trading is counted at its last price, not dropped).
func Settle(s Series, day time.Time) (float64, bool) {
	for k := 0; k <= 7; k++ {
		if p, ok := s.At(back(day, k)); ok && p.Price > 0 {
			return p.Price, true
		}
	}
	return 0, false
}

// Record works out a call's outcome after days: for each member frozen at
// the call, its price on the day of the call and days later (Settle), the
// equal-weighted mean of their moves, and that against Bitcoin's move over
// the same days. Members without both prices are left out and counted in
// Coins but not Priced; ok is false when none is priced or Bitcoin is not.
func Record(members []string, series map[string]Series, btc Series, called time.Time, days int) (Outcome, bool) {
	o := Outcome{Days: days, Coins: len(members)}
	end := Day(called).AddDate(0, 0, days)
	b0, ok0 := btc.At(called)
	b1, ok1 := Settle(btc, end)
	if !ok0 || !ok1 || b0.Price <= 0 {
		return o, false
	}
	sum := 0.0
	for _, id := range members {
		p0, okA := series[id].At(called)
		p1, okB := Settle(series[id], end)
		if !okA || !okB || p0.Price <= 0 {
			continue
		}
		sum += p1/p0.Price - 1
		o.Priced++
	}
	if o.Priced == 0 {
		return o, false
	}
	o.Basket = sum / float64(o.Priced)
	o.Bitcoin = b1/b0.Price - 1
	o.VsBTC = (1+o.Basket)/(1+o.Bitcoin) - 1
	o.BeatBTC = o.VsBTC > 0
	o.Complete = o.Priced == o.Coins
	return o, true
}
