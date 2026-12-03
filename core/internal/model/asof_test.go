package model_test

import (
	"context"
	"testing"
	"time"

	"github.com/mide-clp/half-life/core/internal/model"
	"github.com/mide-clp/half-life/core/internal/replay"
	"github.com/mide-clp/half-life/core/internal/testdb"
)

// TestLoadReadsNothingAfterAsOf (review finding 19): read as of a day
// earlier, no reading, check, event, event read or buy stored after that
// time is seen, and the same as-of gives the same data twice.
func TestLoadReadsNothingAfterAsOf(t *testing.T) {
	ctx := context.Background()
	db := testdb.Open(t)
	set, err := replay.Find("../../../fixtures")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := replay.Ensure(ctx, db, set); err != nil {
		t.Fatal(err)
	}
	at := set.Manifest.AsOf.Add(-24 * time.Hour)
	d, err := model.Load(ctx, db, at)
	if err != nil {
		t.Fatal(err)
	}
	full, _ := model.Load(ctx, db, set.Manifest.AsOf)
	if len(d.Launches) >= len(full.Launches) {
		t.Errorf("a day earlier holds %d launches of %d", len(d.Launches), len(full.Launches))
	}
	for _, l := range d.Launches {
		if l.BornAt.After(at) {
			t.Fatalf("launch %d born after as of", l.ID)
		}
		for _, r := range l.Readings {
			if r.ObservedAt != nil && r.ObservedAt.After(at) {
				t.Fatalf("launch %d: a reading observed after as of", l.ID)
			}
		}
		for _, c := range d.Checks[l.ID] {
			if c.ReadAt.After(at) {
				t.Fatalf("launch %d: a check read after as of", l.ID)
			}
		}
	}
	for p, ev := range d.Events {
		for _, e := range ev {
			if e.At.After(at) {
				t.Fatalf("pool %s: an event after as of", p)
			}
		}
	}
	for p, r := range d.EventsRead {
		if r.After(at) {
			t.Fatalf("pool %s: read after as of", p)
		}
	}
	for _, b := range d.Buys {
		if b.At.After(at) {
			t.Fatal("a buy after as of")
		}
	}
	again, _ := model.Load(ctx, db, at)
	if len(again.Launches) != len(d.Launches) || len(again.Buys) != len(d.Buys) || len(again.Slots) != len(d.Slots) {
		t.Error("the same as of read twice differs")
	}
}
