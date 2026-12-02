package collect

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/quota"
)

// F21 My bags: a signed-in reader's own balances, read through the
// service's key under a per-wallet allowance and a service-wide ceiling.
const (
	BagsPerWallet = 10 // reads a wallet a day
	BagsCache     = 10 * time.Minute
)

// ErrAllowance is returned when a wallet has used its reads for the day.
var ErrAllowance = errors.New("this wallet has used its 10 reads for today; the allowance resets at 00:00 UTC")

// Bags reads wallets' balances for their owners.
type Bags struct {
	D     *Deps
	mu    sync.Mutex
	cache map[string]bagsEntry
}

type bagsEntry struct {
	at time.Time
	h  []cg.Holding
}

// allowanceHost counts a wallet's reads without storing its address.
func allowanceHost(wallet string) string {
	h := sha256.Sum256([]byte("bags|" + wallet))
	return "bags:" + hex.EncodeToString(h[:8])
}

// Read answers wallet's holdings, from a 10-minute cache when it can.
// Balances are kept only in memory.
func (b *Bags) Read(ctx context.Context, wallet string) ([]cg.Holding, time.Time, error) {
	now := b.D.now()
	b.mu.Lock()
	if b.cache == nil {
		b.cache = map[string]bagsEntry{}
	}
	for k, e := range b.cache {
		if now.Sub(e.at) > BagsCache {
			delete(b.cache, k)
		}
	}
	if e, ok := b.cache[wallet]; ok {
		b.mu.Unlock()
		return e.h, e.at, nil
	}
	b.mu.Unlock()
	ok, _, err := quota.Take(ctx, b.D.DB, allowanceHost(wallet), BagsPerWallet)
	if err != nil {
		return nil, now, err
	}
	if !ok {
		return nil, now, ErrAllowance
	}
	h, _, err := b.D.CG.For("bags").Balances(ctx, wallet)
	if err != nil {
		return nil, now, err
	}
	b.mu.Lock()
	b.cache[wallet] = bagsEntry{at: now, h: h}
	b.mu.Unlock()
	return h, now, nil
}
