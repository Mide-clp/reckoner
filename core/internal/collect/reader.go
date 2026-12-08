package collect

import (
	"context"
	"fmt"
	"time"

	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/lifetable"
)

// Reader settings.
const (
	readerLoop   = "reader"
	ReadBatches  = 40   // pools/multi calls per run at most
	LateFraction = 0.10 // a reading outside 10% of its age either side is late
)

// due is one observation to take.
type due struct {
	launch int64
	age    string
	dueAt  time.Time
	pool   string
	pad    string
}

// Status is a reading's status from when it was taken: ok inside its
// window, late outside it.
func Status(age string, dueAt, at time.Time) string {
	for _, a := range lifetable.Ages {
		if a.Key != age {
			continue
		}
		w := time.Duration(float64(a.Dur) * LateFraction)
		if at.Before(dueAt.Add(-w)) || at.After(dueAt.Add(w)) {
			return lifetable.StatusLate
		}
		return lifetable.StatusOK
	}
	return lifetable.StatusLate
}

// Read takes every reading whose window has opened (10% of its age before it
// is due). A reader that runs every 2 minutes thus takes the 1-hour reading
// inside its 6-minute window. It takes them 50 pools a call, oldest due
// first. A pool that CoinGecko does not return is stored as missing. When a
// token's bonding curve completes, the token is followed to its new pool.
// This reading and later readings come from there.
func (d *Deps) Read(ctx context.Context) error {
	now := d.now()
	var ageKeys []string
	var windowSecs []float64
	for _, a := range lifetable.Ages {
		ageKeys = append(ageKeys, a.Key)
		windowSecs = append(windowSecs, (time.Duration(float64(a.Dur)*LateFraction) - time.Minute).Seconds())
	}
	rows, err := d.DB.Query(ctx, `select o.launch_id, o.age, o.due_at, l.current_pool, l.launchpad_id
		from observations o join launches l on l.id = o.launch_id
		join (select unnest($3::text[]) age, unnest($4::float8[]) secs) w on w.age = o.age
		where o.status = 'due' and o.due_at - make_interval(secs => w.secs) <= $1 order by o.due_at limit $2`,
		now, ReadBatches*cg.MultiMax*2, ageKeys, windowSecs)
	if err != nil {
		return err
	}
	byPool := map[string][]due{}
	var order []string
	for rows.Next() {
		var x due
		if err := rows.Scan(&x.launch, &x.age, &x.dueAt, &x.pool, &x.pad); err != nil {
			rows.Close()
			return err
		}
		if _, ok := byPool[x.pool]; !ok {
			order = append(order, x.pool)
		}
		byPool[x.pool] = append(byPool[x.pool], x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	sol := d.solUSD(ctx, now)
	c := d.CG.For(readerLoop)
	for i := 0; i < len(order) && i/cg.MultiMax < ReadBatches; i += cg.MultiMax {
		batch := order[i:min(i+cg.MultiMax, len(order))]
		got, r, err := c.PoolsMulti(ctx, batch)
		if err != nil {
			return err
		}
		if len(got) == 0 && len(batch) >= 5 {
			// an answer with none of several pools asked is a failed read,
			// not fifty deaths; the readings stay due and are asked again
			// (a small batch goes on: a vanished pool needs two misses)
			return fmt.Errorf("pools/multi answered none of %d pools asked", len(batch))
		}
		at := d.now()
		// follow graduations to the new pool and read it in the same run
		moved := map[string]string{}
		var follow []string
		for _, addr := range batch {
			if p, ok := got[addr]; ok && p.Completed != nil && *p.Completed && p.MigratedTo != "" && p.MigratedTo != addr {
				moved[addr] = p.MigratedTo
				follow = append(follow, p.MigratedTo)
			}
		}
		var newer map[string]cg.Pool
		var newHash *string
		if len(follow) > 0 {
			nr, r2, err := c.PoolsMulti(ctx, follow)
			if err != nil && stopping(err) {
				return err
			}
			newer, newHash = nr, hashOf(r2)
		}
		for _, addr := range batch {
			dues := byPool[addr]
			p, ok := got[addr]
			hash := hashOf(r)
			graduated := false
			if to, mv := moved[addr]; mv {
				for _, x := range dues {
					if err := d.graduate(ctx, x, to, at); err != nil {
						return err
					}
				}
				graduated = true
				// the new pool when CoinGecko returns it; else (not indexed yet,
				// or not read) this reading keeps the old pool's answer
				if np, ok2 := newer[to]; ok2 {
					p, ok, hash, addr = np, true, newHash, to
				}
			}
			for _, x := range dues {
				if err := d.saveReading(ctx, x, addr, p, ok, graduated, at, hash, sol); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (d *Deps) saveReading(ctx context.Context, x due, addr string, p cg.Pool, ok, graduated bool, at time.Time, hash *string, sol float64) error {
	if !ok {
		// a pool not returned is asked for once more on the next run; only
		// a second miss is stored as missing (which counts as dead)
		tag, err := d.DB.Exec(ctx, `update observations set missed_at = $3
			where launch_id = $1 and age = $2 and status = 'due' and missed_at is null`, x.launch, x.age, at)
		if err != nil || tag.RowsAffected() > 0 {
			return err
		}
		_, err = d.DB.Exec(ctx, `update observations set observed_at = $3, status = 'missing', pool_address = $4, resp_hash = $5
			where launch_id = $1 and age = $2 and status = 'due'`, x.launch, x.age, at, addr, hash)
		return err
	}
	var reserveSOL *float64
	if p.ReserveUSD != nil && sol > 0 {
		v := *p.ReserveUSD / sol
		reserveSOL = &v
	}
	var wasGrad bool
	_ = d.DB.QueryRow(ctx, `select graduated_at is not null from launches where id = $1`, x.launch).Scan(&wasGrad)
	_, err := d.DB.Exec(ctx, `update observations set observed_at = $3, status = $4, pool_address = $5, price_usd = $6, reserve_usd = $7,
			reserve_sol = $8, volume_24h_usd = $9, swaps_24h = $10, graduated = $11, resp_hash = $12
		where launch_id = $1 and age = $2 and status = 'due'`,
		x.launch, x.age, at, Status(x.age, x.dueAt, at), addr, p.PriceUSD, p.ReserveUSD, reserveSOL, p.Volume24h, p.Swaps24h,
		graduated || wasGrad, hash)
	return err
}

// graduate records that x's token left its curve for pool to.
func (d *Deps) graduate(ctx context.Context, x due, to string, at time.Time) error {
	dex := GradVenue(x.pad)
	if dex == "" {
		dex = "unknown"
	}
	if _, err := d.DB.Exec(ctx, `insert into launch_pools (launch_id, pool_address, dex_id, role, created_at) values ($1, $2, $3, 'graduated', $4)
		on conflict do nothing`, x.launch, to, dex, at); err != nil {
		return err
	}
	if _, err := d.DB.Exec(ctx, `update launches set current_pool = $2, graduated_at = coalesce(graduated_at, $3) where id = $1`, x.launch, to, at); err != nil {
		return err
	}
	_, err := d.DB.Exec(ctx, `update observations set pool_address = $2 where launch_id = $1 and status = 'due'`, x.launch, to)
	return err
}

// solUSD is the latest stored SOL price on or before at (0 when none).
func (d *Deps) solUSD(ctx context.Context, at time.Time) float64 {
	var v float64
	_ = d.DB.QueryRow(ctx, `select coalesce((select usd::float8 from sol_price_daily where day <= $1::date order by day desc limit 1), 0)`, at).Scan(&v)
	return v
}
