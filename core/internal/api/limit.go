package api

import (
	"encoding/json"
	"errors"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/half-life/core/internal/collect"
	"github.com/mide-clp/half-life/core/internal/quota"
)

// Fair use: per-visitor token buckets. Readers share the service;
// one visitor's burst never takes it from the others. Nothing a reader
// asks for calls CoinGecko or the RPC, so the buckets guard the server,
// not the keys.

// Rate is a bucket's refill per minute and its size.
type Rate struct {
	PerMinute float64
	Burst     float64
}

// Rates by class.
var Rates = map[string]Rate{
	"read": {PerMinute: 120, Burst: 60}, // pages, tables, figures, embeds
	"file": {PerMinute: 20, Burst: 10},  // edition files and datasets
	"auth": {PerMinute: 10, Burst: 10},  // sign-in and account changes
	"bags": {PerMinute: 6, Burst: 10},   // My bags and wallet look-ups; the daily per-visitor limit is the real guard
}

type bucket struct {
	tokens float64
	at     time.Time
}

// Limiter holds a bucket per visitor and class.
type Limiter struct {
	mu         sync.Mutex
	b          map[string]*bucket
	now        func() time.Time
	trustProxy bool
	sweep      time.Time
}

// NewLimiter makes a limiter. trustProxy reads the client address from the
// last X-Forwarded-For entry (the one our own proxy added).
func NewLimiter(trustProxy bool) *Limiter {
	return &Limiter{b: map[string]*bucket{}, now: time.Now, trustProxy: trustProxy}
}

// Client is r's visitor address.
func (l *Limiter) Client(r *http.Request) string {
	if l.trustProxy {
		if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
			parts := strings.Split(xf, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// Take spends one token of class for r; it answers how long to wait when
// the bucket is empty.
func (l *Limiter) Take(r *http.Request, class string) (bool, time.Duration) {
	rate, ok := Rates[class]
	if !ok {
		rate = Rates["read"]
	}
	key := class + "|" + l.Client(r)
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.sweep) > 5*time.Minute {
		for k, b := range l.b {
			if now.Sub(b.at) > 10*time.Minute {
				delete(l.b, k)
			}
		}
		l.sweep = now
	}
	b := l.b[key]
	if b == nil {
		b = &bucket{tokens: rate.Burst, at: now}
		l.b[key] = b
	}
	b.tokens = math.Min(rate.Burst, b.tokens+now.Sub(b.at).Minutes()*rate.PerMinute)
	b.at = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	wait := time.Duration((1 - b.tokens) / rate.PerMinute * float64(time.Minute))
	return false, wait
}

// classOf sorts a request into a bucket class; "" is not limited.
func classOf(r *http.Request) string {
	p := r.URL.Path
	switch {
	case p == "/healthz":
		return ""
	case strings.HasPrefix(p, "/api/wallet/"):
		return "bags"
	case strings.HasPrefix(p, "/api/auth/") || strings.HasPrefix(p, "/api/me") && r.Method != http.MethodGet:
		return "auth"
	case strings.HasPrefix(p, "/api/editions/") && (strings.Contains(p, "/files/") || strings.HasSuffix(p, "/dataset.json")):
		return "file"
	case strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/card/") || strings.HasPrefix(p, "/embed/"):
		return "read"
	}
	return "" // the static app is cheap and cached
}

// fairUse wraps h with the limiter. Requests with the operator's admin
// token are not limited.
func (s *Server) fairUse(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		class := classOf(r)
		if class == "" || s.lim == nil || s.isAdmin(r) {
			h.ServeHTTP(w, r)
			return
		}
		if ok, wait := s.lim.Take(r, class); !ok {
			secs := int(math.Ceil(wait.Seconds()))
			w.Header().Set("Retry-After", strconv.Itoa(max(secs, 1)))
			writeErr(w, http.StatusTooManyRequests, msgLater)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// SetLimiterClock replaces l's clock (tests).
func SetLimiterClock(l *Limiter, now func() time.Time) { l.now = now }

func seconds(n int) string {
	if n == 1 {
		return "1 second"
	}
	return strconv.Itoa(n) + " seconds"
}

// What a visitor is told at a limit: one short neutral line, never a
// budget, a count or a provider. The limits themselves stay here.
const (
	msgDaily = "You've reached today's limit for wallet checks."
	msgLater = "Try again later."
	// a reader who is not signed in, at the day's wallet checks
	msgSignIn = "You've reached today's limit for wallet checks. Sign in for up to 25 a day."
)

// writeLimit answers a daily limit: the sentence, and resets_at, the next
// 00:00 UTC, which the page shows in the reader's own time.
func writeLimit(w http.ResponseWriter, msg string, now time.Time) {
	u := now.UTC()
	next := time.Date(u.Year(), u.Month(), u.Day()+1, 0, 0, 0, 0, time.UTC)
	b, _ := json.Marshal(map[string]string{"error": msg, "resets_at": next.Format(time.RFC3339)})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusTooManyRequests)
	_, _ = w.Write(append(b, '\n'))
}

// limited maps a wallet read's error to what the visitor is told.
func limited(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, collect.ErrChecksSignedOut):
		writeLimit(w, msgSignIn, time.Now())
	case errors.Is(err, collect.ErrChecksSignedIn), errors.Is(err, collect.ErrTradesAllowance), errors.Is(err, collect.ErrTradesVisitor),
		errors.Is(err, collect.ErrHoldingsAllowance), errors.Is(err, collect.ErrAllowance),
		errors.Is(err, collect.ErrVisitorAllowance), errors.Is(err, quota.ErrCeiling):
		writeLimit(w, msgDaily, time.Now())
	default:
		writeErr(w, http.StatusServiceUnavailable, msgLater)
	}
}
