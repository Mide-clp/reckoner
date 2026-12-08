//go:build tools

package main

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/half-life/core/internal/app"
	"github.com/mide-clp/half-life/core/internal/cg"
)

// runProbeBackfill checks if a later search finds old launches without bias.
// It uses a pump.fun half-hour that Half-Life followed live: 2 Dec 20:30 to
// 21:00 UTC, 100 pools, 97 dead after a day. It reads the megafilter for the
// same half-hour, up to 40 pages. It counts how many of our pools come back,
// with the dead ones apart. It also counts our dead pools that pools/multi
// does not answer for (one call, 30 pools). It prints counts only.
//
// Result: 40 pages give 798 pools created in the half-hour. 80 of our 100
// pools come back. All 3 that still trade come back, but only 77 of the 97
// dead ones. pools/multi answers for 30 of 30 dead pools. Thus a lookup by
// address finds a pool, but a search by launch time does not. A backfill
// misses about a fifth of the dead pools and overstates survival. Thus the
// backfill stays off.
func runProbeBackfill(ctx context.Context, cfg Config) error {
	if cfg.CGKey() == "" {
		return fmt.Errorf("the CoinGecko key file is empty or missing")
	}
	db, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	from := time.Date(2026, 12, 2, 20, 30, 0, 0, time.UTC)
	to := from.Add(30 * time.Minute)
	ours := map[string]bool{} // pool -> gone by a day
	rows, err := db.Query(ctx, `select lp.pool_address, coalesce(o.reserve_usd < 5000, true) from launches l
		join launch_pools lp on lp.launch_id = l.id and lp.role = 'first' and lp.dex_id = 'pump-fun'
		left join observations o on o.launch_id = l.id and o.age = '24h' and o.status in ('ok', 'late')
		where l.born_at >= $1 and l.born_at < $2`, from, to)
	if err != nil {
		return err
	}
	for rows.Next() {
		var p string
		var dead bool
		if rows.Scan(&p, &dead) == nil {
			ours[p] = dead
		}
	}
	rows.Close()
	clients.UserAgent = app.UserAgent
	pc := clients.NewClients("")
	pc.HTTP.UserAgent = app.UserAgent
	c := cg.New(pc.HTTP, cfg.CGKey).For("probe")
	now := time.Now().UTC()
	seen := map[string]bool{}
	inWindow, pages := 0, 0
	for page := 1; page <= 40; page++ {
		ps, n, _, err := c.Megafilter(ctx, cg.Window{Dex: "pump-fun", From: from, To: to, Page: page}, now)
		if err != nil {
			fmt.Printf("page %d: error: %v\n", page, err)
			break
		}
		pages++
		for _, p := range ps {
			if p.CreatedAt != nil && !p.CreatedAt.Before(from) && p.CreatedAt.Before(to) && !seen[p.Address] {
				seen[p.Address] = true
				inWindow++
			}
		}
		if n < 20 {
			break
		}
	}
	back, backDead, dead := 0, 0, 0
	var deadList []string
	for p, d := range ours {
		if d {
			dead++
			if len(deadList) < 30 {
				deadList = append(deadList, p)
			}
		}
		if seen[p] {
			back++
			if d {
				backDead++
			}
		}
	}
	fmt.Printf("window %s to %s UTC, pump.fun\n", from.Format("2 Jan 15:04"), to.Format("15:04"))
	fmt.Printf("megafilter now: %d pages, %d pools created in the window\n", pages, inWindow)
	fmt.Printf("ours: %d pools (%d gone by a day); found again: %d (%d of the gone, %d of the %d still trading)\n",
		len(ours), dead, back, backDead, back-backDead, len(ours)-dead)
	m, _, err := c.PoolsMulti(ctx, deadList)
	if err != nil {
		fmt.Printf("pools/multi: error: %v\n", err)
		return nil
	}
	fmt.Printf("pools/multi on %d of our gone pools: %d answered\n", len(deadList), len(m))
	return nil
}
