package cg

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
)

const fakeKey = "test-key-not-real"

func fake(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c := New(clients.NewTestClients(srv.URL).HTTP, fakeKey)
	c.Base = srv.URL
	return c
}

// F3 check 2: no sampler request sorts or filters by volume, liquidity,
// trend or score.
func TestWindowQueryOnlyTimeVenueAndPage(t *testing.T) {
	w := Window{Dex: "pump-fun", From: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), To: time.Date(2026, 12, 1, 11, 0, 0, 0, time.UTC), Page: 2}
	q := w.Query()
	allowed := map[string]bool{"networks": true, "dexes": true, "sort": true, "pool_created_hour_min": true, "pool_created_hour_max": true, "page": true}
	for k := range q {
		if !allowed[k] {
			t.Errorf("unexpected parameter %q", k)
		}
	}
	if q.Get("sort") != "pool_created_at_desc" {
		t.Errorf("sort = %q", q.Get("sort"))
	}
	enc := strings.ToLower(q.Encode())
	for _, bad := range []string{"volume", "liquidity", "reserve", "trend", "score", "tx_count", "fdv", "market_cap", "h24"} {
		if strings.Contains(enc, bad) {
			t.Errorf("query mentions %q: %s", bad, enc)
		}
	}
	if q.Get("pool_created_hour_min") != "1796119200" || q.Get("pool_created_hour_max") != "1796122800" {
		t.Errorf("window = %s..%s", q.Get("pool_created_hour_min"), q.Get("pool_created_hour_max"))
	}
}

const poolsBody = `{"data":[
 {"id":"solana_P1","type":"pool","attributes":{"address":"P1","name":"AAA / SOL","pool_created_at":"2026-12-01T10:40:00Z",
   "base_token_price_usd":"0.0000051","base_token_price_native_currency":"0.00000003","reserve_in_usd":"5123.4",
   "volume_usd":{"m5":"1","h24":"9000.5"},"transactions":{"h24":{"buys":120,"sells":"80"}},
   "launchpad_details":{"graduation_percentage":100,"completed":true,"migrated_destination_pool_address":"P1NEW"}},
  "relationships":{"base_token":{"data":{"id":"solana_MINT1"}},"quote_token":{"data":{"id":"solana_So11111111111111111111111111111111111111112"}},"dex":{"data":{"id":"pump-fun"}}}},
 {"id":"solana_P2","type":"pool","attributes":{"address":"P2","name":"BBB / SOL","pool_created_at":"2026-12-01T10:20:00Z","reserve_in_usd":null},
  "relationships":{"base_token":{"data":{"id":"solana_MINT2"}},"dex":{"data":{"id":"pump-fun"}}}},
 {"id":"solana_P3","type":"pool","attributes":{"address":"P3"},"relationships":{}}
]}`

func TestParsePools(t *testing.T) {
	ps, n, err := ParsePools([]byte(poolsBody))
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 || len(ps) != 2 {
		t.Fatalf("n=%d pools=%d, want 3 and 2 (one without a base token is skipped)", n, len(ps))
	}
	p := ps[0]
	if p.BaseMint != "MINT1" || p.Dex != "pump-fun" || p.QuoteMint == "" {
		t.Errorf("relationships: %+v", p)
	}
	if p.ReserveUSD == nil || *p.ReserveUSD != 5123.4 || p.Volume24h == nil || *p.Volume24h != 9000.5 {
		t.Errorf("numbers: %+v", p)
	}
	if p.Swaps24h == nil || *p.Swaps24h != 200 {
		t.Errorf("swaps = %v, want 200 (buys + sells, number or string)", p.Swaps24h)
	}
	if p.Completed == nil || !*p.Completed || p.MigratedTo != "P1NEW" {
		t.Errorf("launchpad details: %+v", p)
	}
	if !p.CreatedAt.Equal(time.Date(2026, 12, 1, 10, 40, 0, 0, time.UTC)) {
		t.Errorf("created = %v", p.CreatedAt)
	}
	if ps[1].ReserveUSD != nil {
		t.Errorf("null reserve should be absent")
	}
	if Symbol("AAA / SOL") != "AAA" {
		t.Error("symbol")
	}
}

