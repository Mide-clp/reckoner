package collect

import (
	"context"
	"time"

	"github.com/mide-clp/half-life/core/internal/publish"
)

// Liquidity event settings.
const (
	deathsLoop   = "deaths"
	EventsPerRun = 20
	deathFloor   = 25000 // the highest table floor: under it is a death for some table
)

// Events reads liquidity adds and removals for pools on covered venues.
// Venues that do not report events are never asked. A pool qualifies when its
// launch is under eight days old and, since its events were last read, it had
// a reading under the highest floor or went missing. These are the deaths that
// need a cause, oldest first. Each read is logged in event_reads, so a death
// on a pool not read since is "not read yet".
func (d *Deps) Events(ctx context.Context) error {
	now := d.now()
	var dexes []string
	for k := range publish.CoveredDexes {
		dexes = append(dexes, k)
	}
	rows, err := d.DB.Query(ctx, `select p.pool_address, min(o.observed_at) from launch_pools p
			join launches l on l.id = p.launch_id
			join observations o on o.launch_id = p.launch_id and o.pool_address = p.pool_address
		where p.dex_id = any($1) and l.born_at > $2 and o.observed_at is not null
			and (o.status = 'missing' or (o.status = 'ok' and o.reserve_usd < $3))
			and o.observed_at > coalesce((select max(read_at) from event_reads r where r.pool_address = p.pool_address), '-infinity')
		group by p.pool_address
		order by 2
		limit $4`, dexes, now.Add(-8*24*time.Hour), deathFloor, EventsPerRun)
	if err != nil {
		return err
	}
	var pools []string
	for rows.Next() {
		var p string
		var at time.Time
		if err := rows.Scan(&p, &at); err != nil {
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
		at := d.now()
		for _, e := range evs {
			if _, err := d.DB.Exec(ctx, `insert into liquidity_events (pool_address, tx_signature, kind, usd, at, resp_hash, read_at)
				values ($1, $2, $3, $4, $5, $6, $7) on conflict do nothing`, p, e.TxHash, e.Kind, e.USD, e.At, hashOf(r), at); err != nil {
				return err
			}
		}
		if _, err := d.DB.Exec(ctx, `insert into event_reads (pool_address, read_at, resp_hash) values ($1, $2, $3) on conflict do nothing`,
			p, at, hashOf(r)); err != nil {
			return err
		}
	}
	return nil
}
