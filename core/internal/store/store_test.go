package store_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/half-life/core/internal/store"
	"github.com/mide-clp/half-life/core/internal/testdb"
)

func TestDumpMasksWalletsAndRoundTrips(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	born := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	if _, err := db.Exec(ctx, `insert into launches (id, base_mint, launchpad_id, first_pool, current_pool, born_at, slot_start) values (1, 'MINT', 'pump-fun', 'POOL', 'POOL', $1, $1)`, born); err != nil {
		t.Fatal(err)
	}
	const wallet, sig = "RealWa11etAddress1111111111111111111111111", "RealTxSignature111111111111111111111"
	for i, w := range []string{wallet, wallet, "OtherWallet22222222222222222222222222222222"} {
		if _, err := db.Exec(ctx, `insert into early_buys (launch_id, wallet, tx_signature, usd, at) values (1, $1, $2, 10, $3)`,
			w, sig+string(rune('a'+i)), born.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	m, err := store.Dump(ctx, db, dir, store.Manifest{Kind: "recorded", RecordedOn: "2026-12-02", AsOf: born.Add(time.Hour)}, "salt-for-test")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := store.ReadRows(dir, "early_buys")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rows), "RealWa11et") || strings.Contains(string(rows), "RealTxSignature") || strings.Contains(string(rows), "OtherWallet") {
		t.Fatalf("a wallet or its transaction shipped: %s", rows)
	}
	if m.Rows["early_buys"] != 3 {
		t.Errorf("rows = %d", m.Rows["early_buys"])
	}
	// the same wallet keeps one pseudonym, so buyer counts survive
	if _, err := store.Load(ctx, db, dir); err != nil {
		t.Fatal(err)
	}
	var distinct int
	if err := db.QueryRow(ctx, `select count(distinct wallet) from early_buys`).Scan(&distinct); err != nil || distinct != 2 {
		t.Errorf("distinct wallets after load = %d (%v), want 2", distinct, err)
	}
	m2, err := store.ReadManifest(dir)
	if err != nil || m2.SetHash() != m.SetHash() {
		t.Errorf("manifest re-read: %v", err)
	}
}