func TestKeyHeaderSentAndNeverInURL(t *testing.T) {
	var gotKey, gotPath string
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotPath = r.Header.Get("x-cg-pro-api-key"), r.URL.Path
		_, _ = w.Write([]byte(poolsBody))
	})
	var recorded *clients.Resp
	c.Record = func(_ context.Context, r *clients.Resp) { recorded = r }
	got, r, err := c.For("reader").PoolsMulti(context.Background(), []string{"P1", "P2"})
	if err != nil {
		t.Fatal(err)
	}
	if gotKey != fakeKey {
		t.Errorf("key header = %q", gotKey)
	}
	if gotPath != "/api/v3/onchain/networks/solana/pools/multi/P1,P2" {
		t.Errorf("path = %q", gotPath)
	}
	if len(got) != 2 || got["P1"].BaseMint != "MINT1" {
		t.Errorf("pools = %+v", got)
	}
	if recorded == nil || recorded.Hash == "" || strings.Contains(recorded.URL, fakeKey) || strings.Contains(r.URL, fakeKey) {
		t.Errorf("recorded = %+v", recorded)
	}
}

func TestMultiRefusesOver50(t *testing.T) {
	c := fake(t, func(w http.ResponseWriter, r *http.Request) { t.Error("no call expected") })
	addrs := make([]string, MultiMax+1)
	if _, _, err := c.For("reader").PoolsMulti(context.Background(), addrs); err == nil {
		t.Error("want an error over 50 pools")
	}
}

func TestGateRefusesBeforeSending(t *testing.T) {
	c := fake(t, func(w http.ResponseWriter, r *http.Request) { t.Error("a refused call must not be sent") })
	c.Gate = func(context.Context, string) error { return context.DeadlineExceeded }
	if _, _, err := c.For("sampler").Dexes(context.Background(), 1); err == nil {
		t.Error("want the gate's error")
	}
}

func TestTokenInfoTradesEvents(t *testing.T) {
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/info"):
			_, _ = w.Write([]byte(`{"data":{"attributes":{"address":"MINT1","name":"Aaa","symbol":"AAA","coingecko_coin_id":null,
				"categories":["pump-fun","solana-meme-coins"],"mint_authority":"no","freeze_authority":"Fz111",
				"holders":{"count":40,"distribution_percentage":{"top_10":"42.5","11_30":"20"}},"developer_holding_percentage":3.2}}}`))
		case strings.HasSuffix(r.URL.Path, "/trades"):
			_, _ = w.Write([]byte(`{"data":[
				{"attributes":{"tx_hash":"T2","tx_from_address":"W2","kind":"sell","volume_in_usd":"10","block_timestamp":"2026-12-01T10:50:00Z"}},
				{"attributes":{"tx_hash":"T1","tx_from_address":"W1","kind":"buy","volume_in_usd":"25.5","block_timestamp":"2026-12-01T10:45:00Z"}}]}`))
		case strings.HasSuffix(r.URL.Path, "/liquidity_events"):
			_, _ = w.Write([]byte(`{"data":[
				{"attributes":{"tx_hash":"L1","kind":"remove","volume_in_usd":"4000","block_timestamp":"2026-12-01T12:00:00Z"}},
				{"attributes":{"tx_hash":"L2","event_type":"add_liquidity","value_in_usd":"100","block_timestamp":"2026-12-01T11:00:00Z"}},
				{"attributes":{"tx_hash":"L3","kind":"swap","volume_in_usd":"1","block_timestamp":"2026-12-01T11:00:00Z"}}]}`))
		default:
			http.NotFound(w, r)
		}
	})
	k := c.For("birth")
	ti, _, err := k.TokenInfo(context.Background(), "MINT1")
	if err != nil {
		t.Fatal(err)
	}
	if ti.MintAuthority != nil || ti.FreezeAuthority == nil || !ti.AuthorityKnown {
		t.Errorf("authorities: %+v", ti)
	}
	if ti.Top10Pct == nil || *ti.Top10Pct != 42.5 || ti.DevPct == nil || *ti.DevPct != 3.2 || ti.CoinGeckoID != "" {
		t.Errorf("info: %+v", ti)
	}
	tr, _, err := k.Trades(context.Background(), "P1")
	if err != nil || len(tr) != 2 || tr[0].TxHash != "T1" || tr[0].Kind != "buy" || *tr[0].USD != 25.5 {
		t.Errorf("trades (oldest first): %+v %v", tr, err)
	}
	ev, _, err := k.LiquidityEvents(context.Background(), "P1")
	if err != nil || len(ev) != 2 || ev[0].Kind != "remove" || ev[0].USD != 4000 || ev[1].Kind != "add" {
		t.Errorf("events: %+v %v", ev, err)
	}
}
