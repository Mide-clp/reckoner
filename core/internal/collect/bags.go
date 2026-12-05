package collect

import (
	"context"
	"crypto/hmac"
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
	BagsPerWallet  = 10 // reads a wallet a day
	BagsPerVisitor = 30 // uncached reads a visitor address a day, whatever wallets it signs in with
	BagsCache      = 10 * time.Minute
)

// ErrAllowance is returned when a wallet has used its reads for the day.
var ErrAllowance = errors.New("this wallet has used its 10 reads for today; the allowance resets at 00:00 UTC")

// ErrVisitorAllowance is returned when one address has used its reads for
// the day across wallets (review finding 12).
var ErrVisitorAllowance = errors.New("your address has used its My bags reads for today; the allowance resets at 00:00 UTC")

// Bags reads wallets' balances for their owners.
type Bags struct {
	D *Deps
	// Salt keys the allowance counters' hashes, so a wallet or address
	// cannot be found from them by hashing guesses; secret to this install
	Salt   string
	mu     sync.Mutex
	cache  map[string]bagsEntry
	trades map[string]tradesEntry
	held   map[string]bagsEntry
}

type bagsEntry struct {
	at time.Time
	h  []cg.Holding
}

// allowanceHost counts reads under a salted hash, never the address.
func (b *Bags) allowanceHost(kind, who string) string {
	m := hmac.New(sha256.New, []byte(b.Salt))
	m.Write([]byte("bags|" + kind + "|" + who))
	return "bags:" + kind + ":" + hex.EncodeToString(m.Sum(nil)[:8])
}

// Read answers wallet's holdings for a reader at address visitor, from a
// 10-minute cache when it can. Both allowances (the wallet's and the
// visitor's) are checked before the call and spent only when it answers.
// Balances are kept only in memory.
func (b *Bags) Read(ctx context.Context, wallet, visitor string) ([]cg.Holding, time.Time, error) {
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
	wh, vh := b.allowanceHost("w", wallet), b.allowanceHost("v", visitor)
	if quota.Used(ctx, b.D.DB, wh) >= BagsPerWallet {
		return nil, now, ErrAllowance
	}
	if quota.Used(ctx, b.D.DB, vh) >= BagsPerVisitor {
		return nil, now, ErrVisitorAllowance
	}
	h, _, err := b.D.CG.For("bags").Balances(ctx, wallet)
	if err != nil {
		return nil, now, err
	}
	for _, x := range []struct {
		host string
		max  int
	}{{wh, BagsPerWallet}, {vh, BagsPerVisitor}} {
		if _, _, err := quota.Take(ctx, b.D.DB, x.host, x.max); err != nil {
			return nil, now, err
		}
	}
	b.mu.Lock()
	b.cache[wallet] = bagsEntry{at: now, h: h}
	b.mu.Unlock()
	return h, now, nil
}

// A10a: a pasted wallet's latest trades, matched against the lists. Any
// wallet may be pasted, so the allowances are the same as My bags' but
// counted apart; trades are kept only in memory for 10 minutes.
var ErrTradesAllowance = errors.New("this wallet has been looked up 10 times today; try again after 00:00 UTC")
var ErrTradesVisitor = errors.New("you have looked up 30 wallets today; try again after 00:00 UTC")

type tradesEntry struct {
	at time.Time
	t  []cg.WalletTrade
}

// Trades answers wallet's latest trades for a reader at address visitor.
func (b *Bags) Trades(ctx context.Context, wallet, visitor string) ([]cg.WalletTrade, time.Time, error) {
	now := b.D.now()
	b.mu.Lock()
	if b.trades == nil {
		b.trades = map[string]tradesEntry{}
	}
	for k, e := range b.trades {
		if now.Sub(e.at) > BagsCache {
			delete(b.trades, k)
		}
	}
	if e, ok := b.trades[wallet]; ok {
		b.mu.Unlock()
		return e.t, e.at, nil
	}
	b.mu.Unlock()
	wh, vh := b.allowanceHost("tw", wallet), b.allowanceHost("tv", visitor)
	if quota.Used(ctx, b.D.DB, wh) >= BagsPerWallet {
		return nil, now, ErrTradesAllowance
	}
	if quota.Used(ctx, b.D.DB, vh) >= BagsPerVisitor {
		return nil, now, ErrTradesVisitor
	}
	t, _, err := b.D.CG.For("wallet").WalletTrades(ctx, wallet)
	if err != nil {
		return nil, now, err
	}
	for _, x := range []struct {
		host string
		max  int
	}{{wh, BagsPerWallet}, {vh, BagsPerVisitor}} {
		if _, _, err := quota.Take(ctx, b.D.DB, x.host, x.max); err != nil {
			return nil, now, err
		}
	}
	b.mu.Lock()
	b.trades[wallet] = tradesEntry{at: now, t: t}
	b.mu.Unlock()
	return t, now, nil
}

// A10b: a pasted wallet's balances, for the narratives its coins are in.
// Counted apart from My bags and from trade look-ups; kept in memory only.
var ErrHoldingsAllowance = errors.New("this wallet has been looked up 10 times today; try again after 00:00 UTC")

// Holdings answers a pasted wallet's balances for a reader at address visitor.
func (b *Bags) Holdings(ctx context.Context, wallet, visitor string) ([]cg.Holding, time.Time, error) {
	now := b.D.now()
	b.mu.Lock()
	if b.held == nil {
		b.held = map[string]bagsEntry{}
	}
	for k, e := range b.held {
		if now.Sub(e.at) > BagsCache {
			delete(b.held, k)
		}
	}
	if e, ok := b.held[wallet]; ok {
		b.mu.Unlock()
		return e.h, e.at, nil
	}
	b.mu.Unlock()
	wh, vh := b.allowanceHost("hw", wallet), b.allowanceHost("hv", visitor)
	if quota.Used(ctx, b.D.DB, wh) >= BagsPerWallet {
		return nil, now, ErrHoldingsAllowance
	}
	if quota.Used(ctx, b.D.DB, vh) >= BagsPerVisitor {
		return nil, now, ErrTradesVisitor
	}
	h, _, err := b.D.CG.For("wallet").Balances(ctx, wallet)
	if err != nil {
		return nil, now, err
	}
	for _, x := range []struct {
		host string
		max  int
	}{{wh, BagsPerWallet}, {vh, BagsPerVisitor}} {
		if _, _, err := quota.Take(ctx, b.D.DB, x.host, x.max); err != nil {
			return nil, now, err
		}
	}
	b.mu.Lock()
	b.held[wallet] = bagsEntry{at: now, h: h}
	b.mu.Unlock()
	return h, now, nil
}
