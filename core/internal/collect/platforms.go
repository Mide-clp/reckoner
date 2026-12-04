package collect

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"time"
)

const platformsLoop = "lists.coins"

// CoinPlatforms reads, once a UTC day, every CoinGecko coin's platforms and
// keeps the ones on Solana with their mint (one call), so the report card
// counts trending coins and top gainers and losers on Solana only.
func (d *Deps) CoinPlatforms(ctx context.Context) error {
	day := d.now().Truncate(24 * time.Hour)
	var done int
	if err := d.DB.QueryRow(ctx, `select count(*) from coin_platform_reads where day = $1`, day).Scan(&done); err != nil || done > 0 {
		return err
	}
	r, err := d.CG.For(platformsLoop).Raw(ctx, "/coins/list", url.Values{"include_platform": {"true"}})
	if err != nil {
		return fmt.Errorf("coins list: %w", err)
	}
	var v []struct {
		ID        string             `json:"id"`
		Platforms map[string]*string `json:"platforms"`
	}
	if err := json.Unmarshal(r.Body, &v); err != nil {
		return fmt.Errorf("coins list: %w", err)
	}
	var ids, mints []string
	for _, x := range v {
		if m := x.Platforms["solana"]; x.ID != "" && m != nil && *m != "" {
			ids, mints = append(ids, x.ID), append(mints, *m)
		}
	}
	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `insert into coin_platforms (day, coin_id, solana_mint) select $1, i, m from unnest($2::text[], $3::text[]) as t(i, m)
		on conflict do nothing`, day, ids, mints); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `insert into coin_platform_reads (day, fetched_at, coins, solana, resp_hash) values ($1, $2, $3, $4, $5)`,
		day, d.now(), len(v), len(ids), hashOf(r)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
