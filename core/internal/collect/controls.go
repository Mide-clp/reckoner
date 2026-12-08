package collect

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"time"

	"github.com/mide-clp/half-life/core/internal/cg"
)

// controlsLoop draws the comparison group.
const controlsLoop = "controls"

// Comparison draw settings.
const (
	// DrawWithin is how long after a first appearance its comparison pool
	// may be drawn; later, the appearance is marked missed.
	DrawWithin = time.Hour
	// ControlBand: a similar pool has between 1/ControlBand and ControlBand
	// times the listed pool's money and age.
	ControlBand = 2.0
)

// ControlSeed is the draw's random number for one appearance: the first 8
// bytes of the SHA-256 of "id:member". It is fixed before any outcome is
// known, and anyone can recompute it.
func ControlSeed(appearance int64, member string) uint64 {
	h := sha256.Sum256([]byte(fmt.Sprintf("%d:%s", appearance, member)))
	return binary.BigEndian.Uint64(h[:8])
}

// DrawControls gives one comparison pool to each followed pool's first
// appearance, within an hour of it. The candidates come from the last
// finished daily panel. They have between half and twice its money (at its
// first appearance) and between half and twice its age. They were on no list
// that day. They are sorted by address, and the one at ControlSeed modulo
// their number is drawn. Its price and money are read at once (pools/multi,
// 50 a call). It is followed at 1, 6 and 24 hours like the listed pool. With
// no similar pool the draw is no_match. An appearance not reached within the
// hour is missed.
func (d *Deps) DrawControls(ctx context.Context) error {
	now := d.now()
	if _, err := d.DB.Exec(ctx, `insert into controls (appearance_id, status, drawn_at)
		select id, 'missed', $1 from list_appearances a where a.kind = 'pool' and a.followed and a.first_seen_at < $1::timestamptz - $2::interval
		and not exists (select 1 from controls c where c.appearance_id = a.id) on conflict do nothing`, now, DrawWithin.String()); err != nil {
		return err
	}
	var panelDay *time.Time
	if err := d.DB.QueryRow(ctx, `select max(day) from panel_runs where done`).Scan(&panelDay); err != nil {
		return err
	}
	rows, err := d.DB.Query(ctx, `select id, member, day, first_seen_at, reserve_usd::float8, pool_created_at from list_appearances a
		where a.kind = 'pool' and a.followed and a.first_seen_at >= $1::timestamptz - $2::interval
		and not exists (select 1 from controls c where c.appearance_id = a.id) order by first_seen_at, id limit 2000`, now, DrawWithin.String())
	if err != nil {
		return err
	}
	type app struct {
		id      int64
		member  string
		day     time.Time
		seen    time.Time
		reserve *float64
		created *time.Time
	}
	var apps []app
	for rows.Next() {
		var a app
		if err := rows.Scan(&a.id, &a.member, &a.day, &a.seen, &a.reserve, &a.created); err != nil {
			rows.Close()
			return err
		}
		apps = append(apps, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	type drawn struct {
		app       int64
		pool      string
		created   *time.Time
		candidate int
	}
	var picks []drawn
	for _, a := range apps {
		n, pool, created := 0, "", (*time.Time)(nil)
		miss := "no_match"
		if a.reserve == nil || a.created == nil {
			miss = "unknown" // the list gave no pool money or creation time to match on
		}
		if panelDay != nil && a.reserve != nil && *a.reserve > 0 && a.created != nil && a.seen.After(*a.created) {
			age := a.seen.Sub(*a.created)
			lo, hi := *a.reserve/ControlBand, *a.reserve*ControlBand
			oldest := a.seen.Add(-time.Duration(float64(age) * ControlBand))
			youngest := a.seen.Add(-time.Duration(float64(age) / ControlBand))
			const cands = `from panel_pools p where p.day = $1 and p.reserve_usd between $2 and $3 and p.created_at between $4 and $5
				and not exists (select 1 from list_appearances l where l.day = $6 and l.member = p.pool)`
			if err := d.DB.QueryRow(ctx, `select count(*) `+cands, *panelDay, lo, hi, oldest, youngest, a.day).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				off := int64(ControlSeed(a.id, a.member) % uint64(n))
				if err := d.DB.QueryRow(ctx, `select p.pool, p.created_at `+cands+` order by p.pool offset $7 limit 1`,
					*panelDay, lo, hi, oldest, youngest, a.day, off).Scan(&pool, &created); err != nil {
					return err
				}
			}
		}
		if pool == "" {
			if _, err := d.DB.Exec(ctx, `insert into controls (appearance_id, status, drawn_at, panel_day, candidates) values ($1, $2, $3, $4, $5)
				on conflict do nothing`, a.id, miss, now, panelDay, n); err != nil {
				return err
			}
			continue
		}
		picks = append(picks, drawn{a.id, pool, created, n})
	}
	c := d.CG.For(controlsLoop)
	for i := 0; i < len(picks); i += cg.MultiMax {
		batch := picks[i:min(i+cg.MultiMax, len(picks))]
		var addrs []string
		for _, p := range batch {
			addrs = append(addrs, p.pool)
		}
		got, r, err := c.PoolsMulti(ctx, addrs)
		if err != nil {
			return err
		}
		at := d.now()
		for _, p := range batch {
			q, ok := got[p.pool]
			tx, err := d.DB.Begin(ctx)
			if err != nil {
				return err
			}
			status := "drawn"
			if !ok || q.PriceUSD == nil {
				status = "no_reading"
			}
			if _, err := tx.Exec(ctx, `insert into controls (appearance_id, status, drawn_at, panel_day, candidates, pool, pool_created_at, price_usd, reserve_usd, resp_hash)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) on conflict do nothing`,
				p.app, status, at, panelDay, p.candidate, p.pool, p.created, q.PriceUSD, q.ReserveUSD, hashOf(r)); err != nil {
				tx.Rollback(ctx)
				return err
			}
			if status == "drawn" {
				for _, h := range Horizons {
					if _, err := tx.Exec(ctx, `insert into control_followups (appearance_id, horizon, due_at) values ($1, $2, $3) on conflict do nothing`,
						p.app, h.Key, at.Add(h.Dur)); err != nil {
						tx.Rollback(ctx)
						return err
					}
				}
			}
			if err := tx.Commit(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}
