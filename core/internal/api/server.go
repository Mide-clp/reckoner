// Package api serves Half-Life's read routes, the few admin writes and the
// static web app.
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/auth"
	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/half-life/core/internal/account"
	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/lifetable"
	"github.com/mide-clp/half-life/core/internal/model"
	"github.com/mide-clp/half-life/core/internal/publish"
)

// Settings are fixed at start.
type Settings struct {
	Mode        string // replay, live
	Kind        string // synthetic, recorded, live
	RecordedOn  string // YYYY-MM-DD for replay
	AdminToken  string
	WebDir      string
	EditionsDir string
	Secrets     []string        // values that must never appear in a response
	SecretsOf   func() []string // the same, read again for each response (key files change)
	SolanaRPC   string          // what the browser's Verify reads (public)
	Cluster     string          // mainnet-beta or devnet
	Fixtures    string
	TrustProxy  bool   // the server sits behind our own proxy (X-Forwarded-For)
	Domain      string // the site's host, named in the sign-in message
	DailyCalls  int    // the app's CoinGecko calls a UTC day, for the meter
}

// Erratum says a source failed.
type Erratum struct {
	Source      string    `json:"source"`
	FailedAt    time.Time `json:"failed_at"`
	FiguresAsOf time.Time `json:"figures_as_of"`
	Text        string    `json:"text"`
	StillWorks  string    `json:"still_works"`
}

// Hooks are what the server asks the rest of the core to do.
type Hooks struct {
	Freeze  func(ctx context.Context) (int, error)
	Anchor  func(ctx context.Context, id int) error
	Ops     func(ctx context.Context, admin bool) (any, error) // admin: with keys and error text
	Publish func(ctx context.Context) error                    // recount the tables now
	// Bags reads a signed-in wallet's holdings (F21); nil in replay mode.
	Bags func(ctx context.Context, wallet, visitor string) ([]cg.Holding, time.Time, error)
	// Trades reads a pasted wallet's latest trades (A10a); nil in replay mode.
	Trades func(ctx context.Context, wallet, visitor string) ([]cg.WalletTrade, time.Time, error)
	// Holdings reads a pasted wallet's balances (A10b); nil in replay mode.
	Holdings func(ctx context.Context, wallet, visitor string) ([]cg.Holding, time.Time, error)
}

// Server is the HTTP side of the core.
type Server struct {
	DB    *pgxpool.Pool
	S     Settings
	Hooks Hooks
	guard *auth.Guard
	lim   *Limiter
	acct  *account.Store

	mu      sync.RWMutex
	res     *publish.Result
	mctx    *model.Context
	erratum *Erratum
}

// New makes a server.
func New(db *pgxpool.Pool, s Settings, h Hooks) *Server {
	return &Server{DB: db, S: s, Hooks: h, guard: auth.Bearer(s.AdminToken), lim: NewLimiter(s.TrustProxy), acct: &account.Store{DB: db}}
}

// SetResult swaps in a newly published result and its context.
func (s *Server) SetResult(r *publish.Result, c *model.Context) {
	s.mu.Lock()
	s.res, s.mctx = r, c
	s.mu.Unlock()
}

// SetErratum records (or clears, with nil) a failed source.
func (s *Server) SetErratum(e *Erratum) {
	s.mu.Lock()
	s.erratum = e
	s.mu.Unlock()
}

func (s *Server) result() (*publish.Result, *model.Context) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.res, s.mctx
}

// Handler routes every request.
func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /healthz", s.healthz)
	m.HandleFunc("GET /api/meta", s.ready(s.meta))
	m.HandleFunc("GET /api/launchpads", s.ready(s.launchpads))
	m.HandleFunc("GET /api/launchpads/{id}", s.ready(s.launchpad))
	m.HandleFunc("GET /api/life-tables", s.ready(s.lifeTables))
	m.HandleFunc("GET /api/cohorts", s.ready(s.cohorts)) // copy-lint-ignore: an API path, not words a reader sees
	m.HandleFunc("GET /api/checks", s.ready(s.checks))
	m.HandleFunc("GET /api/deaths", s.ready(s.deaths))
	m.HandleFunc("GET /api/figures/{id}", s.ready(s.figure))
	m.HandleFunc("GET /api/pools", s.ready(s.pools))
	m.HandleFunc("GET /api/pools/{address}", s.ready(s.pool))
	m.HandleFunc("GET /api/narratives", s.ready(s.narratives))
	m.HandleFunc("GET /api/lists/card", s.listsCardHandler)
	m.HandleFunc("GET /api/lists/{id}", s.list)
	m.HandleFunc("GET /api/narratives/named", s.calls)
	m.HandleFunc("GET /api/narratives/solana", s.solanaView)
	m.HandleFunc("GET /api/wallet/{w}/listed-buys", s.listedBuys)
	m.HandleFunc("GET /api/wallet/{w}/narratives", s.walletNarratives)
	m.HandleFunc("GET /api/meter", s.meter)
	m.HandleFunc("GET /api/cards/{kind}/{id}", s.cardPNG)
	m.HandleFunc("GET /s/{kind}/{id}", s.sharePage)
	m.HandleFunc("GET /api/mood", s.ready(s.mood))
	m.HandleFunc("GET /api/buyers", s.ready(s.buyers))
	m.HandleFunc("GET /api/editions", s.editions)
	m.HandleFunc("GET /api/editions/{id}", s.edition)
	m.HandleFunc("GET /api/editions/{id}/dataset.json", s.editionDataset)
	m.HandleFunc("GET /api/editions/{id}/files/{name}", s.editionFile)
	m.HandleFunc("GET /api/editions/{id}/memo", s.editionMemo)
	m.HandleFunc("GET /api/pipeline", s.ready(s.pipeline))
	m.HandleFunc("GET /api/ops", s.ops)
	m.HandleFunc("POST /api/editions", s.write(s.freeze))
	m.HandleFunc("POST /api/editions/{id}/anchor", s.write(s.anchor))
	m.HandleFunc("POST /api/collect/pause", s.write(s.pause(true)))
	m.HandleFunc("POST /api/collect/resume", s.write(s.pause(false)))
	m.HandleFunc("GET /api/auth/nonce", s.authNonce)
	m.HandleFunc("POST /api/auth/verify", s.user(s.authVerify))
	m.HandleFunc("POST /api/auth/signout", s.user(s.authSignOut))
	m.HandleFunc("GET /api/me", s.me)
	m.HandleFunc("PUT /api/me/buyer-public", s.user(s.signedIn(s.setBuyerPublic)))
	m.HandleFunc("PUT /api/me/follows", s.user(s.signedIn(s.setFollows)))
	m.HandleFunc("DELETE /api/me", s.user(s.signedIn(s.deleteMe)))
	m.HandleFunc("GET /api/me/bags", s.ready(s.signedIn(s.bags)))
	m.HandleFunc("GET /card/launchpad/{file}", s.ready(s.cardLaunchpad))
	m.HandleFunc("GET /card/edition/{file}", s.ready(s.cardEdition))
	m.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "There is nothing at this address.")
	})
	m.Handle("/", spa(s.S.WebDir))
	return securityHeaders(s.fairUse(m))
}

func securityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		if !strings.HasPrefix(r.URL.Path, "/embed/") {
			w.Header().Set("X-Frame-Options", "DENY")
		}
		h.ServeHTTP(w, r)
	})
}

// ready answers 503 until the first tables are published.
func (s *Server) ready(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if res, _ := s.result(); res == nil {
			writeErr(w, http.StatusServiceUnavailable, "The tables are being counted. Try again in a minute.")
			return
		}
		h(w, r)
	}
}

// isAdmin is true for a request carrying the service operator's token.
func (s *Server) isAdmin(r *http.Request) bool {
	got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	return s.guard.Configured() && got != "" && s.guard.TokenMatches(got)
}

// write lets a request through only with the service operator's admin
// token. Readers' own changes go through user and signedIn instead.
func (s *Server) write(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.guard.Configured() {
			writeErr(w, http.StatusForbidden, "Writes are turned off on this copy.")
			return
		}
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if got == "" || !s.guard.TokenMatches(got) {
			writeErr(w, http.StatusUnauthorized, "This is the service operator's control; it needs the admin token.")
			return
		}
		h(w, r)
	}
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.DB.Ping(ctx); err != nil {
		http.Error(w, "database not answering", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}

// JSON writing, carried from crypto-research-harness core/internal/api
// (server.go writeJSON and writeErr, redact.go redactJSON).

func (s *Server) writeJSON(w http.ResponseWriter, code int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		b, _ = json.Marshal(map[string]any{"error": "could not encode the response"})
		code = http.StatusInternalServerError
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(append(s.redact(b), '\n'))
}

// redact is the last net under every response: credential-shaped query
// values, and the configured secret values themselves.
func (s *Server) redact(b []byte) []byte {
	out := clients.RedactText(string(b))
	secs := s.S.Secrets
	if s.S.SecretsOf != nil {
		secs = append(append([]string(nil), secs...), s.S.SecretsOf()...)
	}
	for _, sec := range secs {
		if len(sec) >= 8 {
			out = strings.ReplaceAll(out, sec, "REDACTED")
		}
	}
	return []byte(out)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	b, _ := json.Marshal(map[string]string{"error": msg})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(append(b, '\n'))
}

// spa serves the static web app: real files as they are, every other path
// the app shell so client routes resolve.
func spa(dir string) http.Handler {
	fs := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.Contains(p, "..") {
			http.NotFound(w, r)
			return
		}
		if p != "/" {
			if st, err := os.Stat(dir + p); err == nil && !st.IsDir() {
				fs.ServeHTTP(w, r)
				return
			}
			if st, err := os.Stat(dir + p + ".html"); err == nil && !st.IsDir() {
				http.ServeFile(w, r, dir+p+".html")
				return
			}
		}
		for _, f := range []string{"/200.html", "/index.html"} {
			if _, err := os.Stat(dir + f); err == nil {
				http.ServeFile(w, r, dir+f)
				return
			}
		}
		soon(w, p)
	})
}

// Choice is the page's floor and meaning of alive.
type Choice struct {
	Floor int
	Alive string
	Def   lifetable.Definition
}

func choice(r *http.Request) Choice {
	floor, _ := strconv.Atoi(r.URL.Query().Get("floor"))
	switch floor {
	case 1000, 5000, 25000:
	default:
		floor = 5000
	}
	alive := r.URL.Query().Get("alive")
	if alive != "trading" {
		alive = "liquid"
	}
	d, _ := lifetable.DefinitionByKey(lifetable.DefinitionFor(floor, alive))
	return Choice{Floor: floor, Alive: alive, Def: d}
}
