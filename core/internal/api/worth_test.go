package api

import (
	"context"
	"testing"

	"github.com/mide-clp/half-life/core/internal/testdb"
)

// A token's worth counts from a pool with $10,000 or more, and only up to
// 1,000 times that pool's money, from a pool with 50 buyers that day: of
// four pump.fun tokens over $14 million, only the first is counted.
func TestWorthCounts(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	if _, err := db.Exec(ctx, `insert into panel_pools (day, pool, base_mint, dex, name, read_at, page, reserve_usd, fdv_usd, buyers_24h) values
		('2026-12-07', 'P1', 'AAApump', 'pumpswap', 'A / SOL', now(), 1, 50000, 20000000, 60),
		('2026-12-07', 'P2', 'BBBpump', 'pumpswap', 'B / SOL', now(), 1, 30000, 200000000000000, 60),
		('2026-12-07', 'P3', 'CCCpump', 'pumpswap', 'C / SOL', now(), 1, 5000, 20000000, 60),
		('2026-12-07', 'P4', 'DDDpump', 'pumpswap', 'D / SOL', now(), 1, 50000, 20000000, 3)`); err != nil {
		t.Fatal(err)
	}
	big, err := (&Server{DB: db}).padBig(ctx)
	if err != nil || big["pump-fun"] != 1 {
		t.Errorf("pump.fun tokens worth $14 million or more: %d, want 1 (%v)", big["pump-fun"], err)
	}
}
