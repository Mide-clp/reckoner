package collect

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/testdb"
)

const pagePools = `{"data":[
 {"attributes":{"address":"PoolA","name":"A / SOL","base_token_price_usd":"0.5","reserve_in_usd":"12000.5","volume_usd":{"h24":"900"}},"relationships":{"base_token":{"data":{"id":"solana_MintA"}}}},
 {"attributes":{"address":"PoolB","name":"B / SOL","base_token_price_usd":"2","reserve_in_usd":"800","volume_usd":{"h24":"10"}},"relationships":{"base_token":{"data":{"id":"solana_MintB"}}}}],
 "included":[{"id":"solana_MintA","attributes":{"name":"A","symbol":"AAA"}}]}`

// Every list is saved whole and by member with rank; a member's first
// appearance of the day gets readings at 1, 6 and 24 hours; a list that
// fails is saved as its status, and the others are still read; top gainers
// and losers are read on the hour only.
func TestSnapshotListsAndFollowUps(t *testing.T) {
	db := testdb.Open(t)
	multi := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v3/onchain/pools/trending_search":
			http.Error(w, `{"error":"no"}`, http.StatusNotFound)
		case r.URL.Path == "/api/v3/search/trending":
			_, _ = w.Write([]byte(`{"coins":[{"item":{"id":"bonk","name":"Bonk","symbol":"BONK","data":{"price":0.00002}}},{"item":{"id":"wif","name":"wif","symbol":"WIF","data":{"price":"1.5"}}}]}`))
		case r.URL.Path == "/api/v3/coins/top_gainers_losers":
			_, _ = w.Write([]byte(`{"top_gainers":[{"id":"up1","usd":1},{"id":"up2","usd":2}],"top_losers":[{"id":"down1","usd":3}]}`))
		case strings.HasPrefix(r.URL.Path, "/api/v3/onchain/networks/solana/pools/multi/"):
			multi++
			_, _ = w.Write([]byte(`{"data":[{"id":"solana_PoolA","attributes":{"address":"PoolA","base_token_price_usd":"0.25","reserve_in_usd":"6000","transactions":{"h24":{"buys":3,"sells":4}}},"relationships":{"base_token":{"data":{"id":"solana_MintA"}}}}]}`))
		case r.URL.Path == "/api/v3/simple/price":
			_, _ = w.Write([]byte(`{"bonk":{"usd":0.00003,"usd_market_cap":5,"usd_24h_vol":6}}`))
		default:
			_, _ = w.Write([]byte(pagePools))
		}
	}))
	t.Cleanup(srv.Close)
	now := time.Date(2026, 12, 4, 12, 5, 0, 0, time.UTC)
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
		t.Fatalf("%d snapshots on the hour, want %d", n, len(Lists))
	}
	if n := count(t, d, `select count(*) from list_snapshots where list = 'trending_search_pools' and status = 404 and body is null`); n != 1 {
		t.Errorf("a failed list is saved as its status: %d", n)
	}
	// trending pools: 3 pages ranked 1-2, 21-22, 41-42
	if n := count(t, d, `select count(*) from list_members where list = 'trending_pools' and side = '' and rank in (1, 2, 21, 22, 41, 42)`); n != 6 {
		t.Errorf("trending ranks: %d", n)
	}
	// the 5m, 1h and 6h views are stored as their side, and add no appearance
	if n := count(t, d, `select count(*) from list_members where list = 'trending_pools' and side in ('5m', '1h', '6h') and rank in (1, 2)`); n != 6 {
		t.Errorf("trending ranks: %d", n)
	}
	if n := count(t, d, `select count(*) from list_members where member = 'PoolA' and base_mint = 'MintA' and symbol = 'AAA' and reserve_usd = 12000.5`); n < 1 {
		t.Error("pool member fields")
	}
	if n := count(t, d, `select count(*) from list_members where list = 'top_gainers_losers' and ((side = 'gainers' and rank in (1, 2)) or (side = 'losers' and rank = 1))`); n != 3 {
		t.Errorf("gainers and losers: %d", n)
	}
	// first appearance once per list and day, whatever the page
	if n := count(t, d, `select count(*) from list_appearances where list = 'trending_pools'`); n != 2 {
		t.Errorf("trending appearances: %d, want 2", n)
	}
	if n := count(t, d, `select count(*) from followups`); n != 3*count(t, d, `select count(*) from list_appearances where followed`) {
		t.Errorf("each appearance gets three readings: %d", n)
	}

	// a quarter later: no gainers call, no new appearances
	now = now.Add(15 * time.Minute)
	_ = d.SnapshotLists(ctx)
	if n := count(t, d, `select count(*) from list_snapshots where list = 'top_gainers_losers'`); n != 1 {
		t.Errorf("gainers read off the hour: %d", n)
	}
	if n := count(t, d, `select count(*) from list_appearances where list = 'trending_pools'`); n != 2 {
		t.Errorf("appearances counted twice: %d", n)
	}

	// an hour after the first: the 1-hour readings are taken, pools in one call
	now = time.Date(2026, 12, 4, 13, 7, 0, 0, time.UTC)
	if err := d.FollowUps(ctx); err != nil {
		t.Fatal(err)
	}
	if multi != 1 {
		t.Errorf("%d pools/multi calls, want 1", multi)
	}
	if n := count(t, d, `select count(*) from followups f join list_appearances a on a.id = f.appearance_id
		where a.member = 'PoolA' and f.horizon = '1h' and f.status = 'ok' and f.reserve_usd = 6000 and f.swaps_24h = 7`); n < 1 {
		t.Error("PoolA 1-hour reading")
	}
	if n := count(t, d, `select count(*) from followups f join list_appearances a on a.id = f.appearance_id
		where a.member = 'PoolB' and f.horizon = '1h' and f.status = 'missing'`); n < 1 {
		t.Error("a pool not returned is missing")
	}
	if n := count(t, d, `select count(*) from followups f join list_appearances a on a.id = f.appearance_id
		where a.member = 'bonk' and f.horizon = '1h' and f.status = 'ok' and f.market_cap = 5`); n != 1 {
		t.Error("bonk 1-hour reading")
	}
	if n := count(t, d, `select count(*) from followups where horizon <> '1h' and status <> 'due'`); n != 0 {
		t.Errorf("later horizons taken early: %d", n)
	}
	// two days on, the rest are long overdue: given up, no calls
	multi = 0
	now = now.Add(48 * time.Hour)
	if err := d.FollowUps(ctx); err != nil {
		t.Fatal(err)
	}
	if multi != 0 || count(t, d, `select count(*) from followups where status = 'due'`) != 0 {
		t.Errorf("overdue readings: %d calls, %d still due", multi, count(t, d, `select count(*) from followups where status = 'due'`))
	}
}

