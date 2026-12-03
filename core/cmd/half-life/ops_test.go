package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/longtail-platform/go/wallet/hotkey"

	"github.com/mide-clp/half-life/core/internal/proof"
	"github.com/mide-clp/half-life/core/internal/testdb"
)

// TestPublicStatusCallsOutAtMostOnce is F36 check 3 for live mode (review
// findings 16 and 19): the status page shows the publisher's balance, but
// many reader requests make one RPC call at most, from the cache.
func TestPublicStatusCallsOutAtMostOnce(t *testing.T) {
	var calls atomic.Int32
	node := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var req struct {
			ID any `json:"id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{"context": map[string]any{"slot": 1}, "value": 2_000_000_000}})
	}))
	defer node.Close()
	key, err := hotkey.NewEphemeral()
	if err != nil {
		t.Fatal(err)
	}
	rpc := wallet.NewClient(node.URL, nil)
	p := &publisher{pub: &proof.Publisher{RPC: rpc, Signer: key}, rpc: rpc, cluster: "localnet"}
	for i := 0; i < 50; i++ {
		info, _ := p.info(context.Background()).(map[string]any)
		if info["balance_sol"] != 2.0 {
			t.Fatalf("balance = %v", info["balance_sol"])
		}
	}
	if n := calls.Load(); n != 1 {
		t.Errorf("%d RPC calls for 50 status reads, want 1", n)
	}
}

// TestReplayStatusMakesNoKey: in replay the status page neither makes a
// publisher key nor calls an RPC, whatever the reader asks.
func TestReplayStatusMakesNoKey(t *testing.T) {
	db := testdb.Open(t)
	dir := t.TempDir()
	c := &core{mode: "replay", db: db, running: map[string]bool{},
		cfg: Config{PublisherKeyFile: filepath.Join(dir, "half_life_publisher.json")}}
	out, err := c.ops(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if m := out.(map[string]any); m["publisher"] != nil {
		t.Errorf("replay status shows a publisher: %v", m["publisher"])
	}
	if _, err := os.Stat(c.cfg.PublisherKeyFile); !os.IsNotExist(err) {
		t.Errorf("replay made a publisher key: %v", err)
	}
}
