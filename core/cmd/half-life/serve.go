package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/half-life/core/internal/api"
	"github.com/mide-clp/half-life/core/internal/collect"
	"github.com/mide-clp/half-life/core/internal/editions"
	"github.com/mide-clp/half-life/core/internal/model"
	"github.com/mide-clp/half-life/core/internal/proof"
	"github.com/mide-clp/half-life/core/internal/publish"
	"github.com/mide-clp/half-life/core/internal/replay"
	"github.com/mide-clp/half-life/core/internal/store"
)

// core is the running service.
type core struct {
	cfg     Config
	db      *pgxpool.Pool
	srv     *api.Server
	mode    string
	kind    string
	asOf    func() time.Time
	running map[string]bool
	pubMu   sync.Mutex
	live    *liveDeps
	pub     *publisher
}

// publishNow counts the tables as of now and hands them to the API.
func (c *core) publishNow(ctx context.Context) error {
	c.pubMu.Lock()
	defer c.pubMu.Unlock()
	at := c.asOf()
	d, err := model.Load(ctx, c.db, at)
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}
	mc, err := model.LoadContext(ctx, c.db, at)
	if err != nil {
		return fmt.Errorf("read context: %w", err)
	}
	r := publish.Compute(d, c.kind)
	if err := publish.Save(ctx, c.db, r); err != nil {
		return fmt.Errorf("save: %w", err)
	}
	c.srv.SetResult(r, mc)
	return nil
}

func (c *core) ops(ctx context.Context) (any, error) {
	states, calls, err := collect.States(ctx, c.db, c.running, c.mode == "replay")
	if err != nil {
		return nil, err
	}
	var p struct {
		Paused bool
		At     *time.Time
	}
	_ = c.db.QueryRow(ctx, `select paused, paused_at from collect_state`).Scan(&p.Paused, &p.At)
	out := map[string]any{"mode": c.mode, "data_kind": c.kind, "paused": p.Paused, "paused_at": p.At,
		"loops": states, "calls_today": calls, "calls_ceiling": collect.TotalCeiling(), "key": nil, "publisher": nil,
		"sampled_share": []any{}}
	if c.live != nil {
		if k := c.live.keyUsage(); k != nil {
			out["key"] = k
		}
	}
	if pub := c.pub.info(ctx); pub != nil {
		out["publisher"] = pub
	}
	rows, err := c.db.Query(ctx, `select life_tables.launchpad_id, launchpads.name, sampled_share::float8 from life_tables
		join launchpads on launchpads.id = life_tables.launchpad_id
		where definition = 'liquid_5k' and cohort_from = (select max(cohort_from) from life_tables) order by n desc`)
	if err == nil {
		var shares []any
		for rows.Next() {
			var id, name string
			var s *float64
			if rows.Scan(&id, &name, &s) == nil {
				shares = append(shares, map[string]any{"launchpad": id, "name": name, "share": s})
			}
		}
		rows.Close()
		if shares != nil {
			out["sampled_share"] = shares
		}
	}
	return out, nil
}

func runServe(ctx context.Context, cfg Config) error {
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	c := &core{cfg: cfg, db: db, running: map[string]bool{}}
	settings := api.Settings{WebDir: cfg.WebDir, EditionsDir: cfg.EditionsDir, AdminToken: cfg.AdminToken, Fixtures: cfg.Fixtures,
		SolanaRPC: cfg.browserRPC(proof.Mainnet), Cluster: proof.Mainnet, Secrets: []string{cfg.CoinGeckoKey, cfg.AdminToken, cfg.SolanaRPC, rpcKey(cfg.SolanaRPC)},
		TrustProxy: cfg.TrustProxy, Domain: cfg.Domain}
	if cfg.CoinGeckoKey != "" {
		// a publisher signs only in live mode; replay never sends anything
		if c.pub, err = loadPublisher(ctx, cfg); err != nil {
			return err
		}
		if c.pub != nil {
			settings.Cluster, settings.SolanaRPC = c.pub.cluster, cfg.browserRPC(c.pub.cluster)
		}
	}

	if cfg.CoinGeckoKey == "" {
		set, err := replay.Find(cfg.Fixtures)
		if err != nil {
			return err
		}
		loaded, err := replay.Ensure(ctx, db, set)
		if err != nil {
			return fmt.Errorf("load recording: %w", err)
		}
		if loaded {
			log.Printf("replay: loaded the %s set recorded on %s", set.Manifest.Kind, set.Manifest.RecordedOn)
		}
		c.mode, c.kind = "replay", set.Manifest.Kind
		asOf := set.Manifest.AsOf
		c.asOf = func() time.Time { return asOf }
		settings.Mode, settings.Kind, settings.RecordedOn = "replay", set.Manifest.Kind, set.Manifest.RecordedOn
	} else {
		c.mode, c.kind = "live", "live"
		c.asOf = func() time.Time { return time.Now().UTC() }
		settings.Mode, settings.Kind = "live", "live"
	}

	hooks := api.Hooks{
		Ops:     c.ops,
		Publish: c.publishNow,
		Freeze: func(ctx context.Context) (int, error) {
			return editions.Freeze(ctx, db, c.asOf(), c.kind, cfg.EditionsDir)
		},
	}
	if c.pub != nil {
		hooks.Anchor = func(ctx context.Context, id int) error { return editions.Anchor(ctx, db, c.pub.pub, id) }
	}
	c.srv = api.New(db, settings, hooks)

	if c.mode == "live" {
		if err := c.startLive(ctx); err != nil {
			return err
		}
	}
	t0 := time.Now()
	if err := c.publishNow(ctx); err != nil {
		return fmt.Errorf("first count: %w", err)
	}
	log.Printf("tables counted in %s", time.Since(t0).Round(time.Millisecond))
	if c.mode == "replay" {
		ids, err := editions.Backlog(ctx, db, c.asOf(), c.kind, cfg.EditionsDir)
		if err != nil {
			log.Printf("editions: %v", err)
		} else if len(ids) > 0 {
			log.Printf("editions frozen from the recording: %v", ids)
		}
	}

	hs := &http.Server{Addr: cfg.Addr, Handler: c.srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sh, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = hs.Shutdown(sh)
	}()
	log.Printf("Half-Life %s mode on %s", c.mode, cfg.Addr)
	if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
