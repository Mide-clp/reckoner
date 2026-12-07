package collect

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/testdb"
)

// The day's panel waits for 00:45 UTC, reads pages in order until a short
// page, goes on from the last saved page after a stop, and never reads a
// page twice in a day.
func TestPanel(t *testing.T) {
	db := testdb.Open(t)
	asked := map[int]int{}
	fail := 0
	const full = 3 // pages 1 to 3 hold 20 pools, page 4 holds 5
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/onchain/pools/megafilter" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		if q.Get("reserve_in_usd_min") != strconv.Itoa(PanelFloor) || q.Get("sort") != "reserve_in_usd_desc" || q.Get("networks") != "solana" {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		p, _ := strconv.Atoi(q.Get("page"))
		asked[p]++
		if p == fail {
			http.Error(w, "refused", http.StatusForbidden)
			return
		}
		n := 20
		if p > full {
			n = 5
		}
		var rows []string
		for i := 0; i < n; i++ {
			rows = append(rows, fmt.Sprintf(`{"attributes":{"address":"P%d_%d","name":"X / SOL","pool_created_at":"2026-11-01T00:00:00Z","reserve_in_usd":"30000","volume_usd":{"h24":"100"},"price_change_percentage":{"h24":"-3.5"},"transactions":{"h24":{"buys":1,"sells":2,"buyers":3,"sellers":4}}},"relationships":{"base_token":{"data":{"id":"solana_M%d_%d"}},"dex":{"data":{"id":"pumpswap"}}}}`, p, i, p, i))
		}
		_, _ = w.Write([]byte(`{"data":[` + strings.Join(rows, ",") + `]}`))
	}))
	t.Cleanup(srv.Close)
	now := time.Date(2026, 12, 5, 0, 30, 0, 0, time.UTC)
	d := &Deps{DB: db, CG: cg.NewTest(srv.URL), Now: func() time.Time { return now }}
	d.Wire()
	ctx := context.Background()
	if err := d.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	if err := d.Panel(ctx); err != nil || len(asked) != 0 {
		t.Fatalf("before 00:45: %v, %v", err, asked)
	}
	now = now.Add(20 * time.Minute)
	fail = 3
	if err := d.Panel(ctx); err == nil {
		t.Fatal("a failed page should be reported")
	}
	if n := count(t, d, `select pages from panel_runs`); n != 2 {
		t.Fatalf("pages saved after the stop: %d", n)
	}
	fail = 0
	if err := d.Panel(ctx); err != nil {
		t.Fatal(err)
	}
	if asked[1] != 1 || asked[2] != 1 || asked[3] != 2 || asked[4] != 1 || asked[5] != 0 {
		t.Errorf("pages asked: %v", asked)
	}
	if n := count(t, d, `select count(*) from panel_pools`); n != 3*20+5 {
		t.Errorf("pools: %d", n)
	}
	if n := count(t, d, `select count(*) from panel_runs where done and pages = 4`); n != 1 {
		t.Error("the day is done after the short page")
	}
	if n := count(t, d, `select count(*) from panel_pools where pool = 'P1_0' and base_mint = 'M1_0' and dex = 'pumpswap' and reserve_usd = 30000
		and change_24h = -3.5 and buys_24h = 1 and sellers_24h = 4 and created_at is not null`); n != 1 {
		t.Error("pool fields")
	}
	if err := d.Panel(ctx); err != nil || asked[1] != 1 {
		t.Errorf("a done day reads nothing: %v %v", err, asked)
	}
}
