package collect

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/mide-clp/half-life/core/internal/cg"
)

// followLoop takes the readings after a first appearance on a list (A2).
const followLoop = "followups"

// CoinsPerCall is how many coin ids one simple price call carries.
const CoinsPerCall = 250

// FollowUps takes every follow-up reading whose time has come: pools 50 to
// a pools/multi call, coins 250 to a simple price call. A reading taken
// within 10% of its horizon is ok, later is late; a pool CoinGecko does
// not return is missing. A reading more than a day overdue is given up as
// missing, so a long outage never piles up calls.
func (d *Deps) FollowUps(ctx context.Context) error {
	now := d.now()
	for _, t := range []string{"followups", "control_followups"} {
		if _, err := d.DB.Exec(ctx, `update `+t+` set status = 'missing', observed_at = $1
			where status = 'due' and due_at < $1::timestamptz - interval '1 day'`, now); err != nil {
			return err
		}
	}
	// listed tokens' readings, and their comparison pools' (A3)
	rows, err := d.DB.Query(ctx, `select * from (
		select 'followups' t, f.appearance_id, f.horizon, f.due_at, a.kind, a.member from followups f
			join list_appearances a on a.id = f.appearance_id where f.status = 'due' and f.due_at <= $1
		union all
		select 'control_followups', f.appearance_id, f.horizon, f.due_at, 'pool', c.pool from control_followups f
			join controls c on c.appearance_id = f.appearance_id where f.status = 'due' and f.due_at <= $1) x order by due_at limit 5000`, now)
	if err != nil {
		return err
	}
	type due struct {
		table   string
		app     int64
		horizon string
		at      time.Time
	}
	pools, coins := map[string][]due{}, map[string][]due{}
	var poolOrder, coinOrder []string
	for rows.Next() {
		var x due
		var kind, member string
		if err := rows.Scan(&x.table, &x.app, &x.horizon, &x.at, &kind, &member); err != nil {
			rows.Close()
			return err
		}
		if kind == "pool" {
			if _, ok := pools[member]; !ok {
				poolOrder = append(poolOrder, member)
			}
			pools[member] = append(pools[member], x)
		} else {
			if _, ok := coins[member]; !ok {
				coinOrder = append(coinOrder, member)
			}
			coins[member] = append(coins[member], x)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	c := d.CG.For(followLoop)
	save := func(xs []due, at time.Time, ok bool, price, reserve, vol, mcap *float64, swaps *int, hash *string) error {
		for _, x := range xs {
			st := "missing"
			if ok {
				st = followStatus(x.horizon, x.at, at)
			}
			if _, err := d.DB.Exec(ctx, `update `+x.table+` set status = $3, observed_at = $4, price_usd = $5, reserve_usd = $6, volume_24h = $7,
					market_cap = $8, swaps_24h = $9, resp_hash = $10 where appearance_id = $1 and horizon = $2 and status = 'due'`,
				x.app, x.horizon, st, at, price, reserve, vol, mcap, swaps, hash); err != nil {
				return err
			}
		}
		return nil
	}
	for i := 0; i < len(poolOrder); i += cg.MultiMax {
		batch := poolOrder[i:min(i+cg.MultiMax, len(poolOrder))]
		got, r, err := c.PoolsMulti(ctx, batch)
		if err != nil {
			return err
		}
		if len(got) == 0 && len(batch) >= 5 {
			return fmt.Errorf("pools/multi answered none of %d pools asked", len(batch))
		}
		at := d.now()
		for _, a := range batch {
			p, ok := got[a]
			if err := save(pools[a], at, ok, p.PriceUSD, p.ReserveUSD, p.Volume24h, nil, p.Swaps24h, hashOf(r)); err != nil {
				return err
			}
		}
	}
	for i := 0; i < len(coinOrder); i += CoinsPerCall {
		batch := coinOrder[i:min(i+CoinsPerCall, len(coinOrder))]
		r, err := c.Raw(ctx, "/simple/price", url.Values{"ids": {strings.Join(batch, ",")}, "vs_currencies": {"usd"},
			"include_market_cap": {"true"}, "include_24hr_vol": {"true"}})
		if err != nil {
			return err
		}
		var v map[string]struct {
			USD  *float64 `json:"usd"`
			MCap *float64 `json:"usd_market_cap"`
			Vol  *float64 `json:"usd_24h_vol"`
		}
		if err := json.Unmarshal(r.Body, &v); err != nil {
			return fmt.Errorf("simple price: %w", err)
		}
		at := d.now()
		for _, id := range batch {
			p, ok := v[id]
			ok = ok && p.USD != nil
			if err := save(coins[id], at, ok, p.USD, nil, p.Vol, p.MCap, nil, hashOf(r)); err != nil {
				return err
			}
		}
	}
	return nil
}

// followStatus is ok when the reading is within 10% of its horizon after
// it was due, late after that.
func followStatus(horizon string, dueAt, at time.Time) string {
	for _, h := range Horizons {
		if h.Key == horizon {
			if at.Sub(dueAt) <= time.Duration(float64(h.Dur)*LateFraction) {
				return "ok"
			}
			return "late"
		}
	}
	return "late"
}
