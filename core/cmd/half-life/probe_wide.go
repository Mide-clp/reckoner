//go:build tools

package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/half-life/core/internal/app"
	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/store"
)

// runProbeWide sizes a sweep of Solana pools by money before any loop runs it: how many Solana
// pools hold each amount of money (by the last page that still answers),
// and which sort orders the megafilter takes, beside Half-Life's own calls
// yesterday and today. It prints counts and field names only.
func runProbeWide(ctx context.Context, cfg Config) error {
	if cfg.CGKey() == "" {
		return fmt.Errorf("the CoinGecko key file is empty or missing")
	}
	clients.UserAgent = app.UserAgent
	pc := clients.NewClients("")
	pc.HTTP.UserAgent = app.UserAgent
	c := cg.New(pc.HTTP, cfg.CGKey).For("probe")
	calls := 0
	if k, _, err := c.Key(ctx); err == nil {
		calls++
		fmt.Printf("== key: %d a minute, %d of %d used this month\n", k.RateLimitRequestPerMinute, k.CurrentTotalMonthlyCalls, k.MonthlyCallCredit)
	}
	if cfg.DatabaseURL != "" {
		if db, err := store.Open(ctx, cfg.DatabaseURL); err == nil {
			var today, yday int
			_ = db.QueryRow(ctx, `select coalesce(sum(calls) filter (where day = (now() at time zone 'utc')::date), 0),
				coalesce(sum(calls) filter (where day = (now() at time zone 'utc')::date - 1), 0)
				from api_calls where host like 'coingecko-%' and host <> 'coingecko-app'`).Scan(&today, &yday)
			fmt.Printf("== Half-Life's loops: %d calls yesterday (UTC), %d today so far\n", yday, today)
			db.Close()
		}
	}
	// sort orders
	for _, s := range []string{"pool_created_at_asc", "reserve_in_usd_desc", "h24_volume_usd_desc", "pool_created_at_desc"} {
		_, n, r, err := c.MegafilterSweep(ctx, cg.Sweep{Floor: 10000, Sort: s, Page: 1})
		calls++
		if err != nil {
			fmt.Printf("== sort %s: error %v\n", s, err)
			continue
		}
		fmt.Printf("== sort %s: %d pools on page 1\n", s, n)
		if s == "pool_created_at_asc" && r != nil {
			fmt.Printf("   fields: %s\n", strings.Join(paths(r.Body), " "))
		}
	}
	// how deep the list goes: the last page with a full answer, by doubling then halving
	for _, floor := range []float64{1000, 5000, 10000, 50000} {
		has := func(p int) bool {
			_, n, _, err := c.MegafilterSweep(ctx, cg.Sweep{Floor: floor, Page: p})
			calls++
			return err == nil && n > 0
		}
		lo, hi := 1, 2
		for has(hi) && hi < 4096 {
			lo, hi = hi, hi*2
		}
		for hi-lo > 1 {
			m := (lo + hi) / 2
			if has(m) {
				lo = m
			} else {
				hi = m
			}
		}
		fmt.Printf("== reserve >= $%.0f: %d pages answer (about %d pools)\n", floor, lo, lo*cg.PageSize)
	}
	fmt.Printf("calls: %d\n", calls)
	return nil
}
