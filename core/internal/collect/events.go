package collect

import (
	"context"
	"time"

	"github.com/mide-clp/half-life/core/internal/publish"
)

// Liquidity event and early buy settings (F18, F27).
const (
	deathsLoop   = "deaths"
	buyersLoop   = "buyers"
	EventsPerRun = 40
	BuysSubPct   = 10 // the share of launches whose early buys are read
	BuysPerRun   = 20
	EarlyWindow  = time.Hour
)

// Events reads liquidity adds and removals for pools on covered venues
// whose launch is under eight days old, least recently read first. Venues
// that do not report events are never asked.
func (d *Deps) Events(ctx context.Context) error {
	now := d.now()
	var dexes []string
	for k := range publish.CoveredDexes {
		dexes = append(dexes, k)
	}
	rows, err := d.DB.Query(ctx, `select p.pool_address from launch_pools p join launches l on l.id = p.launch_id
		where p.dex_id = any($1) and l.born_at > $2
		order by (select max(at) from liquidity_events e where e.pool_address = p.pool_address) nulls first, l.born_at
		limit $3`, dexes, now.Add(-8*24*time.Hour), EventsPerRun)
	if err != nil {
		return err
	}
	var pools []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			rows.Close()
			return err
		}
		pools = append(pools, p)
	}
	rows.Close()
	c := d.CG.For(deathsLoop)
	for _, p := range pools {
		evs, r, err := c.LiquidityEvents(ctx, p)
		if err != nil {
			if stopping(err) {
				return err
			}
			continue
		}
		for _, e := range evs {
			if _, err := d.DB.Exec(ctx, `insert into liquidity_events (pool_address, tx_signature, kind, usd, at, resp_hash)
				values ($1, $2, $3, $4, $5, $6) on conflict do nothing`, p, e.TxHash, e.Kind, e.USD, e.At, hashOf(r)); err != nil {
				return err
			}
		}
	}
	return nil
}

// Buys reads the first hour's buys of launches in the fixed subsample once
// they are past an hour old (F27), from the trades range endpoint: one
// page of at most 300 trades, so a busy pool's first hour may be cut
// short; that is said on the page.
func (d *Deps) Buys(ctx context.Context) error {
	now := d.now()
	rows, err := d.DB.Query(ctx, `select id, base_mint, first_pool, born_at from launches
		where buys_read_at is null and born_at < $1 and born_at > $2 order by born_at desc limit $3`,
		now.Add(-EarlyWindow-10*time.Minute), now.Add(-20*time.Hour), BuysPerRun*100/BuysSubPct)
	if err != nil {
		return err
	}
	type todo struct {
		id         int64
		mint, pool string
		born       time.Time
	}
	var list []todo
	for rows.Next() {
		var t todo
		if err := rows.Scan(&t.id, &t.mint, &t.pool, &t.born); err != nil {
			rows.Close()
			return err
		}
		list = append(list, t)
	}
	rows.Close()
	c := d.CG.For(buyersLoop)
	read := 0
	for _, t := range list {
		if !InSubsample(t.mint, BuysSubPct) {
			if _, err := d.DB.Exec(ctx, `update launches set buys_read_at = $2 where id = $1`, t.id, now); err != nil {
				return err
			}
			continue
		}
		if read >= BuysPerRun {
			break
		}
		read++
		trades, r, err := c.TradesBetween(ctx, t.pool, t.born, t.born.Add(EarlyWindow))
		if err != nil {
			if stopping(err) {
				return err
			}
			continue
		}
		for _, tr := range trades {
			if tr.Kind != "buy" || tr.Wallet == "" || tr.At.Before(t.born) || !tr.At.Before(t.born.Add(EarlyWindow)) {
				continue
			}
			// a wallet whose owner deleted their data is never collected again
			if _, err := d.DB.Exec(ctx, `insert into early_buys (launch_id, wallet, tx_signature, usd, at, resp_hash)
				select $1, $2, $3, $4, $5, $6 where not exists (select 1 from do_not_collect where wallet = $2)
				on conflict do nothing`, t.id, tr.Wallet, tr.TxHash, tr.USD, tr.At, hashOf(r)); err != nil {
				return err
			}
		}
		if _, err := d.DB.Exec(ctx, `update launches set buys_read_at = $2 where id = $1`, t.id, d.now()); err != nil {
			return err
		}
	}
	return nil
}
