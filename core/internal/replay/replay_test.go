package replay_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mide-clp/half-life/core/internal/replay"
	"github.com/mide-clp/half-life/core/internal/testdb"
)

// TestReplayNeverLoadsOverLiveData: starting replay on a database that
// holds live collection refuses, and the live rows stay.
func TestReplayNeverLoadsOverLiveData(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	set, err := replay.Find("../../../fixtures")
	if err != nil {
		t.Fatal(err)
	}
	born := time.Date(2026, 12, 3, 1, 0, 0, 0, time.UTC)
	if _, err := db.Exec(ctx, `insert into launchpads (id, name, dex_ids, category_ids, separable) values ('pump-fun', 'pump.fun', '{pump-fun}', '{}', true)
		on conflict do nothing`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `insert into launches (base_mint, launchpad_id, first_pool, current_pool, born_at, slot_start, source, first_seen_at)
		values ('LIVEMINT', 'pump-fun', 'LIVEPOOL', 'LIVEPOOL', $1, $2, 'sampler', $1)`, born, born.Truncate(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := replay.Ensure(ctx, db, set); !errors.Is(err, replay.ErrLiveData) {
		t.Fatalf("Ensure over live data: %v", err)
	}
	var n int
	_ = db.QueryRow(ctx, `select count(*) from launches where base_mint = 'LIVEMINT'`).Scan(&n)
	if n != 1 {
		t.Fatal("the live launch is gone")
	}
}
