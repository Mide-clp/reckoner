package main

import (
	"context"
	"log"
	"time"

	"github.com/mide-clp/longtail-platform/go/loops"

	"github.com/mide-clp/half-life/core/internal/editions"
)

// liveDeps are what live mode holds beyond the database.
type liveDeps struct{}

func (l *liveDeps) keyUsage() any                         { return nil }
func (l *liveDeps) publisherInfo(ctx context.Context) any { return nil }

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

// startLive starts the background loops.
func (c *core) startLive(ctx context.Context) error {
	c.live = &liveDeps{}
	c.every(ctx, "tables", 30*time.Minute, c.publishNow)
	c.running["edition"] = true
	loops.Go(ctx, "edition", func(ctx context.Context) {
		loops.DailyAt(ctx, c.db, "edition", func(context.Context) (int, int, *time.Location) { return 0, editions.FreezeMinute, time.UTC }, nil,
			func(ctx context.Context, now time.Time) error {
				if now.UTC().Weekday() != time.Monday {
					return nil
				}
				_, err := editions.Freeze(ctx, c.db, now, c.kind, c.cfg.EditionsDir)
				if err == editions.ErrExists {
					return nil
				}
				return err
			})
	})
	log.Printf("live: loops started")
	return nil
}
