package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/datadir"
	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/longtail-platform/go/wallet/hotkey"

	"github.com/mide-clp/half-life/core/internal/daybook"
	"github.com/mide-clp/half-life/core/internal/dayedition"
	"github.com/mide-clp/half-life/core/internal/detector"
	"github.com/mide-clp/half-life/core/internal/editions"
	"github.com/mide-clp/half-life/core/internal/keys"
	"github.com/mide-clp/half-life/core/internal/proof"
)

// publisher is the loaded memo signer, or nil.
type publisher struct {
	pub     *proof.Publisher
	rpc     *wallet.Client
	cluster string
	balMu   sync.Mutex
	balAt   time.Time
	bal     *float64
}

// balanceTTL is how long the publisher's balance is served from memory.
const balanceTTL = 5 * time.Minute

// genesisCluster asks the RPC which cluster it serves.
func genesisCluster(ctx context.Context, rpc *wallet.Client, rpcURL string) (string, error) {
	var h string
	if err := rpc.Call(ctx, "getGenesisHash", []any{}, &h); err != nil {
		return "", err
	}
	return proof.ClusterOf(h, rpcURL)
}

// loadPublisher loads the operator's key file. It refuses unless
// HALFLIFE_CLUSTER names the cluster and the RPC's genesis hash agrees, so
// a key meant for devnet never signs on mainnet by a wrong URL. A missing
// key file is made on first start (one log line with the address to fund);
// an empty one is no key (nil, nil): someone is about to fill it in.
func loadPublisher(ctx context.Context, cfg Config) (*publisher, error) {
	if cfg.PublisherKeyFile == "" {
		return nil, nil
	}
	if _, err := os.Stat(cfg.PublisherKeyFile); err == nil && keys.File(cfg.PublisherKeyFile) == "" {
		return nil, nil
	}
	switch cfg.Cluster {
	case proof.Localnet, proof.Devnet, proof.Mainnet:
	default:
		return nil, fmt.Errorf("PUBLISHER_KEY_FILE is set but HALFLIFE_CLUSTER is %q; set localnet, devnet or mainnet-beta", cfg.Cluster)
	}
	url := cfg.RPC()
	rpc := wallet.NewClient(url, nil)
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	got, err := genesisCluster(cctx, rpc, url)
	if err != nil {
		return nil, fmt.Errorf("publisher: %s", clients.RedactText(err.Error()))
	}
	if got != cfg.Cluster {
		return nil, fmt.Errorf("publisher: HALFLIFE_CLUSTER is %s but the RPC serves %s", cfg.Cluster, got)
	}
	key, _, err := hotkey.Ensure(cfg.PublisherKeyFile, slog.Default())
	if errors.Is(err, datadir.ErrEmptyKeyFile) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("publisher key: %w", err)
	}
	if err := key.SelfCheck(); err != nil {
		return nil, err
	}
	return &publisher{pub: &proof.Publisher{RPC: rpc, Signer: key}, rpc: rpc, cluster: got}, nil
}

// publisher is the memo signer as the key file and RPC URL file hold them
// now: both are re-read on every use and the signer is reloaded when
// either changed. nil when there is no key.
func (c *core) publisher(ctx context.Context) (*publisher, error) {
	if c.cfg.PublisherKeyFile == "" {
		return nil, nil
	}
	sum := sha256.Sum256([]byte(keys.File(c.cfg.PublisherKeyFile) + "\x00" + c.cfg.RPC()))
	c.keyMu.Lock()
	defer c.keyMu.Unlock()
	if c.pub != nil && sum == c.pubSum {
		return c.pub, nil
	}
	p, err := loadPublisher(ctx, c.cfg)
	if err != nil {
		return nil, err
	}
	if p != nil {
		log.Printf("publisher: editions are signed by %s on %s", p.pub.Signer.PublicKey(), p.cluster)
	}
	// a key made on first start changed the file: fingerprint it as it is now
	sum = sha256.Sum256([]byte(keys.File(c.cfg.PublisherKeyFile) + "\x00" + c.cfg.RPC()))
	c.pub, c.pubSum = p, sum
	return p, nil
}

// info is the publisher as the collection page shows it.
func (p *publisher) info(ctx context.Context) any {
	if p == nil {
		return nil
	}
	out := map[string]any{"address": p.pub.Signer.PublicKey().String(), "cluster": p.cluster}
	p.balMu.Lock()
	defer p.balMu.Unlock()
	if time.Since(p.balAt) > balanceTTL {
		p.balAt = time.Now() // a failed read is not retried until the next window
		if bal, err := p.rpc.GetBalance(ctx, p.pub.Signer.PublicKey()); err == nil {
			v := float64(bal) / wallet.LamportsPerSOL
			p.bal = &v
		}
	}
	if p.bal != nil {
		out["balance_sol"] = *p.bal
	}
	return out
}

// anchorPending sends the memo of every edition not yet anchored.
func (c *core) anchorPending(ctx context.Context) {
	pub, err := c.publisher(ctx)
	if err != nil {
		log.Printf("anchor: %v", err)
		return
	}
	if pub == nil {
		log.Printf("anchor: no publisher key yet; editions wait unanchored")
		return
	}
	ids, err := editions.Unanchored(ctx, c.db)
	if err != nil {
		log.Printf("anchor: %v", err)
		return
	}
	if len(ids) == 0 {
		return
	}
	n, bal, err := pub.affordable(ctx)
	if err != nil {
		log.Printf("anchor: %v; editions wait unanchored", err)
		return
	}
	for i, id := range ids {
		if i >= n {
			log.Printf("anchor: the publisher holds %d lamports, enough for %d memos; %d editions wait unanchored", bal, n, len(ids)-i)
			return
		}
		err := editions.Anchor(ctx, c.db, pub.pub, id)
		switch {
		case err == nil, errors.Is(err, editions.ErrAnchored):
		case errors.Is(err, editions.ErrInFlight):
			log.Printf("anchor edition %d: memo still in flight; checked again next pass", id)
		default:
			log.Printf("anchor edition %d: %v", id, err)
		}
	}
}

