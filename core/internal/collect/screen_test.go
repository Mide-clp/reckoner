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

func markets(n int, prefix string) string {
	var rows []string
	for i := 1; i <= n; i++ {
		rows = append(rows, fmt.Sprintf(`{"id":"%s%d","symbol":"x","name":"X","current_price":%d,"market_cap":%d,"total_volume":5,"price_change_percentage_7d_in_currency":1.5}`, prefix, i, i, 1000-i))
	}
	return "[" + strings.Join(rows, ",") + "]"
}

// The screen skips stablecoins and categories under 8 members and keeps the
// rest in market value order; members are frozen once a day; history is
// read once per coin, midnight points only, Bitcoin and the market first.
func TestMembersAndHistory(t *testing.T) {
	db := testdb.Open(t)
	calls := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/api/v3")
		q := r.URL.Query()
		calls[p+"?"+q.Get("category")+q.Get("ids")]++
		switch {
		case p == "/coins/markets" && q.Get("ids") == "bitcoin":
			_, _ = w.Write([]byte(markets(1, "bitcoin")[0:0] + `[{"id":"bitcoin","current_price":90000,"market_cap":1}]`))
		case p == "/coins/markets" && q.Get("category") == "still":
			_, _ = w.Write([]byte(strings.ReplaceAll(markets(25, "v"), `"price_change_percentage_7d_in_currency":1.5`, `"price_change_percentage_30d_in_currency":1`)))
		case p == "/coins/markets" && q.Get("category") == "small":
			_, _ = w.Write([]byte(markets(3, "s")))
		case p == "/coins/markets":
			_, _ = w.Write([]byte(markets(25, q.Get("category")+"-")))
		case p == "/global/market_cap_chart":
			_, _ = w.Write([]byte(`{"market_cap_chart":{"market_cap":[[1764806400000,3e12],[1764892800000,3.1e12]],"volume":[[1764806400000,1e11]]}}`))
		case strings.HasSuffix(p, "/market_chart"):
			if q.Get("days") != "max" {
				t.Errorf("history without days=max: %s", r.URL)
			}
			_, _ = w.Write([]byte(`{"prices":[[1764806400000,2],[1764892800000,3],[1764900000000,4]],"market_caps":[[1764806400000,20]],"total_volumes":[[1764806400000,7]]}`))
		default:
			t.Errorf("unexpected call %s", r.URL)
		}
	}))
	t.Cleanup(srv.Close)
	now := time.Date(2026, 12, 5, 0, 30, 0, 0, time.UTC)
	day := now.Truncate(24 * time.Hour)
	d := &Deps{DB: db, CG: cg.NewTest(srv.URL), Now: func() time.Time { return now }}
	d.Wire()
	ctx := context.Background()
	if err := d.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{"usd-stablecoin", "big", "still", "small", "mid"} {
		if _, err := db.Exec(ctx, `insert into category_totals (day, category_id, name, market_cap) values ($1, $2, $2, $3)`, day, id, 1000-i); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Members(ctx); err != nil {
		t.Fatal(err)
	}
	if calls["/coins/markets?usd-stablecoin"] != 0 {
		t.Error("a stablecoin category was read")
	}
	if n := count(t, d, `select count(*) from narrative_screen where (category_id = 'big' and rank = 1 and members = 25) or (category_id = 'mid' and rank = 2)`); n != 2 {
		t.Errorf("screen rows %d", n)
	}
	if n := count(t, d, `select count(*) from narrative_screen_skips where category_id in ('small', 'usd-stablecoin')`); n != 2 {
		t.Errorf("skips %d", n)
	}
	// the coins no narrative counts: every left-out group read once, the day marked complete
	if n := count(t, d, `select count(*) from coins_left_out where day = '2026-12-05' and coin_id = 'stablecoins-3' and reason = 'in CoinGecko''s stablecoins group'`); n != 1 {
		t.Error("a stablecoin is not left out")
	}
	// from the wrapped, bridged and staking groups only coins that say so (the fixture's are all named X)
	if n := count(t, d, `select count(*) from coins_left_out where day = '2026-12-05' and reason like '%liquid-staked-eth%' and coin_id not like '%stak%'`); n != 0 {
		t.Error("a coin that does not say it is staked was left out")
	}
	if n := count(t, d, fmt.Sprintf(`select count(*) from coins_left_out_days where day = '2026-12-05' and groups = %d`, len(LeftOutGroups))); n != 1 || calls["/coins/markets?stablecoins"] != 1 {
		t.Errorf("left-out day not marked, or stablecoins read %d times", calls["/coins/markets?stablecoins"])
	}
	// a group whose coins sit still is left out whatever its name
	if n := count(t, d, `select count(*) from narrative_screen_skips where category_id = 'still' and reason like '25 of its 25 coins moved less than 5%'`); n != 1 {
		t.Error("a group of still coins was screened")
	}
	if n := count(t, d, `select count(*) from category_members where day = '2026-12-05' and category_id = 'big' and rank = 1 and coin_id = 'big-1' and change_7d = 1.5`); n != 1 {
		t.Error("member row")
	}
	before := len(calls)
	now = now.Add(30 * time.Minute)
	if err := d.Members(ctx); err != nil {
		t.Fatal(err)
	}
	if len(calls) != before || calls["/coins/markets?big"] != 1 || calls["/coins/markets?bitcoin"] != 1 {
		t.Errorf("read again the same day: %v", calls)
	}
	now = now.Add(24 * time.Hour)
	if err := d.Members(ctx); err != nil {
		t.Fatal(err)
	}
	if calls["/coins/markets?big"] != 2 || calls["/coins/markets?small"] != 1 {
		t.Errorf("next day: %v", calls)
	}
	if err := d.History(ctx); err != nil {
		t.Fatal(err)
	}
	// 2 + 25 + 25 members (next day's are the same ids)
	if n := count(t, d, `select count(*) from coin_history_reads where status = 200`); n != 52 {
		t.Errorf("%d history reads", n)
	}
	if n := count(t, d, `select count(*) from coin_days where coin_id = 'big-3' and source = 'history'`); n != 2 {
		t.Errorf("midnight points kept: %d", n)
	}
	if n := count(t, d, `select count(*) from coin_days where coin_id = '_global' and day = '2025-12-04' and market_cap = 3e12 and volume = 1e11`); n != 1 {
		t.Error("global history")
	}
	if err := d.History(ctx); err != nil {
		t.Fatal(err)
	}
	if calls["/coins/big-3/market_chart?"] != 1 {
		t.Errorf("history read twice: %d", calls["/coins/big-3/market_chart?"])
	}
}

