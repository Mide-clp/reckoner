// Package cg is Half-Life's CoinGecko Pro client for the onchain endpoints
// the platform does not carry yet (platform change C3, requested in
// requests/half-life.md). It sits on the platform's clients.Client, so the
// process-wide pro-api.coingecko.com limiter, retries and key-free URLs
// come from there. Every call is counted against its loop's daily ceiling
// before it is sent, and its answer's fingerprint is stored in responses.
//
// The pool and token parsers are carried from crypto-research-harness
// (meme/core/internal/signals/gecko.go ParseGeckoPools and gtItem;
// meme/core/internal/series/mapping/geckoterminal.go gtPool and numStr).
// Those read the keyless GeckoTerminal body; whether the Pro /onchain body
// matches it field for field is unverified until a key is available.
package cg

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
)

// MultiMax is the most pools one pools/multi call takes on the paid plans.
const MultiMax = 50

// Gate is asked before every call; an error refuses the call.
type Gate func(ctx context.Context, loop string) error

// Recorder is told about every answer (its hash, key-free URL and time).
type Recorder func(ctx context.Context, r *clients.Resp)

// Client calls the Pro API.
type Client struct {
	HTTP   *clients.Client
	Base   string // clients.CoinGeckoProRoot; a test server's URL in tests
	key    string
	Gate   Gate
	Record Recorder
}

// New is the Pro client for key.
func New(h *clients.Client, key string) *Client {
	return &Client{HTTP: h, Base: clients.CoinGeckoProRoot, key: key}
}

// Caller is the client as one loop uses it: its calls count against that
// loop's ceiling.
type Caller struct {
	c    *Client
	loop string
}

// For is the client for loop.
func (c *Client) For(loop string) *Caller { return &Caller{c: c, loop: loop} }

// Get calls path (under /api/v3) with q and decodes the answer into out.
// Answers are never memoised: each loop wants this minute's state.
func (k *Caller) Get(ctx context.Context, path string, q url.Values, out any) (*clients.Resp, error) {
	c := k.c
	if c.Gate != nil {
		if err := c.Gate(ctx, k.loop); err != nil {
			return nil, err
		}
	}
	u := strings.TrimRight(c.Base, "/") + "/api/v3" + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var h map[string]string
	if c.key != "" {
		h = map[string]string{"x-cg-pro-api-key": c.key}
	}
	r, err := c.HTTP.GetJSON(clients.Fresh(clients.NoSnapshot(ctx)), u, h, out)
	if r != nil && c.Record != nil {
		c.Record(ctx, r)
	}
	if err != nil {
		return r, fmt.Errorf("%s: %s", path, clients.RedactText(err.Error()))
	}
	return r, nil
}

// Num reads a number CoinGecko sends either as a JSON number or as a
// decimal string; null, "" and anything else read as absent.
type Num struct{ V *float64 }

func (n *Num) UnmarshalJSON(b []byte) error {
	n.V = nil
	s := strings.TrimSpace(string(b))
	if s == "null" || s == "" {
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		var str string
		if err := json.Unmarshal(b, &str); err != nil {
			return nil
		}
		s = strings.TrimSpace(str)
	}
	if s == "" {
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	n.V = &v
	return nil
}

// Int is Num rounded down; nil when absent.
func (n Num) Int() *int {
	if n.V == nil {
		return nil
	}
	v := int(*n.V)
	return &v
}

type rel struct {
	Data *struct {
		ID string `json:"id"`
	} `json:"data"`
}

// id is the relationship's id without its network prefix ("solana_<mint>").
func (r rel) id() string {
	if r.Data == nil {
		return ""
	}
	return strings.TrimPrefix(r.Data.ID, "solana_")
}

func parseTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	for _, f := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05 MST", "2006-01-02T15:04:05Z"} {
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
