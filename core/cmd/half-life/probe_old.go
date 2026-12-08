//go:build tools

package main

import (
	"context"
	"fmt"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/half-life/core/internal/app"
	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/collect"
)

// runProbeOld checks, before a backfill is built on it: does
// the megafilter still return pools born 7 and 30 days ago, dead ones
// included? It reads page 1 and a deep page of a half-hour window at each
// age on every venue and prints counts only (about 50 calls).
// Result: a pump.fun half-hour from 7 days earlier gives 184 pools. A live
// half-hour gives 650 to 2,400. Other venues give fewer. At 30 days, almost
// no pools come back. Thus the backfill is off. Run `half-life probe old`
// to check again.
func runProbeOld(ctx context.Context, cfg Config) error {
	if cfg.CGKey() == "" {
		return fmt.Errorf("the CoinGecko key file is empty or missing")
	}
	clients.UserAgent = app.UserAgent
	pc := clients.NewClients("")
	pc.HTTP.UserAgent = app.UserAgent
	c := cg.New(pc.HTTP, cfg.CGKey).For("probe")
	now := time.Now().UTC()
	for _, age := range []time.Duration{7 * 24 * time.Hour, 30 * 24 * time.Hour} {
		for _, v := range collect.Venues() {
			to := now.Add(-age).Truncate(30 * time.Minute)
			from := to.Add(-30 * time.Minute)
			for _, page := range []int{1, 5, 10, 15, 30} {
				w := cg.Window{Dex: v.Dex, From: from, To: to, Page: page}
				ps, n, _, err := c.Megafilter(ctx, w, now)
				if err != nil {
					fmt.Printf("%3.0fd %-18s page %d: error: %v\n", age.Hours()/24, v.Dex, page, err)
					continue
				}
				in, dead, mid, live, none, still := 0, 0, 0, 0, 0, 0
				for _, p := range ps {
					if p.CreatedAt == nil || p.CreatedAt.Before(from) || !p.CreatedAt.Before(to) {
						continue
					}
					in++
					switch {
					case p.ReserveUSD == nil:
						none++
					case *p.ReserveUSD < 1000:
						dead++
					case *p.ReserveUSD < 5000:
						mid++
					default:
						live++
					}
					if p.Swaps24h != nil && *p.Swaps24h > 0 {
						still++
					}
				}
				fmt.Printf("%3.0fd %-18s page %d: %2d on the page, %2d in the window; reserve <$1k %2d, $1k-5k %2d, >=$5k %2d, none %2d; trading %2d\n",
					age.Hours()/24, v.Dex, page, n, in, dead, mid, live, none, still)
			}
		}
	}
	return nil
}
