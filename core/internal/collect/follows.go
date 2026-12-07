package collect

import (
	"context"
	"errors"
	"time"

	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/quota"
)

// Followed wallets: each wallet a reader follows has its latest trades read
// every FollowEvery, and its buys kept, so the reader sees what it bought
// and whether the token was on a list that day.
const (
	followsLoop   = "follows"
	FollowEvery   = 6 * time.Hour
	followsPerRun = 60 // wallets a run; a run is every 30 minutes
)

// FollowedBuys reads the followed wallets whose last read is FollowEvery
// old or more, oldest first, and keeps their buys. A run that meets the
// day's ceiling stops and goes on next time.
func (d *Deps) FollowedBuys(ctx context.Context) error {
	now := d.now()
	rows, err := d.DB.Query(ctx, `select f.target from following f left join followed_reads r on r.wallet = f.target
		where f.kind = 'wallet' and (r.read_at is null or r.read_at <= $1)
			and not exists (select 1 from do_not_collect n where n.wallet = f.target)
		group by f.target, r.read_at order by r.read_at nulls first, f.target limit $2`, now.Add(-FollowEvery), followsPerRun)
	if err != nil {
		return err
	}
	var wallets []string
	for rows.Next() {
		var w string
		if err := rows.Scan(&w); err != nil {
			rows.Close()
			return err
		}
		wallets = append(wallets, w)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	// one wallet that is not answered waits for its next turn; the others go on
	var failed error
	for _, w := range wallets {
		ts, _, err := d.CG.For(followsLoop).WalletTrades(ctx, w)
		if err != nil {
			if errors.Is(err, quota.ErrCeiling) || errors.Is(err, ErrPaused) || ctx.Err() != nil {
				return failed
			}
			failed = err
			ts = nil
		}
		if err := d.keepBuys(ctx, w, ts, now); err != nil {
			return err
		}
	}
	return failed
}

// keepBuys stores a followed wallet's buys from one read and marks it read.
func (d *Deps) keepBuys(ctx context.Context, wallet string, ts []cg.WalletTrade, now time.Time) error {
	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, t := range ts {
		if t.Got == "" || cg.NotBuys[t.Got] {
			continue
		}
		if _, err := tx.Exec(ctx, `insert into followed_buys (wallet, mint, pool, at, usd, read_at) values ($1, $2, $3, $4, $5, $6)
			on conflict do nothing`, wallet, t.Got, t.Pool, t.At.UTC(), t.USD, now); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `insert into followed_reads (wallet, read_at) values ($1, $2)
		on conflict (wallet) do update set read_at = excluded.read_at`, wallet, now); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
