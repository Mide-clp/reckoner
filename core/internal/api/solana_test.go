package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/mide-clp/half-life/core/internal/testdb"
)

// Hand-worked: Bitcoin 100 on 5 Dec and 110 on 7 Dec. Group "a" has 10
// Solana pools from 1.00 to 1.21 (+21%, against Bitcoin 1.21/1.10 - 1 =
// +10%) and one Ethereum pool, which never counts. Group "b" has 3 Solana
// pools: too few for a number. Trading: 2 a pool then 3 a pool, 1.5 times.
func TestSolanaView(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	exec := func(q string, a ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, a...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into coin_days (coin_id, day, price_usd, source) values ('bitcoin', '2026-12-05', 100, 't'), ('bitcoin', '2026-12-07', 110, 't')`)
	for _, day := range []string{"2026-12-05", "2026-12-07"} {
		exec(`insert into onchain_categories (day, category_id, name, page, volume_24h) values ($1, 'a', 'A', 1, 900), ($1, 'b', 'B', 1, 800)`, day)
		price, vol := 1.0, 2.0
		if day == "2026-12-07" {
			price, vol = 1.21, 3
		}
		for i := 1; i <= 10; i++ {
			exec(`insert into onchain_category_pools (day, category_id, rank, pool, name, price_usd, volume_24h, network) values ($1, 'a', $2, $3, $3, $4, $5, 'solana')`, day, i, fmt.Sprintf("A%d", i), price, vol)
		}
		exec(`insert into onchain_category_pools (day, category_id, rank, pool, price_usd, volume_24h, network) values ($1, 'a', 11, 'E1', 9, 9, 'eth')`, day)
		for i := 1; i <= 3; i++ {
			exec(`insert into onchain_category_pools (day, category_id, rank, pool, price_usd, network) values ($1, 'b', $2, $3, 1, 'solana')`, day, i, fmt.Sprintf("B%d", i))
		}
	}
	s := &Server{DB: db}
	rec := httptest.NewRecorder()
	s.solanaView(rec, httptest.NewRequest("GET", "/api/narratives/solana", nil))
	var out struct {
		Early   bool          `json:"early"`
		Total   int           `json:"total"`
		Beating int           `json:"beating"`
		Groups  []solanaGroup `json:"groups"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(rec.Body.String())
	}
	if !out.Early || out.Total != 2 || out.Beating != 1 || len(out.Groups) != 2 {
		t.Fatalf("%s", rec.Body.String())
	}
	a, b := out.Groups[0], out.Groups[1]
	if a.ID != "a" || a.Pools != 10 || a.Counted != 10 || a.Change == nil || !near(*a.Change, 0.1) || a.Volume == nil || !near(*a.Volume, 1.5) || a.Stage != "too_early" {
		t.Errorf("a: %+v", a)
	}
	if b.ID != "b" || b.Change != nil || b.Pools != 3 || b.Top != nil {
		t.Errorf("b: %+v", b)
	}
}

func near(a, b float64) bool { d := a - b; return d < 1e-9 && d > -1e-9 }
