package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/half-life/core/internal/api"
	"github.com/mide-clp/half-life/core/internal/app"
	"github.com/mide-clp/half-life/core/internal/collect"
	"github.com/mide-clp/half-life/core/internal/editions"
	"github.com/mide-clp/half-life/core/internal/model"
	"github.com/mide-clp/half-life/core/internal/proof"
	"github.com/mide-clp/half-life/core/internal/publish"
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
// no error text and no loop codes; the operator, with
// the admin token, gets all of it. Nothing here calls out per request: the
// publisher's balance is cached.
func (c *core) ops(ctx context.Context, admin bool) (any, error) {
	states, calls, err := collect.States(ctx, c.db, c.running)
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
	out := map[string]any{"paused": p.Paused, "paused_at": p.At,
		"loops": states, "calls_today": calls, "calls_ceiling": c.cfg.DailyCalls, "key": nil, "publisher": nil,
		"sampled_share": []any{}}
	if c.live != nil {
		if k := c.live.keyUsage(); k != nil {
			out["key"] = k
		}
	}
	pub, perr := c.publisher(ctx)
	if info := pub.info(ctx); info != nil {
		out["publisher"] = info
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
		return runSetup(ctx, cfg)
	}
	c := &core{cfg: cfg, db: db, running: map[string]bool{}, mode: "live", kind: "live"}
	c.asOf = func() time.Time { return time.Now().UTC() }
	settings := api.Settings{WebDir: cfg.WebDir, EditionsDir: cfg.EditionsDir, RecordsDir: cfg.RecordsDir, AdminToken: cfg.AdminToken, AdminWallets: cfg.AdminWallets,
		SolanaRPC: cfg.browserRPC(proof.Mainnet), Cluster: proof.Mainnet, SecretsOf: cfg.secrets,
		TrustProxy: cfg.TrustProxy, Domain: cfg.Domain, DailyCalls: cfg.DailyCalls}
	if cfg.PublisherKeyFile != "" {
		// its key file may still be empty: it is loaded when first used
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

	hooks := api.Hooks{
		Ops:     c.ops,
		Publish: c.publishNow,
		Freeze: func(ctx context.Context) (int, error) {
			return editions.Freeze(ctx, db, c.asOf(), c.kind, cfg.EditionsDir)
		},
	}
	if cfg.PublisherKeyFile != "" {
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
	if err := c.startLive(ctx); err != nil {
		return err
	}
	t0 := time.Now()
	if err := c.publishNow(ctx); err != nil {
		return fmt.Errorf("first count: %w", err)
	}
	log.Printf("tables counted in %s", time.Since(t0).Round(time.Millisecond))

	hs := &http.Server{Addr: cfg.Addr, Handler: c.srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sh, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = hs.Shutdown(sh)
	}()
	log.Printf("%s on %s", app.Name, cfg.Addr)
	if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// runSetup serves only the setup page until a CoinGecko key works, then
// returns ErrGoLive so main starts the app (no rebuild, nothing to run by
// hand). The database is already migrated. A new key is tried once with
// one /key read; a key CoinGecko refuses shows "Not accepted" until the
// key changes. A network failure is tried again on the next tick.
func runSetup(ctx context.Context, cfg Config) error {
	var mu sync.Mutex
	state := api.SetupMissing
	get := func() string { mu.Lock(); defer mu.Unlock(); return state }
	set := func(s string) { mu.Lock(); state = s; mu.Unlock() }
	hs := &http.Server{Addr: cfg.Addr, Handler: api.Setup(get), ReadHeaderTimeout: 10 * time.Second}
	switched := false
	go func() {
		defer func() {
			sh, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = hs.Shutdown(sh)
			cancel()
		}()
		t := time.NewTicker(keyWatch)
		defer t.Stop()
		refused := ""
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			key := loadConfig().CGKey()
			switch {
			case key == "":
				set(api.SetupMissing)
				continue
			case key == refused:
				continue
			}
			set(api.SetupChecking)
			switch err := tryKey(ctx, key); {
			case err == nil:
				switched = true
				log.Print(ErrGoLive)
				return
			case keyRefused(err):
				refused = key
				set(api.SetupRefused)
				log.Printf("setup: the CoinGecko key was not accepted")
			}
		}
	}()
	log.Printf("%s: waiting for the CoinGecko key; the setup page is on %s", app.Name, cfg.Addr)
	if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	if switched {
		return ErrGoLive
	}
	return nil
}

// tryKey is a test hook: one /key read with the key.
var tryKey = func(ctx context.Context, key string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	pc := clients.NewClients("")
	pc.HTTP.UserAgent = app.UserAgent
	_, err := clients.NewCoinGeckoPro(pc.HTTP, key).Key(ctx)
	return err
}

// keyRefused says CoinGecko turned the key down (never its error text).
func keyRefused(err error) bool {
	s := err.Error()
	return strings.Contains(s, "status 400") || strings.Contains(s, "status 401") || strings.Contains(s, "status 403")
}

func errText(err error) any {
	if err == nil {
		return nil
	}
	return err.Error()
}

// ErrGoLive ends the setup page when the CoinGecko key appears; main then
// starts the app.
var ErrGoLive = errors.New("the CoinGecko key is present; restarting in live mode")

// keyWatch is how often the setup page looks for the key.
var keyWatch = 30 * time.Second
