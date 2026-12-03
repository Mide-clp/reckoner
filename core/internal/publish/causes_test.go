package publish

import (
	"testing"
	"time"

	"github.com/mide-clp/half-life/core/internal/lifetable"
	"github.com/mide-clp/half-life/core/internal/model"
)

// TestCauseNotReadYet covers review finding 10: a death on a covered venue
// is "not read yet" until the pool's events are read after it, then
// "faded" or "liquidity removed" from what was read.
func TestCauseNotReadYet(t *testing.T) {
	born := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	at1, at6 := born.Add(time.Hour+3*time.Minute), born.Add(6*time.Hour+3*time.Minute)
	v1, v6 := 9000.0, 100.0
	l := lifetable.Launch{ID: 1, BornAt: born, Readings: map[string]lifetable.Reading{
		"1h": {Age: "1h", Status: lifetable.StatusOK, ReserveUSD: &v1, ObservedAt: &at1, Pool: "P"},
		"6h": {Age: "6h", Status: lifetable.StatusOK, ReserveUSD: &v6, ObservedAt: &at6, Pool: "P"},
	}}
	d := &model.Data{AsOf: born.Add(7 * time.Hour), Pools: map[int64][]model.PoolRef{1: {{Address: "P", DexID: "pumpswap", At: born}}},
		Events: map[string][]model.Event{}, EventsRead: map[string]time.Time{}}
	r := &Result{AsOf: d.AsOf, Data: d}
	if c, _ := r.CauseOf(l, 1); c != "not_read" {
		t.Errorf("never read: %s", c)
	}
	d.EventsRead["P"] = at6.Add(-time.Minute)
	if c, _ := r.CauseOf(l, 1); c != "not_read" {
		t.Errorf("read before the death only: %s", c)
	}
	d.EventsRead["P"] = at6.Add(10 * time.Minute)
	if c, _ := r.CauseOf(l, 1); c != "faded" {
		t.Errorf("read after, no removal: %s", c)
	}
	d.Events["P"] = []model.Event{{Pool: "P", Tx: "T", Kind: "remove", USD: 8000, At: born.Add(3 * time.Hour)}}
	if c, tx := r.CauseOf(l, 1); c != "liquidity_removed" || tx != "T" {
		t.Errorf("read after, a removal: %s %s", c, tx)
	}
}
