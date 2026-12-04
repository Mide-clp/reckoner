package collect

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/testdb"
)

// The day's category reads are saved whole and by row; onchain category
// pages stop at an empty page; only the busiest categories get a pools
// call; one failed pools read is saved and the others go on; a second run
// that day makes no call already answered.
func TestCategories(t *testing.T) {
	db := testdb.Open(t)
	calls := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/api/v3")
		calls[p+"?"+r.URL.Query().Get("page")]++
		switch {
		case p == "/coins/categories":
			_, _ = w.Write([]byte(`[{"id":"meme-token","name":"Meme","market_cap":1000.5,"market_cap_change_24h":-2.5,"volume_24h":300,"top_3_coins_id":["bonk","wif","popcat"],"updated_at":"2026-12-04T11:00:00Z"},{"id":"ai","name":"AI","market_cap":null}]`))
		case p == "/global":
			_, _ = w.Write([]byte(`{"data":{"total_market_cap":{"usd":1}}}`))
		case p == "/onchain/categories" && r.URL.Query().Get("page") == "1":
			_, _ = w.Write([]byte(`{"data":[{"id":"cat-a","attributes":{"name":"A","h24_volume_usd":"900","h24_tx_count":12,"reserve_in_usd":"5","volume_change_percentage":{"h24":"1.5"}}},{"id":"cat-b","attributes":{"name":"B","h24_volume_usd":"100"}}]}`))
		case p == "/onchain/categories":
			_, _ = w.Write([]byte(`{"data":[]}`))
		case p == "/onchain/categories/cat-b/pools":
			http.Error(w, `{"error":"no"}`, http.StatusForbidden)
		case strings.HasPrefix(p, "/onchain/categories/"):
			if r.URL.Query().Get("network") != "solana" {
				t.Errorf("pools asked without network=solana: %s", r.URL)
			}
			_, _ = w.Write([]byte(pagePools))
		default:
			t.Errorf("unexpected call %s", r.URL)
		}
	}))
	t.Cleanup(srv.Close)
	now := time.Date(2026, 12, 4, 0, 10, 0, 0, time.UTC)
	d := &Deps{DB: db, CG: cg.NewTest(srv.URL), Now: func() time.Time { return now }}
	d.Wire()
	ctx := context.Background()
	if err := d.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	if err := d.Categories(ctx); err == nil || !strings.Contains(err.Error(), "cat-b") {
		t.Errorf("the failed pools read should be reported: %v", err)
	}
	if n := count(t, d, `select count(*) from category_totals where category_id = 'meme-token' and market_cap = 1000.5 and change_24h = -2.5 and top_3[1] = 'bonk'`); n != 1 {
		t.Error("category totals row")
	}
	if n := count(t, d, `select count(*) from category_totals`); n != 2 {
		t.Errorf("%d category rows, want 2", n)
	}
	if n := count(t, d, `select count(*) from category_reads where source = 'global' and status = 200 and body is not null`); n != 1 {
		t.Error("global saved whole")
	}
	if n := count(t, d, `select count(*) from onchain_categories where category_id = 'cat-a' and volume_24h = 900 and tx_24h = 12 and volume_change->>'h24' = '1.5'`); n != 1 {
		t.Error("onchain category row")
	}
	if calls["/onchain/categories?3"] != 0 || calls["/onchain/categories?2"] != 1 {
		t.Errorf("pages read: %v", calls)
	}
	if n := count(t, d, `select count(*) from onchain_category_pools where category_id = 'cat-a' and pool = 'PoolA' and rank = 1 and base_mint = 'MintA'`); n != 1 {
		t.Error("category pool row")
	}
	if n := count(t, d, `select count(*) from category_reads where source = 'onchain_category_pools' and key = 'cat-b' and status = 403 and body is null`); n != 1 {
		t.Error("the failed read is saved as its status")
	}
	before := 0
	for _, v := range calls {
		before += v
	}
	now = now.Add(time.Hour)
	_ = d.Categories(ctx)
	after := 0
	for _, v := range calls {
		after += v
	}
	if after-before != 1 || calls["/onchain/categories/cat-b/pools?"] != 2 {
		t.Errorf("second run made %d calls, want only the failed one again: %v", after-before, calls)
	}
}
