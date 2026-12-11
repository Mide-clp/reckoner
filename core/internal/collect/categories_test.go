package collect

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/reckoner/core/internal/cg"
	"github.com/mide-clp/reckoner/core/internal/testdb"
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
			if r.URL.Query().Get("page") == "2" {
				t.Errorf("a page with fewer than 20 pools has no second page: %s", r.URL)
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
	if n := count(t, d, `select count(*) from coin_days where coin_id = '_global' and day = '2026-12-04' and market_cap = 1 and source = 'global'`); n != 1 {
		t.Error("the whole market's day is kept from the /global answer")
	}
	if n := count(t, d, `select count(*) from onchain_categories where category_id = 'cat-a' and volume_24h = 900 and tx_24h = 12 and volume_change->>'h24' = '1.5'`); n != 1 {
		t.Error("onchain category row")
	}
	if calls["/onchain/categories?3"] != 0 || calls["/onchain/categories?2"] != 1 {
		t.Errorf("pages read: %v", calls)
	}
	if n := count(t, d, `select count(*) from onchain_category_pools where category_id = 'cat-a' and pool = 'PoolA' and rank = 1 and base_mint = 'MintA' and network = 'solana'`); n != 1 {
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
	if after-before != 1 || calls["/onchain/categories/cat-b/pools?1"] != 2 {
		t.Errorf("second run made %d calls, want only the failed one again: %v", after-before, calls)
	}
}

// A pools page with fewer than 20 Solana pools gets a second page; each
// pool keeps its network.
func TestCategoryPoolsSecondPage(t *testing.T) {
	db := testdb.Open(t)
	pools := func(page, sol, eth int) string {
		var rows []string
		for i := 0; i < sol+eth; i++ {
			net, base := "solana", fmt.Sprintf("solana_M%d_%d", page, i)
			if i >= sol {
				net, base = "eth", fmt.Sprintf("eth_0x%d%d", page, i)
			}
			rows = append(rows, fmt.Sprintf(`{"attributes":{"address":"P%d-%d"},"relationships":{"network":{"data":{"id":"%s"}},"base_token":{"data":{"id":"%s"}}}}`, page, i, net, base))
		}
		return `{"data":[` + strings.Join(rows, ",") + `]}`
	}
	pages := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/api/v3")
		switch {
		case p == "/coins/categories":
			_, _ = w.Write([]byte(`[]`))
		case p == "/global":
			_, _ = w.Write([]byte(`{"data":{}}`))
		case p == "/onchain/categories" && r.URL.Query().Get("page") == "1":
			_, _ = w.Write([]byte(`{"data":[{"id":"cat-a","attributes":{"name":"A","h24_volume_usd":"900"}}]}`))
		case p == "/onchain/categories":
			_, _ = w.Write([]byte(`{"data":[]}`))
		case p == "/onchain/categories/cat-a/pools":
			pg := r.URL.Query().Get("page")
			pages[pg]++
			if pg == "1" {
				_, _ = w.Write([]byte(pools(1, 12, 8)))
			} else {
				_, _ = w.Write([]byte(pools(2, 15, 5)))
			}
		default:
			t.Errorf("unexpected call %s", r.URL)
		}
	}))
	t.Cleanup(srv.Close)
	now := time.Date(2026, 12, 6, 0, 10, 0, 0, time.UTC)
	d := &Deps{DB: db, CG: cg.NewTest(srv.URL), Now: func() time.Time { return now }}
	d.Wire()
	ctx := context.Background()
	if err := d.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	if err := d.Categories(ctx); err != nil {
		t.Fatal(err)
	}
	if pages["1"] != 1 || pages["2"] != 1 {
		t.Errorf("pages read %v", pages)
	}
	if n := count(t, d, `select count(*) from onchain_category_pools where category_id = 'cat-a' and network = 'solana'`); n != 27 {
		t.Errorf("solana pools %d, want 27", n)
	}
	if n := count(t, d, `select count(*) from onchain_category_pools where category_id = 'cat-a' and network = 'eth' and rank > 20`); n != 5 {
		t.Errorf("page 2 ranks %d", n)
	}
	_ = d.Categories(ctx)
	if pages["2"] != 1 {
		t.Error("page 2 read twice in a day")
	}
}

// A /global answer gives the whole market's value and volume in many
// currencies. The US dollar ones are kept: here $1.7 trillion and $70
// billion. An answer with no dollar value, or a value of 0, gives no day.
func TestGlobalDay(t *testing.T) {
	body := []byte(`{"data":{"markets":1527,"total_market_cap":{"btc":37000000,"usd":1700000000000.5},"total_volume":{"btc":1500000,"usd":70000000000}}}`)
	mcap, volume, ok := globalDay(body)
	if !ok || mcap != 1700000000000.5 || volume == nil || *volume != 70000000000 {
		t.Errorf("got %v %v %v", mcap, volume, ok)
	}
	if mcap, volume, ok := globalDay([]byte(`{"data":{"total_market_cap":{"usd":2}}}`)); !ok || mcap != 2 || volume != nil {
		t.Errorf("no volume: got %v %v %v", mcap, volume, ok)
	}
	for _, b := range []string{`{"data":{"total_market_cap":{"btc":37000000}}}`, `{"data":{"total_market_cap":{"usd":0}}}`, `{"data":{}}`, `not json`} {
		if _, _, ok := globalDay([]byte(b)); ok {
			t.Errorf("%s should give no day", b)
		}
	}
}
