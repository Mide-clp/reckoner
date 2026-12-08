// Package cg is how Half-Life's loops call CoinGecko. The calls come from
// the platform (platform/go/clients, v0.2 onchain methods). This package adds
// what Half-Life needs around each call:
//   - it checks the pause switch and the loop's daily ceiling before the call;
//   - it never keeps the answer in memory;
//   - it gives the answer's fingerprint to a recorder;
//   - it turns the platform's JSON:API shapes into the fields the life tables use.
package cg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
)

// MultiMax is the most pools one pools/multi call takes.
const MultiMax = clients.CGOnchainMultiMax

// Gate is asked before every call; an error refuses the call.
type Gate func(ctx context.Context, loop string) error

// Recorder is told about every answer (its hash, key-free URL and time).
type Recorder func(ctx context.Context, r *clients.Resp)

// Client calls the Pro API.
type Client struct {
	Gate   Gate
	Record Recorder
	// raw calls, for the one endpoint the platform does not carry yet
	// (Fear and Greed)
	http *clients.Client
	base string

	// keyOf reads the key before every call (the operator may paste it in
	// or change it while the service runs); nil for the test client.
	keyOf func() string
	mu    sync.Mutex
	key   string
	pc    *clients.CoinGecko
}

// ErrNoKey is returned, before any request, when the key is absent.
var ErrNoKey = errors.New("the CoinGecko key is not set (its key file is missing or empty)")

// New is the Pro client whose key is read by keyOf before every call.
func New(h *clients.Client, keyOf func() string) *Client {
	return &Client{http: h, base: clients.CoinGeckoProRoot, keyOf: keyOf}
}

// NewTest points every call at base with no key and no rate limit.
func NewTest(base string) *Client {
	tc := clients.NewTestClients(base)
	return &Client{pc: tc.CoinGecko, http: tc.HTTP, base: base}
}

// current is the platform client and key for the key as it is now.
func (c *Client) current() (*clients.CoinGecko, string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.keyOf == nil {
		return c.pc, c.key, nil
	}
	k := c.keyOf()
	if k == "" {
		return nil, "", ErrNoKey
	}
	if c.pc == nil || k != c.key {
		c.pc, c.key = clients.NewCoinGeckoPro(c.http, k), k
	}
	return c.pc, k, nil
}

// g is the platform client current for this call; do has checked the key.
func (c *Client) g() *clients.CoinGecko {
	g, _, _ := c.current()
	return g
}

// Caller is the client as one loop uses it: its calls count against that
// loop's ceiling.
type Caller struct {
	c    *Client
	loop string
	// private calls carry a reader's wallet in the URL: they are not
	// recorded in responses (personal data)
	private bool
}

// For is the client for loop.
func (c *Client) For(loop string) *Caller { return &Caller{c: c, loop: loop} }

// do runs one call: gate, fresh context, record, key-free error.
func (k *Caller) do(ctx context.Context, what string, call func(ctx context.Context) (*clients.Resp, error)) (*clients.Resp, error) {
	if _, _, err := k.c.current(); err != nil {
		return nil, err
	}
	if g := k.c.Gate; g != nil {
		if err := g(ctx, k.loop); err != nil {
			return nil, err
		}
	}
	r, err := call(clients.Fresh(clients.NoSnapshot(ctx)))
	if r != nil && k.c.Record != nil && !k.private {
		k.c.Record(ctx, r)
	}
	if err != nil {
		return r, fmt.Errorf("%s: %s", what, clients.RedactText(err.Error()))
	}
	return r, nil
}

// raw is a GET for endpoints the platform does not carry.
func (k *Caller) raw(ctx context.Context, path string, q url.Values, out any) (*clients.Resp, error) {
	return k.do(ctx, path, func(ctx context.Context) (*clients.Resp, error) {
		u := strings.TrimRight(k.c.base, "/") + "/api/v3" + path
		if len(q) > 0 {
			u += "?" + q.Encode()
		}
		var h map[string]string
		if _, key, _ := k.c.current(); key != "" {
			h = map[string]string{"x-cg-pro-api-key": key}
		}
		return k.c.http.GetJSON(ctx, u, h, out)
	})
}

func num(d clients.CGDec) *float64 {
	if v, ok := d.Float(); ok {
		return &v
	}
	return nil
}

// id is a resource id without its network prefix ("solana_<mint>").
func id(s string) string { return strings.TrimPrefix(s, "solana_") }

func parseTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	for _, f := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05 MST"} {
		if t, err := time.Parse(f, s); err == nil {
			t = t.UTC()
			return &t
		}
	}
	return nil
}

// Symbol is the base symbol from a pool name ("WIF / SOL").
func Symbol(name string) string {
	if i := strings.Index(name, " / "); i >= 0 {
		return strings.TrimSpace(name[:i])
	}
	return strings.TrimSpace(name)
}

// Raw is a GET for any endpoint, for probes: gated, metered and recorded like
// every other call, with a key-free error.
func (k *Caller) Raw(ctx context.Context, path string, q url.Values) (*clients.Resp, error) {
	var out json.RawMessage
	return k.raw(ctx, path, q, &out)
}
