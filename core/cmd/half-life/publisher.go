package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/longtail-platform/go/wallet/hotkey"

	"github.com/mide-clp/half-life/core/internal/editions"
	"github.com/mide-clp/half-life/core/internal/proof"
)

// publisher is the loaded memo signer (F13), or nil.
type publisher struct {
	pub     *proof.Publisher
	rpc     *wallet.Client
	cluster string
}

// genesisCluster asks the RPC which cluster it serves.
func genesisCluster(ctx context.Context, rpc *wallet.Client) (string, error) {
	var h string
	if err := rpc.Call(ctx, "getGenesisHash", []any{}, &h); err != nil {
		return "", err
	}
	c, ok := proof.Genesis[h]
	if !ok {
		return "", fmt.Errorf("the RPC serves an unknown cluster (genesis %s)", h)
	}
	return c, nil
}

// loadPublisher loads the operator's key file. It refuses unless
// HALFLIFE_CLUSTER names the cluster and the RPC's genesis hash agrees, so
// a key meant for devnet never signs on mainnet by a wrong URL. Half-Life
// never makes or funds a key itself.
func loadPublisher(ctx context.Context, cfg Config) (*publisher, error) {
	if cfg.PublisherKeyFile == "" {
		return nil, nil
	}
	if cfg.Cluster != proof.Devnet && cfg.Cluster != proof.Mainnet {
		return nil, fmt.Errorf("PUBLISHER_KEY_FILE is set but HALFLIFE_CLUSTER is %q; set devnet or mainnet-beta", cfg.Cluster)
	}
	rpc := wallet.NewClient(cfg.SolanaRPC, nil)
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	got, err := genesisCluster(cctx, rpc)
	if err != nil {
		return nil, fmt.Errorf("publisher: %w", err)
	}
	if got != cfg.Cluster {
		return nil, fmt.Errorf("publisher: HALFLIFE_CLUSTER is %s but the RPC serves %s", cfg.Cluster, got)
	}
	key, err := hotkey.Load(cfg.PublisherKeyFile)
	if err != nil {
		return nil, fmt.Errorf("publisher key: %w", err)
	}
	if err := key.SelfCheck(); err != nil {
		return nil, err
	}
	log.Printf("publisher: editions are signed by %s on %s", key.PublicKey(), got)
	return &publisher{pub: &proof.Publisher{RPC: rpc, Signer: key}, rpc: rpc, cluster: got}, nil
}

// info is the publisher as the collection page shows it.
func (p *publisher) info(ctx context.Context) any {
	if p == nil {
		return nil
	}
	out := map[string]any{"address": p.pub.Signer.PublicKey().String(), "cluster": p.cluster}
	if bal, err := p.rpc.GetBalance(ctx, p.pub.Signer.PublicKey()); err == nil {
		out["balance_sol"] = float64(bal) / wallet.LamportsPerSOL
	}
	return out
}

// anchorPending sends the memo of every edition not yet anchored.
func (c *core) anchorPending(ctx context.Context) {
	if c.pub == nil {
		return
	}
	ids, err := editions.Unanchored(ctx, c.db)
	if err != nil {
		log.Printf("anchor: %v", err)
		return
	}
	for _, id := range ids {
		if err := editions.Anchor(ctx, c.db, c.pub.pub, id); err != nil {
			log.Printf("anchor edition %d: %v", id, err)
		}
	}
}
