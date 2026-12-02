package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/loops"

	"github.com/mide-clp/half-life/core/internal/account"
	"github.com/mide-clp/half-life/core/internal/app"
	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/collect"
	"github.com/mide-clp/half-life/core/internal/editions"
)

// liveDeps are what live mode holds beyond the database.
type liveDeps struct {
	deps  *collect.Deps
	usage collect.Usage
}

func (l *liveDeps) keyUsage() any { return l.usage.Snapshot() }

// every runs fn now and then every d, recorded under name in loop_runs.
func (c *core) every(ctx context.Context, name string, d time.Duration, fn func(ctx context.Context) error) {
	c.running[name] = true
	loops.Go(ctx, name, func(ctx context.Context) {
		t := time.NewTicker(d)
		defer t.Stop()
		for {
			_ = loops.Run(ctx, c.db, name, time.Now, func() error { return fn(ctx) })
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	})
}

// daily runs fn once a day at hh:mm UTC (and at start when that slot was
// missed).
func (c *core) daily(ctx context.Context, name string, hh, mm int, fn func(ctx context.Context, now time.Time) error) {
	c.running[name] = true
	loops.Go(ctx, name, func(ctx context.Context) {
		loops.DailyAt(ctx, c.db, name, func(context.Context) (int, int, *time.Location) { return hh, mm, time.UTC }, nil, fn)
	})
}

// startLive starts the collection loops and the presses.
func (c *core) startLive(ctx context.Context) error {
	clients.UserAgent = app.UserAgent
	// the platform reads SOLANA_RPC_URL only; hand it the URL read from
	// SOLANA_RPC_URL_FILE until it reads the _FILE form itself (requested)
	if os.Getenv("SOLANA_RPC_URL") == "" && c.cfg.SolanaRPC != PublicMainnetRPC {
		_ = os.Setenv("SOLANA_RPC_URL", c.cfg.SolanaRPC)
	}
	pc := clients.NewClients("") // no snapshot store: Half-Life keeps fingerprints in responses
	pc.HTTP.UserAgent = app.UserAgent
	d := &collect.Deps{DB: c.db, CG: cg.New(pc.HTTP, c.cfg.CoinGeckoKey), RPC: pc.Solana}
	d.Wire()
	if err := d.Seed(ctx); err != nil {
		return err
	}
	c.live = &liveDeps{deps: d}

	c.daily(ctx, "launchpads.map", 0, 5, func(ctx context.Context, _ time.Time) error { return d.MapLaunchpads(ctx) })
	c.daily(ctx, "sol.price", 0, 15, func(ctx context.Context, _ time.Time) error { return d.SOLPrice(ctx) })
	c.daily(ctx, "narratives", 0, 20, func(ctx context.Context, _ time.Time) error { return d.Narratives(ctx) })
	c.daily(ctx, "mood", 0, 25, func(ctx context.Context, _ time.Time) error { return d.Mood(ctx) })
	c.every(ctx, "sampler", 10*time.Minute, d.Sample)
	c.every(ctx, "birth", 10*time.Minute, d.Births)
	c.every(ctx, "reader", 10*time.Minute, d.Read)
	c.every(ctx, "buyers", 10*time.Minute, d.Buys)
	c.every(ctx, "deaths", 30*time.Minute, d.Events)
	c.every(ctx, "usage", 15*time.Minute, func(ctx context.Context) error { return c.live.usage.Read(ctx, d) })
	c.every(ctx, "tables", 30*time.Minute, c.publishNow)
	acct := &account.Store{DB: c.db}
	c.daily(ctx, "retention", 0, 40, func(ctx context.Context, _ time.Time) error {
		n, err := acct.Retention(ctx, account.BuysKeep)
		if n > 0 {
			log.Printf("retention: %d early buys older than 45 days deleted", n)
		}
		return err
	})

	c.daily(ctx, "edition", 0, editions.FreezeMinute, func(ctx context.Context, now time.Time) error {
		if now.UTC().Weekday() != time.Monday {
			return nil
		}
		_, err := editions.Freeze(ctx, c.db, now, c.kind, c.cfg.EditionsDir)
		if err != nil && err != editions.ErrExists {
			return err
		}
		if c.cfg.AutoAnchor {
			c.anchorPending(ctx)
		}
		return nil
	})
	log.Printf("live: %d loops started", len(c.running))
	return nil
}
