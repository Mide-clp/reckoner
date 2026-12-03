package publish

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/mide-clp/half-life/core/internal/lifetable"
	"github.com/mide-clp/half-life/core/internal/model"
)

// TestBandsAreTestedOutOfSample covers review finding 17: wallets ranked
// on earlier launches are reported on later ones. Here the earlier record
// differs by wallet but every wallet's later launches are alive half the
// time, so every band must come out about as the base, not above it.
func TestBandsAreTestedOutOfSample(t *testing.T) {
	cut := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	asOf := cut.AddDate(0, 0, 15)
	d := &model.Data{AsOf: asOf, ByID: map[int64]int{}}
	var id int64
	add := func(born time.Time, alive bool) int64 {
		id++
		v := 100.0
		if alive {
			v = 9000
		}
		l := lifetable.Launch{ID: id, BornAt: born, Readings: map[string]lifetable.Reading{}}
		for _, a := range lifetable.Ages[:5] {
			at := born.Add(a.Dur + time.Minute)
			x := v
			l.Readings[a.Key] = lifetable.Reading{Age: a.Key, Status: lifetable.StatusOK, ReserveUSD: &x, ObservedAt: &at}
		}
		d.ByID[id] = len(d.Launches)
		d.Launches = append(d.Launches, l)
		return id
	}
	for w := 0; w < 20; w++ {
		wallet := fmt.Sprintf("W%02d", w)
		for i := 0; i < 40; i++ { // earlier: wallet w is alive w out of 20 times
			l := add(cut.AddDate(0, 0, -10).Add(time.Duration(i)*time.Minute), i%20 < w)
			d.Buys = append(d.Buys, model.Buy{Launch: l, Wallet: wallet, At: cut})
		}
		for i := 0; i < 10; i++ { // later: everyone alive half the time
			l := add(cut.Add(time.Duration(i)*time.Hour), i%2 == 0)
			d.Buys = append(d.Buys, model.Buy{Launch: l, Wallet: wallet, At: cut})
		}
	}
	r := &Result{AsOf: asOf, Data: d, Cohort: Week{From: cut, To: cut.AddDate(0, 0, 6)}}
	r.computeBuyers()
	if len(r.BuyerBands) != 3 || r.BaseShare == nil || math.Abs(*r.BaseShare-0.5) > 1e-9 {
		t.Fatalf("bands %d, base %v", len(r.BuyerBands), r.BaseShare)
	}
	for _, b := range r.BuyerBands {
		if b.VsBase == nil || math.Abs(*b.VsBase-1) > 1e-9 {
			t.Errorf("%s band: %v times the base, want 1 (the later record is the same for all)", b.Band, b.VsBase)
		}
	}
}
