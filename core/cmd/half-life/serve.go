package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"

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
	goLive  func() // ends the process so it restarts in live mode
	cfg     Config
	db      *pgxpool.Pool
	srv     *api.Server
	mode    string
	kind    string
	asOf    func() time.Time
	running map[string]bool
	pubMu   sync.Mutex
	live    *liveDeps
	keyMu   sync.Mutex // guards pub, pubSum, rpc, rpcURL
	pub     *publisher
	pubSum  [32]byte
	rpc     *clients.Solana
	rpcURL  string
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

// ops is the collection page's status. A reader gets no key presence,
// no error text and no plan codes (review finding 16); the operator, with
// the admin token, gets all of it. Nothing here calls out per request: the
// publisher's balance is cached.
func (c *core) ops(ctx context.Context, admin bool) (any, error) {
	states, calls, err := collect.States(ctx, c.db, c.running, c.mode == "replay")
	if err != nil {
		return nil, err
	}
	if !admin {
		states = collect.ForReaders(states)
	}
	var p struct {
		Paused bool
		At     *time.Time
	}
	_ = c.db.QueryRow(ctx, `select paused, paused_at from collect_state`).Scan(&p.Paused, &p.At)
	out := map[string]any{"mode": c.mode, "data_kind": c.kind, "paused": p.Paused, "paused_at": p.At,
		"loops": states, "calls_today": calls, "calls_ceiling": c.cfg.DailyCalls, "key": nil, "publisher": nil,
		"sampled_share": []any{}}
	if c.live != nil {
		if k := c.live.keyUsage(); k != nil {
			out["key"] = k
		}
	}
	// replay anchors nothing: no publisher key is made and no RPC is
	// called for a reader's request
	var pub *publisher
	var perr error
	if c.mode != "replay" {
		pub, perr = c.publisher(ctx)
		if info := pub.info(ctx); info != nil {
			out["publisher"] = info
		}
	}
	// which keys this copy has now (never their values), for the operator
	if admin {
		out["keys"] = map[string]any{"coingecko": c.cfg.CGKey() != "", "rpc_configured": c.cfg.RPC() != PublicMainnetRPC,
			"publisher": pub != nil, "publisher_error": errText(perr)}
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
	if err := cfg.ensureAdminToken(); err != nil {
		return fmt.Errorf("admin token: %w", err)
	}
	if !cfg.Live() {
		// replay writes its editions apart, so live editions never meet them
		cfg.EditionsDir = filepath.Join(cfg.EditionsDir, "replay")
	}
	c := &core{cfg: cfg, db: db, running: map[string]bool{}}
	settings := api.Settings{WebDir: cfg.WebDir, EditionsDir: cfg.EditionsDir, AdminToken: cfg.AdminToken, Fixtures: cfg.Fixtures,
		SolanaRPC: cfg.browserRPC(proof.Mainnet), Cluster: proof.Mainnet, SecretsOf: cfg.secrets,
		TrustProxy: cfg.TrustProxy, Domain: cfg.Domain, DailyCalls: cfg.DailyCalls}
	if cfg.Live() && cfg.PublisherKeyFile != "" {
		// a publisher signs only in live mode; replay never sends anything.
		// Its key file may still be empty: it is loaded when first used.
		switch cfg.Cluster {
		case proof.Localnet, proof.Devnet, proof.Mainnet:
			settings.Cluster, settings.SolanaRPC = cfg.Cluster, cfg.browserRPC(cfg.Cluster)
		default:
			return fmt.Errorf("PUBLISHER_KEY_FILE is set but HALFLIFE_CLUSTER is %q; set localnet, devnet or mainnet-beta", cfg.Cluster)
		}
		if p, err := c.publisher(ctx); err != nil {
			log.Printf("publisher: %v (it is tried again before each memo)", err)
		} else if p == nil {
			log.Printf("publisher: the key file is empty or missing; editions wait unanchored until it is filled")
		}
	}

	if !cfg.Live() {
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
	if c.mode == "live" && cfg.PublisherKeyFile != "" {
		hooks.Anchor = func(ctx context.Context, id int) error {
			p, err := c.publisher(ctx)
			if err != nil {
				return err
			}
			if p == nil {
				return errors.New("the publisher key file is empty or missing")
			}
			return editions.Anchor(ctx, db, p.pub, id)
		}
	}
	c.srv = api.New(db, settings, hooks)

	if c.mode == "live" {
		// live rows never mix with a loaded recording: a recording (never
		// live data) is cleared when the key has appeared
		if cleared, err := store.ClearRecording(ctx, db); err != nil {
			return err
		} else if cleared {
			log.Printf("live: the CoinGecko key is present; the loaded recording was cleared and collection starts")
		}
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
	switched := false
	c.goLive = func() {
		switched = true
		sh, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = hs.Shutdown(sh)
	}
	if c.mode == "replay" {
		go c.watchForKey(ctx)
	}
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
	if switched {
		return ErrGoLive
	}
	return nil
}

func errText(err error) any {
	if err == nil {
		return nil
	}
	return err.Error()
}

// ErrGoLive ends a replay process when the CoinGecko key appears; the
// container restarts it in live mode (no rebuild).
var ErrGoLive = errors.New("the CoinGecko key is present; restarting in live mode")

// keyWatch is how often a replay copy looks for the key.
var keyWatch = 30 * time.Second

// watchForKey checks for the key every keyWatch while in replay mode.
func (c *core) watchForKey(ctx context.Context) {
	t := time.NewTicker(keyWatch)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if c.cfg.Live() {
				log.Print(ErrGoLive)
				c.goLive()
				return
			}
		}
	}
}
