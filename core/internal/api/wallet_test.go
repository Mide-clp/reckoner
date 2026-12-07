package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/testdb"
)

// Hand-worked, 5 Dec: pool token A first on Trending on Solana at 10:00
// (price 1, pool money $50,000; 24 hours on 0.80 and $40,000: -20%, not
// gone) and on Newly launched at 12:00. Coin B (mint MB) first on Biggest
// gainers at 10:30 (price 2; 24 hours on 3: +50%; a coin has no pool, so
// gone is not known). The wallet bought A at 11:00 and 13:00 (one
// appearance, counted once), B at 09:00 (before it appeared), C (on no
// list), A again on 6 Dec (on no list that day), and sold once. Average:
// (-20% + 50%) / 2 = +15%.
func TestListedBuys(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	exec := func(q string, a ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, a...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into coin_platforms (day, coin_id, solana_mint) values ('2026-12-05', 'coin-b', 'MB')`)
	exec(`insert into list_appearances (id, list, side, day, kind, member, base_mint, first_seen_at, first_rank, price_usd, reserve_usd) values
		(1, 'trending_pools', '', '2026-12-05', 'pool', 'PA', 'MA', '2026-12-05 10:00Z', 3, 1, 50000),
		(2, 'new_pools', '', '2026-12-05', 'pool', 'PA', 'MA', '2026-12-05 12:00Z', 9, 1.1, 50000),
		(3, 'top_gainers_losers', 'gainers', '2026-12-05', 'coin', 'coin-b', null, '2026-12-05 10:30Z', 4, 2, null)`)
	exec(`insert into followups (appearance_id, horizon, due_at, status, price_usd, reserve_usd) values
		(1, '24h', '2026-12-06 10:00Z', 'ok', 0.8, 40000), (3, '24h', '2026-12-06 10:30Z', 'ok', 3, null)`)
	sol := func(v float64) *float64 { return &v }
	at := func(s string) time.Time { x, _ := time.Parse(time.RFC3339, s); return x }
	trades := []cg.WalletTrade{
		{Got: "MA", Gave: cg.WrappedSOL, GaveAmt: sol(1.5), At: at("2026-12-05T11:00:00Z")},
		{Got: "MA", Gave: cg.WrappedSOL, GaveAmt: sol(0.5), At: at("2026-12-05T13:00:00Z")},
		{Got: "MB", Gave: "USDC", GaveAmt: sol(20), At: at("2026-12-05T09:00:00Z")},
		{Got: "MC", Gave: cg.WrappedSOL, At: at("2026-12-05T09:30:00Z")},
		{Got: "MA", Gave: cg.WrappedSOL, At: at("2026-12-06T09:30:00Z")},
		{Got: cg.WrappedSOL, Gave: "MA", At: at("2026-12-05T14:00:00Z")},
	}
	s := &Server{DB: db, Hooks: Hooks{Trades: func(context.Context, string, string) ([]cg.WalletTrade, time.Time, error) {
		return trades, time.Now(), nil
	}}}
	req := httptest.NewRequest("GET", "/api/wallet/x/listed-buys", nil)
	req.SetPathValue("w", "11111111111111111111111111111111")
	rec := httptest.NewRecorder()
	s.listedBuys(rec, req)
	var out struct {
		Trades, Buys, Tokens, OtherBuys, WithChange, Gone, GoneOf int
		Mean                                                      float64 `json:"mean_24h"`
		Listed                                                    []listedBuy
		From                                                      string `json:"lists_from"`
		Others                                                    []otherBuy
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(rec.Body.String())
	}
	var raw map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &raw)
	out.OtherBuys, out.WithChange, out.GoneOf = int(raw["other_buys"].(float64)), int(raw["with_change"].(float64)), int(raw["gone_of"].(float64))
	if out.Trades != 6 || out.Buys != 5 || out.Tokens != 2 || out.OtherBuys != 2 || out.WithChange != 2 || !near(out.Mean, 0.15) || out.Gone != 0 || out.GoneOf != 1 || out.From != "2026-12-05" || len(out.Listed) != 3 || len(out.Others) < 1 || out.Others[0].Buys < 1 {
		t.Fatalf("%s", rec.Body.String())
	}
	a, a1, b := out.Listed[0], out.Listed[1], out.Listed[2] // latest buy first
	if a.Mint != "MA" || a.List != "trending_pools" || a.Lists != 2 || !a.Before || a.PaidSOL == nil || *a.PaidSOL != 0.5 || a.Change24h == nil || !near(*a.Change24h, -0.2) || a.Gone == nil || *a.Gone || a.Rank != 3 {
		t.Errorf("a: %+v", a)
	}
	if a1.PaidSOL == nil || *a1.PaidSOL != 1.5 {
		t.Errorf("a1: %+v", a1)
	}
	if b.Mint != "MB" || b.List != "gainers" || b.Before || b.PaidSOL != nil || b.Change24h == nil || !near(*b.Change24h, 0.5) || b.Gone != nil {
		t.Errorf("b: %+v", b)
	}
	req.SetPathValue("w", "not-a-wallet")
	rec = httptest.NewRecorder()
	s.listedBuys(rec, req)
	if rec.Code != 400 {
		t.Errorf("bad address: %d", rec.Code)
	}
}

// Hand-worked: two narratives, X (coins a, b) and Y (coin b). The wallet
// holds a ($10, by its own coin id), b ($5, through its Solana mint MB),
// c (a coin in no narrative) and a token CoinGecko has no coin for.
func TestWalletNarratives(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	exec := func(q string, a ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, a...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into narrative_calls (id, category_id, name, day, made_at, stage, current, measures) values
		(1, 'x', 'X', '2026-12-05', now(), 'emerging', 'emerging', '{}'), (2, 'y', 'Y', '2026-12-04', now(), 'emerging', 'emerging', '{}')`)
	exec(`insert into narrative_call_members (call_id, rank, coin_id) values (1, 1, 'a'), (1, 2, 'b'), (2, 1, 'b')`)
	exec(`insert into coin_platforms (day, coin_id, solana_mint) values ('2026-12-05', 'b', 'MB')`)
	v := func(x float64) *float64 { return &x }
	exec(`insert into category_snapshots (day, category_id, name, taken_at) values ('2026-12-05', 'memes', 'Meme', now())`)
	exec(`insert into category_members (day, category_id, rank, coin_id, fetched_at) values ('2026-12-05', 'memes', 1, 'c', now())`)
	exec(`insert into launchpads (id, name, dex_ids, category_ids, separable, note) values ('pad', 'Pad', '{}', '{}', true, '')`)
	exec(`insert into launches (id, base_mint, launchpad_id, first_pool, current_pool, born_at, slot_start, source, name, symbol, first_seen_at)
		values (1, 'MZ', 'pad', 'P', 'P', now(), now(), 'test', 'Z', 'Z', now())`)
	exec(`insert into observations (launch_id, age, due_at, observed_at, pool_address, reserve_usd, graduated, status) values
		(1, '1h', now(), now() - interval '2 hours', 'P', 9000, false, 'ok'), (1, '24h', now(), now(), 'P', 800, false, 'ok')`)
	hs := []cg.Holding{{Symbol: "SOL", ValueUSD: v(50), CoinID: "solana", Native: true}, {Mint: "MA", Symbol: "A", ValueUSD: v(10), CoinID: "a"}, {Mint: "MB", Symbol: "B", ValueUSD: v(5)}, {Mint: "MC", CoinID: "c"}, {Mint: "MZ", ValueUSD: v(0.2)}, {Mint: "MY", ValueUSD: v(3), PoolUSD: v(6000)}}
	s := &Server{DB: db, Hooks: Hooks{Holdings: func(context.Context, string, string) ([]cg.Holding, int, time.Time, error) {
		return hs, len(hs), time.Now(), nil
	}}}
	req := httptest.NewRequest("GET", "/api/wallet/x/narratives", nil)
	req.SetPathValue("w", "11111111111111111111111111111111")
	rec := httptest.NewRecorder()
	s.walletNarratives(rec, req)
	var out struct {
		Tokens, Coins int
		In            int `json:"coins_in"`
		Out           int `json:"coins_out"`
		Not           int `json:"not_coins"`
		Held          []heldNarrative
		Holdings      []holding
		Worth         float64 `json:"worth_usd"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(rec.Body.String())
	}
	if out.Tokens != 6 || out.Coins != 4 || out.In != 2 || out.Out != 2 || out.Not != 2 || len(out.Held) != 2 || out.Worth != 68.2 {
		t.Fatalf("%s", rec.Body.String())
	}
	x, y := out.Held[0], out.Held[1] // newest named first
	if x.CallID != 1 || len(x.Coins) != 2 || x.Worth == nil || *x.Worth != 15 || y.CallID != 2 || len(y.Coins) != 1 || y.Coins[0].Coin != "b" || *y.Worth != 5 {
		t.Errorf("%s", rec.Body.String())
	}
	// the whole holding, largest first, each in its group; a token with no worth last
	if len(out.Holdings) != 6 {
		t.Fatalf("%s", rec.Body.String())
	}
	h := out.Holdings
	if !h[0].Native || h[0].Coin != "solana" || h[0].Group != "listed" || h[1].Coin != "a" || h[1].Group != "named" || h[2].Group != "named" || len(h[2].Calls) != 2 ||
		h[3].Mint != "MY" || h[3].Group != "unlisted" || h[3].Pad != nil || h[3].Trading == nil || !*h[3].Trading || h[3].Checked != nil || h[4].Mint != "MZ" || h[4].Pad == nil || h[4].Pad.Name != "Pad" ||
		h[4].PoolUSD == nil || *h[4].PoolUSD != 800 || h[4].Trading == nil || *h[4].Trading || h[5].Coin != "c" || len(h[5].Groups) != 1 || h[5].Groups[0] != "Meme" {
		t.Errorf("%s", rec.Body.String())
	}
}
