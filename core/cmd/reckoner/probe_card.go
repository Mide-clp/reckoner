//go:build tools

package main

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/reckoner/core/internal/reportcard"
)

// runProbeCard prints the recorder's measured first-appearance rate since
// it started and the report card so far, from the database only; no
// CoinGecko call. Prices are not printed for any single token.
func runProbeCard(ctx context.Context, cfg Config) error {
	db, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	now := time.Now().UTC()
	var start time.Time
	if err := db.QueryRow(ctx, `select min(fetched_at) from list_snapshots`).Scan(&start); err != nil {
		return err
	}
	hours := now.Sub(start).Hours()
	fmt.Printf("Recorder: %s to %s UTC (%.1f hours)\n\n", start.Format("2006-01-02 15:04"), now.Format("2006-01-02 15:04"), hours)
	fmt.Printf("%-22s %8s %8s %10s %14s %12s\n", "list", "seen", "counted", "per day", "after 1st hr", "per day*")
	rows, err := db.Query(ctx, `select case when a.list = 'top_gainers_losers' then a.side else a.list end, count(*),
		count(*) filter (where a.followed and (a.kind = 'pool' or exists (select 1 from coin_platforms p where p.coin_id = a.member))),
		count(*) filter (where a.followed and (a.kind = 'pool' or exists (select 1 from coin_platforms p where p.coin_id = a.member))
			and a.first_seen_at >= $1::timestamptz + interval '1 hour')
		from list_appearances a group by 1 order by 1`, start)
	if err != nil {
		return err
	}
	for rows.Next() {
		var row string
		var seen, counted, later int
		if err := rows.Scan(&row, &seen, &counted, &later); err != nil {
			rows.Close()
			return err
		}
		fmt.Printf("%-22s %8d %8d %10.0f %14d %12.0f\n", row, seen, counted, float64(counted)/hours*24, later, float64(later)/(hours-1)*24)
	}
	rows.Close()
	fmt.Println("\ncounted: Solana coins only for trending coins and gainers/losers; new pools the rule follows. *after the opening hour, whose first read finds a whole list new.")
	in, err := reportcard.Load(ctx, db, start, now)
	if err != nil {
		return err
	}
	fmt.Printf("\n%-22s %6s %16s %16s %16s %22s %12s | %6s %16s %8s\n", "row", "tokens", "1h mean (n)", "6h mean (n)", "24h mean (n)", "24h range", "gone", "comp", "comp 24h (n)", "draws")
	for _, r := range reportcard.Rows {
		x := in[r]
		cmp := reportcard.Compare(x.Tokens, x.Matched, x.Controls, 1)
		c := cmp.List
		cell := func(h reportcard.Horizon) string {
			if h.N == 0 {
				return "-"
			}
			s := fmt.Sprintf("%+.1f%% (%d)", h.Mean*100, h.N)
			if h.TooFew {
				s += "*"
			}
			return s
		}
		rng := "-"
		if c.HasRange {
			rng = fmt.Sprintf("%+.1f%% to %+.1f%%", c.Lo24*100, c.Hi24*100)
		}
		gone := "-"
		if c.GoneOf > 0 {
			gone = fmt.Sprintf("%d/%d", c.Gone, c.GoneOf)
		}
		draws := fmt.Sprintf("%v", x.Draws)
		fmt.Printf("%-22s %6d %16s %16s %16s %22s %12s | %6d %16s %s\n", r, c.Tokens, cell(c.At["1h"]), cell(c.At["6h"]), cell(c.At["24h"]), rng, gone,
			cmp.Control.Tokens, cell(cmp.Control.At["24h"]), draws)
	}
	fmt.Println("\n* fewer than 30: too few to judge. Means are of price changes from first appearance; gone: pool money under $1,000 or down 90% at any reading within 24 hours.")
	return nil
}
