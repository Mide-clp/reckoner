package dayedition

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/mide-clp/half-life/core/internal/testdb"
	"github.com/mide-clp/half-life/core/internal/testdb/synthset"
)

// TestEditionIsTheSameEachTime: a day's edition is built from what was
// recorded by its seal, so building it twice gives the same bytes, and a
// day with nothing saved says so.
func TestEditionIsTheSameEachTime(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	set, err := synthset.Find()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := synthset.Ensure(ctx, db, set); err != nil {
		t.Fatal(err)
	}
	var day time.Time
	if err := db.QueryRow(ctx, `select (max(born_at) at time zone 'utc')::date - 2 from launches`).Scan(&day); err != nil {
		t.Fatal(err)
	}
	a, items, err := Lines(ctx, db, day)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := Lines(ctx, db, day)
	if err != nil || !bytes.Equal(a, b) {
		t.Fatalf("two builds of one day differ (%v)", err)
	}
	var e Edition
	if err := json.Unmarshal(a, &e); err != nil {
		t.Fatal(err)
	}
	if items == 0 || e.Launchpads.All.Launches == 0 || len(e.Launchpads.All.Trading) == 0 {
		t.Errorf("the day's launches are missing: %d items, %d launches", items, e.Launchpads.All.Launches)
	}
	if e.Day != day.Format("2006-01-02") || !e.AsOf.Equal(day.Add(24*time.Hour+SealAfter)) {
		t.Errorf("day %s sealed as of %s", e.Day, e.AsOf)
	}
	for _, tr := range e.Launchpads.All.Trading {
		if tr.Alive > tr.Of {
			t.Errorf("%s at %s: %d still trading of %d", tr.Launched, tr.Age, tr.Alive, tr.Of)
		}
	}
	// nothing was saved on the lists that day in this data: the edition says so
	var n int
	_ = db.QueryRow(ctx, `select count(*) from list_snapshots where fetched_at >= $1 and fetched_at < $2`, day, day.Add(24*time.Hour)).Scan(&n)
	gap := false
	for _, g := range e.Gaps {
		gap = gap || g.Part == "lists"
	}
	if n == 0 && !gap {
		t.Error("a day with no lists saved names no gap")
	}
}
