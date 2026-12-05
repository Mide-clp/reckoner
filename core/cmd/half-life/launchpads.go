package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/half-life/core/internal/app"
	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/collect"
	"github.com/mide-clp/half-life/core/internal/quota"
	"github.com/mide-clp/half-life/core/internal/store"
)

// runLaunchpads runs the daily launchpad read once now (CoinGecko's venue
// list, the launchpads built on shared venues, read on Solana), under the
// same ceilings as the loop, and prints each launchpad and its tokens.
func runLaunchpads(ctx context.Context, cfg Config) error {
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	clients.UserAgent = app.UserAgent
	pc := clients.NewClients("")
	pc.HTTP.UserAgent = app.UserAgent
	d := &collect.Deps{DB: db, CG: cg.New(pc.HTTP, cfg.CGKey), Chain: chainReader(cfg), DailyCalls: cfg.DailyCalls}
	d.Wire()
	if err := d.Seed(ctx); err != nil {
		return err
	}
	// over the map's ceiling, the launchpads on shared venues are still
	// told apart: that part reads Solana, not CoinGecko
	if err := d.MapLaunchpads(ctx); errors.Is(err, quota.ErrCeiling) {
		fmt.Println("the venue list was read today; telling shared venues apart only")
		if err := d.NameKeys(ctx); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	rows, err := db.Query(ctx, `select p.name, coalesce(p.origin, 'configured'), coalesce(p.active, true), coalesce(p.pools_day, -1),
			(select count(*) from launches l where l.launchpad_id = p.id)
		from launchpads p order by 5 desc, p.name`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name, origin string
		var active bool
		var day, n int
		if err := rows.Scan(&name, &origin, &active, &day, &n); err != nil {
			return err
		}
		fmt.Printf("%-28s %-11s active=%-5v new_last_day=%3d tokens=%d\n", name, origin, active, day, n)
	}
	return rows.Err()
}