// Dollar tokens and tokenized assets stay out; protocols that serve them stay in.
func TestScreenSkip(t *testing.T) {
	for id, skip := range map[string]bool{"yield-bearing-tokens": true, "real-world-assets-rwa": true, "usd-stablecoin": true, "rwa-protocol": false, "meme-token": false} {
		if (screenSkip(id) != "") != skip {
			t.Errorf("%s: skip %v", id, !skip)
		}
	}
}

func TestLeftOutCoin(t *testing.T) {
	if LeftOutGroups[leftOutAlways] != "wrapped-tokens" {
		t.Fatalf("the groups left out whole end at %s", LeftOutGroups[leftOutAlways-1])
	}
	for _, c := range []struct {
		g        int
		id, name string
		out      bool
	}{
		{0, "dai", "Dai", true}, {4, "index-coop-defi", "DeFi Pulse Index", true}, {leftOutAlways - 1, "tokenized-bank", "A Bank Token", true},
		{leftOutAlways, "weth", "WETH", true}, {leftOutAlways + 1, "l2-standard-bridged-weth-base", "L2 Standard Bridged WETH (Base)", true},
		{leftOutAlways + 2, "staked-ether", "Lido Staked Ether", true}, {leftOutAlways, "coinbase-wrapped-btc", "Coinbase Wrapped BTC", true},
		{leftOutAlways + 1, "spx6900", "SPX6900", false}, {leftOutAlways + 2, "lista", "Lista DAO", false}, {leftOutAlways + 2, "jito-governance-token", "Jito", false},
	} {
		if LeftOutCoin(c.g, c.id, c.name) != c.out {
			t.Errorf("%s: left out %v", c.id, !c.out)
		}
	}
}
