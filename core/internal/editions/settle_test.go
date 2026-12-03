package editions_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/longtail-platform/go/wallet/hotkey"

	"github.com/mide-clp/half-life/core/internal/editions"
	"github.com/mide-clp/half-life/core/internal/proof"
	"github.com/mide-clp/half-life/core/internal/replay"
	"github.com/mide-clp/half-life/core/internal/testdb"
)

// node is a fake Solana RPC: what it receives lands at once unless drop
// is set, in which case it is accepted and never lands.
type node struct {
	mu     sync.Mutex
	landed map[wallet.Signature]*wallet.Transaction
	sends  int
	drop   bool
	height uint64
}

func (n *node) GetLatestBlockhash(context.Context) (wallet.Hash, uint64, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return wallet.Hash{byte(n.sends + 1)}, n.height + 150, nil
}
func (n *node) GetBlockHeight(context.Context) (uint64, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.height, nil
}
func (n *node) SimulateTransaction(context.Context, []byte, wallet.SimOptions) (*wallet.SimResult, error) {
	return &wallet.SimResult{Err: json.RawMessage("null")}, nil
}
func (n *node) SendTransaction(_ context.Context, raw []byte) (wallet.Signature, error) {
	tx, err := wallet.DecodeTransaction(raw)
	if err != nil {
		return wallet.Signature{}, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.sends++
	if !n.drop {
		n.landed[tx.ID()] = tx
	} else {
		n.height += 1000 // the blockhash expires before it lands
	}
	return tx.ID(), nil
}
func (n *node) GetSignatureStatuses(_ context.Context, sigs []wallet.Signature) ([]*wallet.SignatureStatus, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if _, ok := n.landed[sigs[0]]; !ok {
		return []*wallet.SignatureStatus{nil}, nil
	}
	return []*wallet.SignatureStatus{{Slot: 77, ConfirmationStatus: wallet.Confirmed, Err: json.RawMessage("null")}}, nil
}
func (n *node) GetTransaction(_ context.Context, sig wallet.Signature) (*wallet.TxMeta, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	tx, ok := n.landed[sig]
	if !ok {
		return nil, nil
	}
	bt := time.Date(2026, 12, 7, 0, 31, 0, 0, time.UTC)
	return &wallet.TxMeta{Slot: 77, BlockTime: &bt, Message: &tx.Message, Err: json.RawMessage("null")}, nil
}

// TestSettleNeverSendsTwice covers review finding 6: a memo that was sent
// but not recorded as confirmed (a crash, a timeout) is looked up on
// Solana before anything is sent again. One that landed is recorded as
// confirmed without a second send; one that expired is sent again.
func TestSettleNeverSendsTwice(t *testing.T) {
	ctx := context.Background()
	db := testdb.Open(t)
	set, err := replay.Find("../../../fixtures")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := replay.Ensure(ctx, db, set); err != nil {
		t.Fatal(err)
	}
	ids, err := editions.Backlog(ctx, db, set.Manifest.AsOf, set.Manifest.Kind, t.TempDir())
	if err != nil || len(ids) < 2 {
		t.Fatalf("editions %v: %v", ids, err)
	}
	key, _ := hotkey.NewEphemeral()
	n := &node{landed: map[wallet.Signature]*wallet.Transaction{}, height: 10}
	pub := &proof.Publisher{RPC: n, Signer: key, Poll: time.Millisecond}
	status := func(id int) string {
		var s string
		if err := db.QueryRow(ctx, `select memo_status from editions where id = $1`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	// edition 1: the memo goes out and lands, but the process dies before
	// recording it (status left 'sent' with its signature)
	var sha string
	_ = db.QueryRow(ctx, `select dataset_sha256 from editions where id = 1`).Scan(&sha)
	l, err := pub.Send(ctx, editions.Memo(1, sha), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `update editions set memo_status = 'sent', memo_signature = $1, memo_last_valid = 160 where id = 1`, l.Signature); err != nil {
		t.Fatal(err)
	}
	before := n.sends
	if err := editions.Anchor(ctx, db, pub, 1); err != editions.ErrAnchored {
		t.Errorf("a landed memo: %v, want already anchored", err)
	}
	if n.sends != before || status(1) != "confirmed" {
		t.Errorf("edition 1: %d more sends, status %s; want none and confirmed", n.sends-before, status(1))
	}

	// edition 2: sent but it never lands, and its blockhash expires
	n.drop = true
	if err := editions.Anchor(ctx, db, pub, 2); err == nil {
		t.Fatal("a memo that never landed must not be recorded as sent")
	}
	if s := status(2); s != "sent" {
		t.Fatalf("edition 2 after a lost memo: %s, want sent (it may still land)", s)
	}
	if ids, _ := editions.Unsettled(ctx, db); len(ids) != 1 || ids[0] != 2 {
		t.Errorf("unsettled = %v, want [2]", ids)
	}
	// while it may still land, it is not sent again
	n.mu.Lock()
	n.height = 0
	n.mu.Unlock()
	before = n.sends
	if err := editions.Anchor(ctx, db, pub, 2); err != editions.ErrInFlight || n.sends != before {
		t.Errorf("in flight: %v with %d sends, want in flight and none", err, n.sends-before)
	}
	// once expired, it is settled as never landed and sent again
	n.mu.Lock()
	n.height, n.drop = 100000, false
	n.mu.Unlock()
	if err := editions.Anchor(ctx, db, pub, 2); err != nil {
		t.Fatal(err)
	}
	if s := status(2); s != "confirmed" {
		t.Errorf("edition 2 after the resend: %s", s)
	}
}