// The new pools rule in Go and in the migration's SQL agree, and it keeps
// about 71 in 256.
func TestNewPoolsRule(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	kept := 0
	for i := 0; i < 2000; i++ {
		m := fmt.Sprintf("Pool%dxYz", i)
		var sql bool
		if err := db.QueryRow(ctx, `select get_byte(sha256(convert_to($1::text, 'UTF8')), 0) < 71`, m).Scan(&sql); err != nil {
			t.Fatal(err)
		}
		if sql != Followed("new_pools", m) {
			t.Fatalf("%s: SQL %v, Go %v", m, sql, !sql)
		}
		if sql {
			kept++
		}
	}
	if kept < 480 || kept > 640 || !Followed("trending_pools", "anything") {
		t.Errorf("kept %d of 2000", kept)
	}
}

// Coins on Solana are kept with their mint, once a day.
func TestCoinPlatforms(t *testing.T) {
	db := testdb.Open(t)
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte(`[{"id":"bonk","platforms":{"solana":"DezX"}},{"id":"pepe","platforms":{"ethereum":"0x1"}},{"id":"odd","platforms":{"solana":""}}]`))
	}))
	t.Cleanup(srv.Close)
	now := time.Date(2026, 12, 5, 0, 3, 0, 0, time.UTC)
	d := &Deps{DB: db, CG: cg.NewTest(srv.URL), Now: func() time.Time { return now }}
	d.Wire()
	ctx := context.Background()
	if err := d.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := d.CoinPlatforms(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 || count(t, d, `select count(*) from coin_platforms where coin_id = 'bonk' and solana_mint = 'DezX'`) != 1 || count(t, d, `select count(*) from coin_platforms`) != 1 {
		t.Errorf("calls %d", calls)
	}
}

// A pool's network is read, so pools of other networks are kept in the
// record but not followed.
func TestParseNetwork(t *testing.T) {
	ms := ParseMembers(List{Kind: "pool", Page: 1}, []byte(`{"data":[{"attributes":{"address":"0xabc"},"relationships":{"network":{"data":{"id":"eth"}},"base_token":{"data":{"id":"eth_0x1"}}}},
		{"attributes":{"address":"PoolS"},"relationships":{"network":{"data":{"id":"solana"}},"base_token":{"data":{"id":"solana_M"}}}}]}`))
	if len(ms) != 2 || ms[0].Network != "eth" || ms[1].Network != "solana" || ms[1].BaseMint != "M" {
		t.Errorf("%+v", ms)
	}
}
