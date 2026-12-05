//go:build tools

package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/half-life/core/internal/app"
	"github.com/mide-clp/half-life/core/internal/cg"
)

// runProbeBuyers finds wallets that bought a token on today's Trending on
// Solana list, to try the wallet paste (A10a) on real ones: one trades call
// for each of the day's first two trending pools. The wallets are written to
// a file only this container can read and never printed.
func runProbeBuyers(ctx context.Context, cfg Config, out string) error {
	if cfg.CGKey() == "" {
		return fmt.Errorf("the CoinGecko key file is empty or missing")
	}
	db, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	rows, err := db.Query(ctx, `select member from list_appearances where list = 'trending_pools' and kind = 'pool' and day = current_date order by first_seen_at limit 2`)
	if err != nil {
		return err
	}
	var pools []string
	for rows.Next() {
		var p string
		if rows.Scan(&p) == nil {
			pools = append(pools, p)
		}
	}
	rows.Close()
	clients.UserAgent = app.UserAgent
	pc := clients.NewClients("")
	pc.HTTP.UserAgent = app.UserAgent
	c := cg.New(pc.HTTP, cfg.CGKey).For("probe")
	now := time.Now().UTC()
	seen := map[string]bool{}
	var ws []string
	for _, p := range pools {
		ts, _, err := c.TradesBetween(ctx, p, now.Add(-2*time.Hour), now)
		if err != nil {
			return err
		}
		for _, t := range ts {
			if t.Kind == "buy" && t.Wallet != "" && !seen[t.Wallet] && len(ws) < 5 {
				seen[t.Wallet] = true
				ws = append(ws, t.Wallet)
			}
		}
	}
	if err := os.WriteFile(out, []byte(strings.Join(ws, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	fmt.Printf("%d pools read, %d buyer wallets written\n", len(pools), len(ws))
	return nil
}
