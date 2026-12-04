package daybook_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/longtail-platform/go/wallet/hotkey"

	"github.com/mide-clp/half-life/core/internal/daybook"
	"github.com/mide-clp/half-life/core/internal/proof"
	"github.com/mide-clp/half-life/core/internal/testdb"
)

func member(t *testing.T, db *pgxpool.Pool, at time.Time, list, side string, rank int, m string) {
	t.Helper()
	ctx := context.Background()
	var id int64
	if err := db.QueryRow(ctx, `insert into list_snapshots (list, params, fetched_at, status) values ($1, '', $2, 200) returning id`, list, at).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `insert into list_members (snapshot_id, list, side, rank, fetched_at, kind, member) values ($1, $2, $3, $4, $5, 'pool', $6)`,
		id, list, side, rank, at, m); err != nil {
		t.Fatal(err)
	}
}

// Each finished UTC day with members gets one record whose hash is the
// SHA-256 of its file; today waits; a day is never made twice; members are
// in a fixed order whatever order they were saved in.
func TestMake(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	d1 := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	member(t, db, d1.Add(23*time.Hour+50*time.Minute), "trending_pools", "", 2, "PoolB")
	member(t, db, d1.Add(10*time.Hour+9*time.Minute), "trending_pools", "", 1, "PoolA")
	member(t, db, d1.Add(10*time.Hour+9*time.Minute), "top_gainers_losers", "losers", 1, "down1")
	member(t, db, d1.Add(24*time.Hour+5*time.Second), "trending_pools", "", 1, "PoolC") // the next day
	dir := t.TempDir()
	now := d1.Add(24*time.Hour + 5*time.Minute)
	made, err := daybook.Make(ctx, db, dir, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(made) != 1 || !made[0].Day.Equal(d1) {
		t.Fatalf("made %v, want only 4 December", made)
	}
	body, err := os.ReadFile(filepath.Join(dir, "lists-2026-12-04.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	want := "half-life lists v1 2026-12-04\n" +
		"2026-12-04T10:09:00Z\ttop_gainers_losers\tlosers\t1\tdown1\n" +
		"2026-12-04T10:09:00Z\ttrending_pools\t\t1\tPoolA\n" +
		"2026-12-04T23:50:00Z\ttrending_pools\t\t2\tPoolB\n"
	if string(body) != want {
		t.Errorf("file:\n%s\nwant:\n%s", body, want)
	}
	sum := sha256.Sum256(body)
	var sha, status string
	var items int
	if err := db.QueryRow(ctx, `select sha256, items, memo_status from day_records where kind = 'lists' and day = $1`, d1).Scan(&sha, &items, &status); err != nil {
		t.Fatal(err)
	}
	if sha != hex.EncodeToString(sum[:]) || items != 3 || status != "unsigned" {
		t.Errorf("record: %s %d %s", sha, items, status)
	}
	if made, _ := daybook.Make(ctx, db, dir, now.Add(time.Hour)); len(made) != 0 {
		t.Errorf("made again: %v", made)
	}
	if m := daybook.Memo(daybook.Lists, d1, sha); m != "half-life:v1:lists:2026-12-04:"+sha || len(m) > 200 {
		t.Errorf("memo %q", m)
	}
	days, err := daybook.Unanchored(ctx, db)
	if err != nil || len(days) != 1 {
		t.Fatalf("unanchored %v %v", days, err)
	}
}

// A record that failed before signing, or was claimed and never signed,
// may be sent again; nothing is asked of Solana for it.
func TestSettleWithoutSignature(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	d1 := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	for _, st := range []string{"failed", "sending"} {
		if _, err := db.Exec(ctx, `insert into day_records (kind, day, sha256, items, file, made_at, memo_status) values ('lists', $1, 'x', 0, 'f', now(), $2)
			on conflict (kind, day) do update set memo_status = $2`, d1, st); err != nil {
			t.Fatal(err)
		}
		got, err := daybook.Settle(ctx, db, nil, daybook.Lists, d1)
		if err != nil || got != "unsigned" {
			t.Errorf("%s settled to %s %v", st, got, err)
		}
	}
}

// TestAnchorOnLocalValidator sends one day's memo on a local validator
// with a key made in memory, reads it back, and finds it is never sent
// twice. Set HALFLIFE_TEST_SOLANA_RPC (make drill starts the validator).
func TestAnchorOnLocalValidator(t *testing.T) {
	url := os.Getenv("HALFLIFE_TEST_SOLANA_RPC")
	if url == "" {
		t.Skip("HALFLIFE_TEST_SOLANA_RPC is not set; run make drill")
	}
	ctx := context.Background()
	rpc := wallet.NewClient(url, nil)
	var genesis string
	if err := rpc.Call(ctx, "getGenesisHash", []any{}, &genesis); err != nil {
		t.Fatal(err)
	}
	if c, err := proof.ClusterOf(genesis, url); err != nil || c != proof.Localnet {
		t.Fatalf("this test runs on a local validator only: %s %v", c, err)
	}
	key, err := hotkey.NewEphemeral()
	if err != nil {
		t.Fatal(err)
	}
	var sig string
	if err := rpc.Call(ctx, "requestAirdrop", []any{key.PublicKey().String(), 10_000_000}, &sig); err != nil {
		t.Fatal(err)
	}
	for i := 0; ; i++ {
		if b, err := rpc.GetBalance(ctx, key.PublicKey()); err == nil && b > 0 {
			break
		}
		if i > 30 {
			t.Fatal("the airdrop did not arrive")
		}
		time.Sleep(time.Second)
	}
	db := testdb.Open(t)
	d1 := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	member(t, db, d1.Add(time.Hour), "new_pools", "", 1, "PoolA")
	if _, err := daybook.Make(ctx, db, t.TempDir(), d1.Add(25*time.Hour)); err != nil {
		t.Fatal(err)
	}
	pub := &proof.Publisher{RPC: rpc, Signer: key, Poll: 500 * time.Millisecond}
	s1, err := daybook.Anchor(ctx, db, pub, daybook.Lists, d1)
	if err != nil {
		t.Fatal(err)
	}
	r, err := proof.ReadMemo(ctx, rpc, s1)
	if err != nil || !strings.HasPrefix(r.Memo, "half-life:v1:lists:2026-12-04:") || r.Signer != key.PublicKey().String() {
		t.Fatalf("memo read back: %+v %v", r, err)
	}
	s2, err := daybook.Anchor(ctx, db, pub, daybook.Lists, d1)
	if err != nil || s2 != s1 {
		t.Errorf("sent twice: %s %s %v", s1, s2, err)
	}
}