// settleMemos brings every edition left sending or sent up to date from
// Solana: confirmed when its memo landed, unsigned when it never did. It
// sends nothing.
func (c *core) settleMemos(ctx context.Context) {
	days, _ := daybook.Unsettled(ctx, c.db)
	ids, err := editions.Unsettled(ctx, c.db)
	if err != nil || len(ids)+len(days) == 0 {
		return
	}
	pub, err := c.publisher(ctx)
	if err != nil || pub == nil {
		log.Printf("memos: %d left in flight; no publisher RPC to settle them (%v)", len(ids)+len(days), err)
		return
	}
	for _, id := range ids {
		st, err := editions.Settle(ctx, c.db, pub.rpc, id)
		if err != nil {
			log.Printf("memo of edition %d: %v", id, err)
			continue
		}
		log.Printf("memo of edition %d: %s", id, st)
	}
	for _, d := range days {
		st, err := daybook.Settle(ctx, c.db, pub.rpc, d.Kind, d.Day)
		if err != nil {
			log.Printf("memo of the %s record of %s: %v", d.Kind, d.Day.Format("2006-01-02"), err)
			continue
		}
		log.Printf("memo of the %s record of %s: %s", d.Kind, d.Day.Format("2006-01-02"), st)
	}
}

// Memo costs and the floor the publisher keeps: a system account must
// stay rent-exempt, and a memo with its fee is about 5,000 lamports; 20,000
// is allowed for each.
const (
	keepLamports = 1_000_000
	memoLamports = 20_000
)

// affordable reads the publisher's balance once and says how many memos it
// can pay for above the floor. A failed read pays for none: nothing is
// sent without a balance seen, and the read is not retried this pass.
func (p *publisher) affordable(ctx context.Context) (int, uint64, error) {
	bal, err := p.rpc.GetBalance(ctx, p.pub.Signer.PublicKey())
	if err != nil {
		return 0, 0, fmt.Errorf("balance: %s", clients.RedactText(err.Error()))
	}
	if bal <= keepLamports {
		return 0, bal, nil
	}
	return int((bal - keepLamports) / memoLamports), bal, nil
}

// anchorDays makes the record of every finished day and, when auto anchor
// is on and the balance pays for it, sends each unanchored day's memo,
// oldest first, once. The first failure ends the pass: the rest wait for
// the next day's pass, so nothing is retried in a loop.
func (c *core) anchorDays(ctx context.Context, now time.Time) error {
	// the edition is made last: it holds the other records' fingerprints
	made, err := daybook.Make(ctx, c.db, c.cfg.RecordsDir, now, daybook.ListsKind, detector.RecordKind, dayedition.Kind)
	for _, d := range made {
		log.Printf("daily record: %s of %s written, SHA-256 %s", d.Kind, d.Day.Format("2006-01-02"), d.SHA256)
	}
	if err != nil {
		return err
	}
	return c.sendDays(ctx)
}

// sendDays sends one memo for each edition not yet on Solana, oldest first,
// once for each on a pass. A memo left in flight is settled from Solana
// first, so nothing is sent twice. One day's failure does not hold back the
// others; it waits for the next pass (each night, and once at start).
func (c *core) sendDays(ctx context.Context) error {
	if !c.cfg.AutoAnchor {
		return nil
	}
	c.settleMemos(ctx)
	pub, err := c.publisher(ctx)
	if err != nil {
		return err
	}
	if pub == nil {
		log.Printf("daily record: no publisher key yet; days wait unanchored")
		return nil
	}
	all, err := daybook.Unanchored(ctx, c.db)
	if err != nil {
		return err
	}
	// one memo a day: the edition's, whose file holds the fingerprints of
	// the day's other records
	var days []daybook.Day
	for _, d := range all {
		if d.Kind == dayedition.Name {
			days = append(days, d)
		}
	}
	if len(days) == 0 {
		return nil
	}
	n, bal, err := pub.affordable(ctx)
	if err != nil {
		return err
	}
	if n == 0 {
		log.Printf("daily record: the publisher holds %d lamports, too little for a memo; %d days wait unanchored", bal, len(days))
		return nil
	}
	var failed error
	for i, d := range days {
		if i >= n {
			log.Printf("daily record: the balance pays for %d memos; %d days wait for the next pass", n, len(days)-n)
			break
		}
		sig, err := daybook.Anchor(ctx, c.db, pub.pub, d.Kind, d.Day)
		if errors.Is(err, daybook.ErrInFlight) {
			log.Printf("daily record %s %s: memo still in flight; checked again next pass", d.Kind, d.Day.Format("2006-01-02"))
			continue
		}
		if err != nil {
			log.Printf("daily record %s %s: %v; it waits for the next pass", d.Kind, d.Day.Format("2006-01-02"), err)
			failed = errors.Join(failed, fmt.Errorf("daily record %s %s: %w", d.Kind, d.Day.Format("2006-01-02"), err))
			continue
		}
		log.Printf("daily record %s %s on Solana: %s", d.Kind, d.Day.Format("2006-01-02"), explorerTx(sig, pub.cluster))
	}
	return failed
}

// explorerTx is a transaction's address on Solana Explorer.
func explorerTx(sig, cluster string) string {
	u := "https://explorer.solana.com/tx/" + sig
	if cluster != proof.Mainnet {
		u += "?cluster=" + cluster
	}
	return u
}
