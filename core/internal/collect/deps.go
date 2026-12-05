package collect

import (
	"context"
	"errors"
	"hash/fnv"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/quota"
)

// ErrPaused is returned by a call made while collection is paused.
var ErrPaused = errors.New("collection is paused")

// Deps are what the loops need.
type Deps struct {
	DB *pgxpool.Pool
	CG *cg.Client
	// RPC is the mainnet RPC for reads, asked for again on every run so a
	// changed URL file is picked up; nil (or a nil answer) skips the RPC checks
	RPC func() *clients.Solana
	// Chain reads accounts (the key each pool names on a shared venue),
	// asked for again on every run like RPC; nil skips the reads
	Chain func() *wallet.Client
	Now func() time.Time
	// DailyCalls bounds the whole app's CoinGecko calls a UTC day, across
	// loops, on top of each loop's own ceiling (review finding 9); 0 for none
	DailyCalls int
}

// Wire sets the client's gate (pause switch, the loop's daily ceiling,
// then the app's) and its recorder (the answer's fingerprint in responses).
func (d *Deps) Wire() {
	d.CG.Gate = func(ctx context.Context, loop string) error {
		if d.Paused(ctx) {
			return ErrPaused
		}
		if err := quota.Must(ctx, d.DB, QuotaHost(loop), Ceiling(loop)); err != nil {
			return err
		}
		if d.DailyCalls > 0 {
			return quota.Must(ctx, d.DB, AppHost, AppCeiling(loop, d.DailyCalls))
		}
		return nil
	}
	d.CG.Record = func(ctx context.Context, r *clients.Resp) {
		if r.Hash == "" {
			return
		}
		_, _ = d.DB.Exec(ctx, `insert into responses (hash, url, fetched_at, bytes) values ($1, $2, $3, $4)
			on conflict (hash) do nothing`, r.Hash, clients.SafeURL(r.URL), r.FetchedAt, len(r.Body))
	}
}

// Paused reads the switch; a database error reads as paused, so no call
// goes out unaccounted.
func (d *Deps) Paused(ctx context.Context) bool {
	var p bool
	if err := d.DB.QueryRow(ctx, `select paused from collect_state`).Scan(&p); err != nil {
		return true
	}
	return p
}

func (d *Deps) now() time.Time {
	if d.Now != nil {
		return d.Now().UTC()
	}
	return time.Now().UTC()
}

// InSubsample is the fixed subsample a launch belongs to: pct of every
// launch, chosen by its mint so the choice never depends on how it fares.
func InSubsample(mint string, pct int) bool {
	h := fnv.New32a()
	_, _ = h.Write([]byte(mint))
	return int(h.Sum32()%100) < pct
}

// hashOf is r's fingerprint, or nil.
func hashOf(r *clients.Resp) *string {
	if r == nil || r.Hash == "" {
		return nil
	}
	return &r.Hash
}

// stopping is true for errors that end a loop's run early (ceiling,
// pause, cancelled).
func stopping(err error) bool {
	return errors.Is(err, quota.ErrCeiling) || errors.Is(err, ErrPaused) || errors.Is(err, cg.ErrNoKey) || errors.Is(err, context.Canceled)
}

// execer is a pool or a transaction.
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Reserve is the part of the app's daily calls that only the Lists and
// Narratives loops (and wallet look-ups) may spend, so the Launchpads loops,
// which run all day, cannot leave the list recorder without calls in the
// evening. Late in a UTC day those loops need a few hundred calls at most.
const Reserve = 1000

// reserved are the loops that may spend the whole day's calls.
var reserved = map[string]bool{
	"lists": true, "lists.coins": true, "followups": true, "controls": true, "panel": true,
	"categories": true, "narratives": true, "narratives.members": true, "narratives.history": true,
	"narratives.prices": true, "mood": true, "sol.price": true, "launchpads.map": true, "wallet": true,
}

// AppCeiling is the app-wide count a loop's call must stay under.
func AppCeiling(loop string, daily int) int {
	if reserved[loop] || daily <= Reserve {
		return daily
	}
	return daily - Reserve
}
