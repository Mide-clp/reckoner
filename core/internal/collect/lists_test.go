package collect

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/testdb"
)

// Every list is saved whole with the time it was read; a list that fails is
// saved as its status, and the others are still read.
func TestSnapshotLists(t *testing.T) {
	db := testdb.Open(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v3/onchain/pools/trending_search":
			http.Error(w, `{"error":"no"}`, http.StatusNotFound)
		case "/api/v3/search/trending":
			_, _ = w.Write([]byte(`{"coins":[{"item":{}},{"item":{}}],"nfts":[]}`))
		case "/api/v3/coins/top_gainers_losers":
			_, _ = w.Write([]byte(`{"top_gainers":[{},{},{}],"top_losers":[{}]}`))
		default:
			_, _ = w.Write([]byte(`{"data":[{"id":"a"},{"id":"b"}]}`))
		}
	}))
	t.Cleanup(srv.Close)
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	d := &Deps{DB: db, CG: cg.NewTest(srv.URL), Now: func() time.Time { return now }}
	d.Wire()
	ctx := context.Background()
	if err := d.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	if err := d.SnapshotLists(ctx); err == nil {
		t.Error("a failed list should be reported")
	}
	if n := count(t, d, `select count(*) from list_snapshots`); n != len(Lists) {
		t.Fatalf("%d snapshots, want %d", n, len(Lists))
	}
	if n := count(t, d, `select count(*) from list_snapshots where list = 'trending_pools' and items = 2 and body is not null and fetched_at = $1`, now); n != 4 {
		t.Errorf("trending pools snapshots: %d, want 4 (one per duration)", n)
	}
	if n := count(t, d, `select count(*) from list_snapshots where list = 'trending_search_pools' and status = 404 and body is null`); n != 1 {
		t.Errorf("a failed list is saved as its status: %d", n)
	}
	if n := count(t, d, `select items from list_snapshots where list = 'search_trending'`); n != 2 {
		t.Errorf("search trending items: %d", n)
	}
	if n := count(t, d, `select items from list_snapshots where list = 'top_gainers_losers'`); n != 4 {
		t.Errorf("gainers and losers items: %d", n)
	}
	if n := count(t, d, `select count(distinct params) from list_snapshots where list = 'trending_pools'`); n != 4 {
		t.Errorf("trending durations kept apart: %d", n)
	}
}
