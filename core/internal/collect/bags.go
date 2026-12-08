package collect

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/quota"
)

// My bags: a signed-in reader's own balances, read through the
// service's key under a per-wallet allowance and a service-wide ceiling.
const (
	BagsPerWallet  = 10 // reads a wallet a day
	BagsPerVisitor = 30 // uncached reads a visitor address a day, whatever wallets it signs in with
	BagsCache      = 10 * time.Minute
)

// ErrAllowance is returned when a wallet has used its reads for the day.
var ErrAllowance = errors.New("daily reads for one wallet: limit reached until 00:00 UTC")

// ErrVisitorAllowance is returned when one address has used its reads for
// the day across wallets.
var ErrVisitorAllowance = errors.New("daily holdings reads per visitor: limit reached until 00:00 UTC")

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
	// seen is when each reader last checked each wallet: a second tab of
	// the same wallet within BagsCache takes no check of the day
	seen map[string]time.Time
}

type bagsEntry struct {
	at    time.Time
	h     []cg.Holding
	total int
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
	h, _, _, err := b.D.CG.For("bags").Balances(ctx, wallet)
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

// A pasted wallet's latest trades, matched against the lists. Any
// wallet may be pasted, so the allowances are the same as My bags' but
// counted apart; trades are kept only in memory for 10 minutes.
var ErrTradesAllowance = errors.New("daily trade reads for one wallet: limit reached until 00:00 UTC")
var ErrTradesVisitor = errors.New("daily trade reads per visitor: limit reached until 00:00 UTC")

// Wallet checks a day: a reader who is not signed in gets ChecksVisitor,
// and every reader at one network address shares ChecksAddress; a signed-in
// reader gets ChecksSignedIn. A check counts only when it answers, and a
// wallet read in the last 10 minutes costs nothing.
const (
	ChecksVisitor  = 3
	ChecksAddress  = 5
	ChecksSignedIn = 25
)

// ErrChecksSignedOut: a reader who is not signed in has used the day's
// checks. ErrChecksSignedIn: a signed-in reader has.
var (
	ErrChecksSignedOut = errors.New("the day's wallet checks are used; signing in gives more")
	ErrChecksSignedIn  = errors.New("the day's wallet checks are used")
)

// SignedIn marks a reader's wallet in the visitor a read is made for.
func SignedIn(wallet, browser string) string { return "in\x00" + wallet + "\x00" + browser }

// SignedOut is a reader with no session: a network address and the
// visitor cookie its browser holds.
func SignedOut(address, cookie string) string { return "out\x00" + address + "\x00" + cookie }

type dayCount struct {
	host string
	max  int
	full error
}

// recent says whether visitor checked wallet within BagsCache, and marks
// it checked now when mark is set.
func (b *Bags) recent(visitor, wallet string, now time.Time, mark bool) bool {
	k := visitor + "\x00" + wallet
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.seen == nil {
		b.seen = map[string]time.Time{}
	}
	for x, at := range b.seen {
		if now.Sub(at) > BagsCache {
			delete(b.seen, x)
		}
	}
	at, ok := b.seen[k]
	if mark {
		b.seen[k] = now
	}
	return ok && now.Sub(at) <= BagsCache
}

// visitorChecks gives the day's counters that a reader's wallet check is held
// to. It gives none when the reader checked the same wallet within BagsCache.
func (b *Bags) visitorChecks(kind, visitor, wallet string, now time.Time) []dayCount {
	if b.recent(visitor, wallet, now, false) {
		return nil
	}
	return b.checks(kind, visitor)
}

func (b *Bags) checks(kind, visitor string) []dayCount {
	parts := strings.SplitN(visitor, "\x00", 3)
	if parts[0] == "in" {
		// a signed-in wallet in one browser
		return []dayCount{{b.allowanceHost(kind+"u", strings.Join(parts[1:], "\x00")), ChecksSignedIn, ErrChecksSignedIn}}
	}
	address := visitor
	if len(parts) == 3 {
		address = parts[1]
	}
	return []dayCount{{b.allowanceHost(kind+"v", visitor), ChecksVisitor, ErrChecksSignedOut}, {b.allowanceHost(kind+"a", address), ChecksAddress, ErrChecksSignedOut}}
}

// ChecksUsed answers how many of the day's wallet checks a reader has used
// and how many they may make.
func (b *Bags) ChecksUsed(ctx context.Context, visitor string) (used, limit int) {
	counts := b.checks("t", visitor)
	limit = counts[0].max
	left := limit
	for _, c := range counts {
		left = min(left, max(c.max-quota.Used(ctx, b.D.DB, c.host), 0))
	}
	return limit - left, limit
}

func (b *Bags) room(ctx context.Context, counts []dayCount) error {
	for _, c := range counts {
		if quota.Used(ctx, b.D.DB, c.host) >= c.max {
			return c.full
		}
	}
	return nil
}

func (b *Bags) spend(ctx context.Context, counts []dayCount) error {
	for _, c := range counts {
		if _, _, err := quota.Take(ctx, b.D.DB, c.host, c.max); err != nil {
			return err
		}
	}
	return nil
}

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
		b.recent(visitor, wallet, now, true)
		return e.t, e.at, nil
	}
	b.mu.Unlock()
	counts := append([]dayCount{{b.allowanceHost("tw", wallet), BagsPerWallet, ErrTradesAllowance}}, b.visitorChecks("t", visitor, wallet, now)...)
	if err := b.room(ctx, counts); err != nil {
		return nil, now, err
	}
	t, _, err := b.D.CG.For("wallet").WalletTrades(ctx, wallet)
	if err != nil {
		return nil, now, err
	}
	if err := b.spend(ctx, counts); err != nil {
		return nil, now, err
	}
	b.recent(visitor, wallet, now, true)
	b.mu.Lock()
	b.trades[wallet] = tradesEntry{at: now, t: t}
	b.mu.Unlock()
	return t, now, nil
}

// A pasted wallet's balances, for the narratives its coins are in.
// Counted apart from My bags and from trade look-ups; kept in memory only.
var ErrHoldingsAllowance = errors.New("daily holdings reads for one wallet: limit reached until 00:00 UTC")

// Holdings answers a pasted wallet's balances, and how many it holds in
// all, for a reader at address visitor.
func (b *Bags) Holdings(ctx context.Context, wallet, visitor string) ([]cg.Holding, int, time.Time, error) {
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
		b.recent(visitor, wallet, now, true)
		return e.h, e.total, e.at, nil
	}
	b.mu.Unlock()
	counts := append([]dayCount{{b.allowanceHost("hw", wallet), BagsPerWallet, ErrHoldingsAllowance}}, b.visitorChecks("h", visitor, wallet, now)...)
	if err := b.room(ctx, counts); err != nil {
		return nil, 0, now, err
	}
	h, total, _, err := b.D.CG.For("wallet").Balances(ctx, wallet)
	if err != nil {
		return nil, 0, now, err
	}
	if err := b.spend(ctx, counts); err != nil {
		return nil, 0, now, err
	}
	b.recent(visitor, wallet, now, true)
	b.mu.Lock()
	b.held[wallet] = bagsEntry{at: now, h: h, total: total}
	b.mu.Unlock()
	return h, total, now, nil
}
