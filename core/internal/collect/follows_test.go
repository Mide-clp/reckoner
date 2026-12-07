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

// A followed wallet's read keeps its buys only (never a receipt of SOL or a
// dollar token); a wallet whose owner asked not to be collected is never
// read; a wallet that is not answered waits its turn like the others.
func TestFollowedBuys(t *testing.T) {
	db := testdb.Open(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"no"}`, http.StatusBadGateway)
	}))
	t.Cleanup(srv.Close)
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	d := &Deps{DB: db, CG: cg.NewTest(srv.URL), Now: func() time.Time { return now }}
	d.Wire()
	ctx := context.Background()
	if err := d.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`insert into following (wallet, kind, target, created_at) values ('r1', 'wallet', 'W1', now()), ('r2', 'wallet', 'W1', now()), ('r1', 'wallet', 'W2', now())`,
		`insert into do_not_collect (wallet, at) values ('W2', now())`,
	} {
		if _, err := db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.FollowedBuys(ctx); err == nil {
		t.Error("an unanswered read is not reported")
	}
	if n := count(t, d, `select count(*) from followed_reads where wallet = 'W1'`); n != 1 {
		t.Error("the unanswered wallet is not marked read")
	}
	if n := count(t, d, `select count(*) from followed_reads where wallet = 'W2'`); n != 0 {
		t.Error("a wallet that asked not to be collected was read")
	}
	usd := 12.5
	if err := d.keepBuys(ctx, "W1", []cg.WalletTrade{
		{Got: "MA", Pool: "PA", USD: &usd, At: now.Add(-time.Hour)},
		{Got: cg.WrappedSOL, Pool: "PA", At: now.Add(-30 * time.Minute)},
		{Got: "MA", Pool: "PA", USD: &usd, At: now.Add(-time.Hour)},
	}, now); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `select count(*) from followed_buys where wallet = 'W1'`); n != 1 {
		t.Errorf("%d buys kept, want 1", n)
	}
}
