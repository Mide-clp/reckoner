package main

import (
	"context"
	"errors"
	"log"
	"os"
	"sync"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/loops"
	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/half-life/core/internal/account"
	"github.com/mide-clp/half-life/core/internal/app"
	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/collect"
	"github.com/mide-clp/half-life/core/internal/detector"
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
		// a restart does not bring a run forward: the loop waits out what
		// is left of its interval since the last run finished, so a day
		// with restarts spends no more calls than a day without
		last, ok := loops.LastFinished(ctx, c.db, name)
		if left := firstWait(last, ok, d, time.Now()); left > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(left):
			}
		}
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

// firstWait is how long a loop started now waits before its first run: what
// is left of its interval d since its last run finished; nothing when it
// has never run, when the interval has passed, or when the last run is
// stamped in the future.
func firstWait(last time.Time, known bool, d time.Duration, now time.Time) time.Duration {
	if !known {
		return 0
	}
	left := d - now.Sub(last)
	if left <= 0 || left > d {
		return 0
	}
	return left
}

// startLive starts the collection loops and the presses.
func (c *core) startLive(ctx context.Context) error {
	clients.UserAgent = app.UserAgent
	pc := clients.NewClients("") // no snapshot store: Half-Life keeps fingerprints in responses
	pc.HTTP.UserAgent = app.UserAgent
	// both keys are read from their files again before every use
	d := &collect.Deps{DB: c.db, CG: cg.New(pc.HTTP, c.cfg.CGKey), RPC: c.mainnetRPC, Chain: chainReader(c.cfg), DailyCalls: c.cfg.DailyCalls}
	d.Wire()
	if c.cfg.CGKey() == "" {
		log.Printf("live: the CoinGecko key file is empty or missing; the loops wait until it is filled")
	}
	bags := &collect.Bags{D: d, Salt: c.cfg.AdminToken}
	c.srv.Hooks.Trades = bags.Trades
	c.srv.Hooks.Holdings = bags.Holdings
	if err := d.Seed(ctx); err != nil {
		return err
	}
	// the launchpads found so far, until tonight's read
	if err := d.RefreshPads(ctx); err != nil {
		log.Printf("live: launchpad list: %v", err)
	}
	if err := d.Resplit(ctx); err != nil {
		log.Printf("live: launchpad slots: %v", err)
	}
	c.live = &liveDeps{deps: d}

	c.daily(ctx, "launchpads.map", 0, 5, func(ctx context.Context, _ time.Time) error { return d.MapLaunchpads(ctx) })
	c.daily(ctx, "sol.price", 0, 15, func(ctx context.Context, _ time.Time) error { return d.SOLPrice(ctx) })
	c.daily(ctx, "categories", 0, 10, func(ctx context.Context, _ time.Time) error { return d.Categories(ctx) })
	c.daily(ctx, "narratives", 0, 20, func(ctx context.Context, _ time.Time) error { return d.Narratives(ctx) })
	c.daily(ctx, "mood", 0, 25, func(ctx context.Context, _ time.Time) error { return d.Mood(ctx) })
	c.every(ctx, "discovery", 5*time.Minute, d.Discover)
	c.every(ctx, "birth", 10*time.Minute, func(ctx context.Context) error {
		if err := d.Holders(ctx); err != nil {
			return err
		}
		return d.Revisits(ctx)
	})
	c.every(ctx, "chain", 2*time.Minute, d.ChainReads)
	c.every(ctx, "reader", 2*time.Minute, func(ctx context.Context) error {
		if err := d.Read(ctx); err != nil {
			return err
		}
		return d.MovedTimes(ctx)
	})
	c.every(ctx, "lists", 15*time.Minute, d.SnapshotLists)
	c.every(ctx, "followups", 5*time.Minute, d.FollowUps)
	c.every(ctx, "controls", 15*time.Minute, d.DrawControls)
	c.daily(ctx, "lists.coins", 0, 3, func(ctx context.Context, _ time.Time) error { return d.CoinPlatforms(ctx) })
	c.every(ctx, "narratives.members", 30*time.Minute, d.Members)
	c.every(ctx, "narratives.history", 5*time.Minute, d.History)
	c.daily(ctx, "narratives.prices", 0, 35, func(ctx context.Context, _ time.Time) error { return d.CallPrices(ctx) })
	c.every(ctx, "narratives.detect", 30*time.Minute, func(ctx context.Context) error {
		err := detector.Run(ctx, c.db, time.Now(), detector.Defaults)
		if err != nil && !errors.Is(err, detector.ErrNotReady) {
			return err
		}
		_, err = detector.Outcomes(ctx, c.db, time.Now())
		return err
	})
	c.every(ctx, "panel", 30*time.Minute, d.Panel)
	// early buys are parked: d.Buys is not run
	// cause of death is parked too: no page
	// shows it, and it took its whole 1,000 calls a day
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

	// every day: freeze each complete cohort week that has no edition yet
	// (Monday's, or one missed while the service was down), each as of its
	// own Monday 00:30, then settle and send memos
	c.daily(ctx, "edition", 0, editions.FreezeMinute, func(ctx context.Context, now time.Time) error {
		ids, err := editions.Backlog(ctx, c.db, now, c.kind, c.cfg.EditionsDir)
		if len(ids) > 0 {
			log.Printf("editions frozen: %v", ids)
		}
		if err != nil {
			return err
		}
		if c.cfg.AutoAnchor {
			c.anchorPending(ctx)
		}
		return nil
	})
	// every day at 00:05: the record of the day before, its memo sent
	// when auto anchor is on and the publisher's balance pays for it
	c.daily(ctx, "lists.record", 0, 5, c.anchorDays)
	// a memo left in flight by a crash or restart is settled from Solana
	go c.settleMemos(ctx)
	log.Printf("live: %d loops started", len(c.running))
	return nil
}

// chainRPC gives a reader of Solana accounts for the RPC URL its file holds
// now, made again when the URL changed; nil while the file is empty.
func chainReader(cfg Config) func() *wallet.Client {
	var mu sync.Mutex
	var cl *wallet.Client
	var at string
	return func() *wallet.Client {
		u := cfg.RPC()
		mu.Lock()
		defer mu.Unlock()
		if u == "" {
			return nil
		}
		if cl == nil || u != at {
			cl, at = wallet.NewClient(u, nil), u
		}
		return cl
	}
}

// mainnetRPC is the platform's Solana client for the RPC URL its file
// holds now, made again when the URL changed. The platform reads the URL
// from SOLANA_RPC_URL only (SOLANA_RPC_URL_FILE is requested), so it is
// handed over through the environment while the client is made.
func (c *core) mainnetRPC() *clients.Solana {
	u := c.cfg.RPC()
	c.keyMu.Lock()
	defer c.keyMu.Unlock()
	if c.rpc != nil && u == c.rpcURL {
		return c.rpc
	}
	prev, had := os.LookupEnv("SOLANA_RPC_URL")
	_ = os.Setenv("SOLANA_RPC_URL", u)
	pc := clients.NewClients("")
	if had {
		_ = os.Setenv("SOLANA_RPC_URL", prev)
	} else {
		_ = os.Unsetenv("SOLANA_RPC_URL")
	}
	pc.HTTP.UserAgent = app.UserAgent
	c.rpc, c.rpcURL = pc.Solana, u
	return c.rpc
}
