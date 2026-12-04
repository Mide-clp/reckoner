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

// A listed pool gets one comparison pool of similar money and age that was
// on no list that day, picked by its seed; one with no similar pool is
// no_match; one past the hour is missed; the drawn pool's readings are
// taken by the follow-up loop.
func TestDrawControls(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	asked := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/pools/multi/") {
			t.Errorf("unexpected call %s", r.URL)
		}
		asked += r.URL.Path
		_, _ = w.Write([]byte(`{"data":[{"id":"solana_C1","relationships":{"base_token":{"data":{"id":"solana_MC1"}}},"attributes":{"address":"C1","base_token_price_usd":"2","reserve_in_usd":"60000"}},
			{"id":"solana_C2","relationships":{"base_token":{"data":{"id":"solana_MC2"}}},"attributes":{"address":"C2","base_token_price_usd":"3","reserve_in_usd":"70000"}},
			{"id":"solana_C3","relationships":{"base_token":{"data":{"id":"solana_MC3"}}},"attributes":{"address":"C3","base_token_price_usd":"4","reserve_in_usd":"80000"}}]}`))
	}))
	t.Cleanup(srv.Close)
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	d := &Deps{DB: db, CG: cg.NewTest(srv.URL), Now: func() time.Time { return now }}
	d.Wire()
	if err := d.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into panel_runs (day, floor_usd, pages, done, started_at, updated_at) values ('2026-12-04', 25000, 1, true, now(), now())`)
	// the listed pool: $50,000, 10 hours old when seen at 11:50
	seen := now.Add(-10 * time.Minute)
	made := seen.Add(-10 * time.Hour)
	for _, p := range []struct {
		pool    string
		reserve float64
		age     time.Duration
	}{
		{"C1", 60000, 8 * time.Hour}, {"C2", 70000, 12 * time.Hour}, {"C3", 80000, 19 * time.Hour},
		{"Rich", 200000, 10 * time.Hour}, {"Old", 50000, 30 * time.Hour}, {"Listed", 50000, 10 * time.Hour},
	} {
		exec(`insert into panel_pools (day, pool, created_at, read_at, page, reserve_usd) values ('2026-12-04', $1, $2, now(), 1, $3)`,
			p.pool, seen.Add(-p.age), p.reserve)
	}
	var id, small, late int64
	if err := db.QueryRow(ctx, `insert into list_appearances (list, day, kind, member, first_seen_at, first_rank, price_usd, reserve_usd, pool_created_at)
		values ('trending_pools', '2026-12-05', 'pool', 'L1', $1, 1, 1, 50000, $2) returning id`, seen, made).Scan(&id); err != nil {
		t.Fatal(err)
	}
	exec(`insert into list_appearances (list, day, kind, member, first_seen_at, first_rank, reserve_usd, pool_created_at)
		values ('trending_pools', '2026-12-05', 'pool', 'Listed', $1, 2, 50000, $2)`, seen, made)
	if err := db.QueryRow(ctx, `insert into list_appearances (list, day, kind, member, first_seen_at, first_rank, reserve_usd, pool_created_at)
		values ('new_pools', '2026-12-05', 'pool', 'Tiny', $1, 1, 900, $2) returning id`, seen, seen.Add(-5*time.Minute)).Scan(&small); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `insert into list_appearances (list, day, kind, member, first_seen_at, first_rank, reserve_usd, pool_created_at)
		values ('trending_pools', '2026-12-05', 'pool', 'L2', $1, 3, 50000, $2) returning id`, now.Add(-2*time.Hour), made).Scan(&late); err != nil {
		t.Fatal(err)
	}
	if err := d.DrawControls(ctx); err != nil {
		t.Fatal(err)
	}
	// candidates for L1: C1, C2, C3 (Rich has too much money, Old is too old, Listed was on a list)
	want := []string{"C1", "C2", "C3"}[ControlSeed(id, "L1")%3]
	var pool, status string
	var n int
	if err := db.QueryRow(ctx, `select coalesce(pool, ''), status, candidates from controls where appearance_id = $1`, id).Scan(&pool, &status, &n); err != nil {
		t.Fatal(err)
	}
	if pool != want || status != "drawn" || n != 3 {
		t.Errorf("drew %s %s from %d, want %s from 3", pool, status, n, want)
	}
	if count(t, d, `select count(*) from controls where appearance_id = $1 and status = 'no_match' and candidates = 0`, small) != 1 {
		t.Error("tiny pool should find no match")
	}
	if count(t, d, `select count(*) from controls where appearance_id = $1 and status = 'missed'`, late) != 1 {
		t.Error("an appearance past the hour is missed")
	}
	if count(t, d, `select count(*) from control_followups where appearance_id = $1`, id) != 3 {
		t.Error("three readings scheduled")
	}
	// drawn again: nothing changes, no call
	asked = ""
	if err := d.DrawControls(ctx); err != nil || asked != "" {
		t.Errorf("second draw: %v %q", err, asked)
	}
	now = now.Add(61 * time.Minute)
	if err := d.FollowUps(ctx); err != nil {
		t.Fatal(err)
	}
	if count(t, d, `select count(*) from control_followups where appearance_id = $1 and horizon = '1h' and status = 'ok' and price_usd > 0`, id) != 1 {
		t.Error("comparison pool's 1-hour reading")
	}
}
