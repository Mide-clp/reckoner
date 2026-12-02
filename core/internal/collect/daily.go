package collect

import (
	"context"
	"sync"
	"time"

	"github.com/mide-clp/half-life/core/internal/cg"
)

// SOLPrice stores SOL's daily price for the last 90 days (F6 reserve in SOL,
// F22 relative moves, F23 mood).
func (d *Deps) SOLPrice(ctx context.Context) error {
	ps, r, err := d.CG.For("sol.price").SOLDaily(ctx, 90)
	if err != nil {
		return err
	}
	today := d.now().Truncate(24 * time.Hour)
	for _, p := range ps {
		if !p.Day.Before(today) {
			continue // today's price is not a close yet
		}
		if _, err := d.DB.Exec(ctx, `insert into sol_price_daily (day, usd, resp_hash) values ($1, $2, $3)
			on conflict (day) do update set usd = excluded.usd, resp_hash = excluded.resp_hash`, p.Day, p.USD, hashOf(r)); err != nil {
			return err
		}
	}
	return nil
}

// Narratives snapshots the market value and volume of the kept sectors'
// categories (F22).
func (d *Deps) Narratives(ctx context.Context) error {
	cats, r, err := d.CG.For("narratives").Categories(ctx)
	if err != nil {
		return err
	}
	kept := map[string]bool{}
	for _, s := range Sectors {
		for _, c := range s.Cats {
			kept[c] = true
		}
	}
	at := d.now()
	day := at.Truncate(24 * time.Hour)
	for _, c := range cats {
		if !kept[c.ID] {
			continue
		}
		if _, err := d.DB.Exec(ctx, `insert into category_snapshots (day, category_id, name, market_cap, volume_24h, taken_at, resp_hash)
			values ($1, $2, $3, $4, $5, $6, $7) on conflict (day, category_id) do update set market_cap = excluded.market_cap,
			volume_24h = excluded.volume_24h, taken_at = excluded.taken_at, resp_hash = excluded.resp_hash`,
			day, c.ID, c.Name, c.MarketCap, c.Volume24h, at, hashOf(r)); err != nil {
			return err
		}
	}
	return nil
}

// Mood stores the day's market mood (F23): Fear and Greed, SOL's price and
// its 7-day change, and how many pools the sampler took the day before.
// Fear and Greed may be off the plan [VERIFY]; the row is written without it.
func (d *Deps) Mood(ctx context.Context) error {
	at := d.now()
	day := at.Truncate(24 * time.Hour)
	var hashes []string
	fg, r, err := d.CG.For("mood").FearGreed(ctx)
	if err != nil && stopping(err) {
		return err
	}
	if h := hashOf(r); h != nil && err == nil {
		hashes = append(hashes, *h)
	} else if err != nil {
		fg = nil
	}
	var sol, solWeek *float64
	_ = d.DB.QueryRow(ctx, `select (select usd::float8 from sol_price_daily where day < $1 order by day desc limit 1),
		(select usd::float8 from sol_price_daily where day <= $1::date - 8 order by day desc limit 1)`, day).Scan(&sol, &solWeek)
	var change *float64
	if sol != nil && solWeek != nil && *solWeek > 0 {
		v := *sol / *solWeek - 1
		change = &v
	}
	var pools int
	_ = d.DB.QueryRow(ctx, `select count(*) from launches where born_at >= $1 and born_at < $2`, day.Add(-24*time.Hour), day).Scan(&pools)
	_, err = d.DB.Exec(ctx, `insert into market_mood (day, fear_greed, sol_usd, sol_change_7d, new_pools, resp_hashes) values ($1, $2, $3, $4, $5, $6)
		on conflict (day) do update set fear_greed = excluded.fear_greed, sol_usd = excluded.sol_usd, sol_change_7d = excluded.sol_change_7d,
		new_pools = excluded.new_pools, resp_hashes = excluded.resp_hashes`, day, fg, sol, change, pools, orEmpty(hashes))
	return err
}

// Usage keeps the key's plan and monthly use for the collection page.
type Usage struct {
	mu   sync.Mutex
	last *cg.KeyUsage
	at   time.Time
}

// Read reads /key.
func (u *Usage) Read(ctx context.Context, d *Deps) error {
	k, _, err := d.CG.For("usage").Key(ctx)
	if err != nil {
		return err
	}
	u.mu.Lock()
	u.last, u.at = k, d.now()
	u.mu.Unlock()
	return nil
}

// Snapshot is the last reading for the API, or nil.
func (u *Usage) Snapshot() any {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.last == nil {
		return nil
	}
	return map[string]any{"plan": u.last.Plan, "rate_limit_per_minute": u.last.RateLimitRequestPerMinute,
		"monthly_credit": u.last.MonthlyCallCredit, "used_this_month": u.last.CurrentTotalMonthlyCalls,
		"left_this_month": u.last.CurrentRemainingMonthlyCalls, "read_at": u.at}
}
