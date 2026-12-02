package editions_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/longtail-platform/go/wallet/hotkey"

	"github.com/mide-clp/half-life/core/internal/editions"
	"github.com/mide-clp/half-life/core/internal/proof"
	"github.com/mide-clp/half-life/core/internal/replay"
	"github.com/mide-clp/half-life/core/internal/testdb"
)

// TestAnchorOnLocalValidator freezes the editions of the synthetic set and
// anchors one on a local test validator with a key made in memory, the
// path a mainnet proof run takes. Set HALFLIFE_TEST_SOLANA_RPC (make drill
// starts the validator on 127.0.0.1:5892).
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
	set, err := replay.Find("../../../fixtures")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := replay.Ensure(ctx, db, set); err != nil {
		t.Fatal(err)
	}
	if _, err := editions.Backlog(ctx, db, set.Manifest.AsOf, set.Manifest.Kind, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	pub := &proof.Publisher{RPC: rpc, Signer: key, Poll: 500 * time.Millisecond}
	if err := editions.Anchor(ctx, db, pub, 1); err != nil {
		t.Fatal(err)
	}
	if err := editions.Anchor(ctx, db, pub, 1); err != editions.ErrAnchored {
		t.Errorf("a second anchor must be refused, got %v", err)
	}
	var status, sha, publisher string
	var memoSig *string
	var slot *int64
	if err := db.QueryRow(ctx, `select memo_status, dataset_sha256, publisher, memo_signature, memo_slot from editions where id = 1`).
		Scan(&status, &sha, &publisher, &memoSig, &slot); err != nil {
		t.Fatal(err)
	}
	if status != "confirmed" || memoSig == nil || slot == nil || publisher != key.PublicKey().String() {
		t.Fatalf("edition 1: %s %v %v %s", status, memoSig, slot, publisher)
	}
	r, err := proof.ReadMemo(ctx, rpc, *memoSig)
	if err != nil {
		t.Fatal(err)
	}
	if err := proof.Check(r, editions.Memo(1, sha), publisher); err != nil {
		t.Error(err)
	}
	ids, _ := editions.Unanchored(ctx, db)
	for _, id := range ids {
		if id == 1 {
			t.Error("edition 1 is still listed as unanchored")
		}
	}
}
