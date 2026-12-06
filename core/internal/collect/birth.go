package collect

import (
	"context"
	"time"

	"github.com/mide-clp/half-life/core/internal/cg"
)

// Holder count settings.
const (
	birthLoop = "birth"
	// HoldersFloor: a token's holder count is read once, after its 1-hour
	// reading, when its pool then holds this much or more. A token below it
	// has all but stopped trading and has no holders worth counting.
	HoldersFloor  = 5000
	HoldersPerRun = 60
	holdersWindow = 6 * time.Hour
)

// Holders reads token info (holder count, the ten largest holders' share,
// name, listing, sectors) for every launch whose pool held HoldersFloor or
// more at its 1-hour reading, newest first.
func (d *Deps) Holders(ctx context.Context) error {
	now := d.now()
	rows, err := d.DB.Query(ctx, `select l.id, l.base_mint from launches l join observations o on o.launch_id = l.id and o.age = '1h'
		where l.holders_read_at is null and o.status in ('ok', 'late') and o.reserve_usd >= $1 and o.observed_at > $2
		order by l.born_at desc limit $3`, HoldersFloor, now.Add(-holdersWindow), HoldersPerRun)
	if err != nil {
		return err
	}
	type todo struct {
		id   int64
		mint string
	}
	var list []todo
	for rows.Next() {
		var t todo
		if err := rows.Scan(&t.id, &t.mint); err != nil {
			rows.Close()
			return err
		}
		list = append(list, t)
	}
	rows.Close()
	c := d.CG.For(birthLoop)
	for _, t := range list {
		info, _, err := c.TokenInfo(ctx, t.mint)
		if err != nil && stopping(err) {
			return err
		}
		at := d.now()
		if info == nil {
			if _, err := d.DB.Exec(ctx, `update launches set holders_read_at = $2 where id = $1`, t.id, at); err != nil {
				return err
			}
			continue
		}
		var top *float64
		if info.Top10Pct != nil {
			v := *info.Top10Pct / 100
			top = &v
		}
		if _, err := d.DB.Exec(ctx, `update launches set holders = $2, holders_top10 = $3 where id = $1`, t.id, info.Holders, top); err != nil {
			return err
		}
		if err := saveInfo(ctx, d, t.id, info, at, "holders_read_at"); err != nil {
			return err
		}
		if err := saveSectors(ctx, d.DB, t.id, info.Categories, at); err != nil {
			return err
		}
	}
	return nil
}

// saveInfo stores what token info says (listing, name, symbol) and when it
// was read, in column readCol. A listing keeps the time it was first seen.
func saveInfo(ctx context.Context, d *Deps, id int64, info *cg.TokenInfo, at time.Time, readCol string) error {
	var coin *string
	if info.CoinGeckoID != "" {
		coin = &info.CoinGeckoID
	}
	_, err := d.DB.Exec(ctx, `update launches set `+readCol+` = $2, coingecko_coin_id = coalesce(coingecko_coin_id, $3),
		listed_at = case when $3::text is not null then coalesce(listed_at, $2) else listed_at end,
		name = case when $4 = '' then name else $4 end, symbol = case when $5 = '' then symbol else $5 end where id = $1`,
		id, at, coin, info.Name, info.Symbol)
	return err
}

// Revisit settings: CoinGecko lists a token days after
// its launch, if ever, and its categories come later still, so token info
// read early is mostly empty. Launches still alive at their 7-day
// reading (a few percent) are read once more.
const (
	RevisitPerRun = 40
	revisitFloor  = 1000 // the lowest table floor
)

// Revisits reads token info again for launches alive at their 7-day
// reading (above the lowest floor, or still trading) and stores the
// listing and sectors with the time they were read.
func (d *Deps) Revisits(ctx context.Context) error {
	now := d.now()
	rows, err := d.DB.Query(ctx, `select l.id, l.base_mint from launches l join observations o on o.launch_id = l.id and o.age = '7d'
		where l.revisit_read_at is null and l.born_at > $1 and o.status = 'ok'
			and (o.reserve_usd >= $2 or o.swaps_24h > 0)
		order by l.born_at limit $3`, now.AddDate(0, 0, -30), revisitFloor, RevisitPerRun)
	if err != nil {
		return err
	}
	type todo struct {
		id   int64
		mint string
	}
	var list []todo
	for rows.Next() {
		var t todo
		if err := rows.Scan(&t.id, &t.mint); err != nil {
			rows.Close()
			return err
		}
		list = append(list, t)
	}
	rows.Close()
	c := d.CG.For(birthLoop)
	for _, t := range list {
		info, _, err := c.TokenInfo(ctx, t.mint)
		if err != nil && stopping(err) {
			return err
		}
		at := d.now()
		if info == nil {
			if _, err := d.DB.Exec(ctx, `update launches set revisit_read_at = $2 where id = $1`, t.id, at); err != nil {
				return err
			}
			continue
		}
		if err := saveInfo(ctx, d, t.id, info, at, "revisit_read_at"); err != nil {
			return err
		}
		if err := saveSectors(ctx, d.DB, t.id, info.Categories, at); err != nil {
			return err
		}
	}
	return nil
}
