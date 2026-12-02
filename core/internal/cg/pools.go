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

// Pool is one pool from a pool list or pools/multi answer.
type Pool struct {
	Address    string
	Name       string
	CreatedAt  *time.Time
	BaseMint   string
	QuoteMint  string
	Dex        string
	PriceUSD   *float64
	PriceSOL   *float64 // base_token_price_native_currency
	ReserveUSD *float64
	Volume24h  *float64
	Swaps24h   *int // buys + sells over 24 h
	// Launchpad details: whether the bonding curve completed and the pool
	// it migrated to [VERIFY field names on day 1].
	Completed  *bool
	MigratedTo string
}

type txns struct {
	Buys  Num `json:"buys"`
	Sells Num `json:"sells"`
}

type pool struct {
	ID         string `json:"id"`
	Attributes struct {
		Address         string          `json:"address"`
		Name            string          `json:"name"`
		CreatedAt       string          `json:"pool_created_at"`
		BasePriceUSD    Num             `json:"base_token_price_usd"`
		BasePriceNat    Num             `json:"base_token_price_native_currency"`
		Reserve         Num             `json:"reserve_in_usd"`
		Volume          map[string]Num  `json:"volume_usd"`
		Txns            map[string]txns `json:"transactions"`
		LaunchpadDetail *struct {
			Completed  *bool  `json:"completed"`
			MigratedTo string `json:"migrated_destination_pool_address"`
		} `json:"launchpad_details"`
	} `json:"attributes"`
	Relationships struct {
		Base  rel `json:"base_token"`
		Quote rel `json:"quote_token"`
		Dex   rel `json:"dex"`
	} `json:"relationships"`
}

// ParsePools reads a pool list (megafilter, new_pools, pools/multi). An item
// without an address or base token is skipped; n is the count of items in
// the answer, so a page is known to be full even when items were skipped.
func ParsePools(body []byte) (out []Pool, n int, err error) {
	var doc struct {
		Data *[]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, 0, fmt.Errorf("pool list: %w", err)
	}
	if doc.Data == nil {
		return nil, 0, fmt.Errorf("pool list: no data field")
	}
	for _, raw := range *doc.Data {
		var p pool
		if err := json.Unmarshal(raw, &p); err != nil {
			continue
		}
		a := p.Attributes
		if a.Address == "" {
			a.Address = strings.TrimPrefix(p.ID, "solana_")
		}
		base := p.Relationships.Base.id()
		if a.Address == "" || base == "" {
			continue
		}
		o := Pool{Address: a.Address, Name: a.Name, CreatedAt: parseTime(a.CreatedAt), BaseMint: base,
			QuoteMint: p.Relationships.Quote.id(), Dex: p.Relationships.Dex.id(),
			PriceUSD: a.BasePriceUSD.V, PriceSOL: a.BasePriceNat.V, ReserveUSD: a.Reserve.V, Volume24h: a.Volume["h24"].V}
		if t, ok := a.Txns["h24"]; ok && (t.Buys.V != nil || t.Sells.V != nil) {
			s := 0
			if b := t.Buys.Int(); b != nil {
				s += *b
			}
			if x := t.Sells.Int(); x != nil {
				s += *x
			}
			o.Swaps24h = &s
		}
		if d := a.LaunchpadDetail; d != nil {
			o.Completed, o.MigratedTo = d.Completed, d.MigratedTo
		}
		out = append(out, o)
	}
	return out, len(*doc.Data), nil
}

// Window is one sampler request: a launchpad venue's pools created in
// [From, To), newest first. The request never sorts or filters by volume,
// liquidity, trend or score.
type Window struct {
	Dex      string
	From, To time.Time
	Page     int
}

// Query is the megafilter query for w. Kept separate so a test can assert
// that nothing but creation time, venue and page shapes the sample.
func (w Window) Query() url.Values {
	q := url.Values{}
	q.Set("networks", "solana")
	q.Set("dexes", w.Dex)
	q.Set("sort", "pool_created_at_desc")
	q.Set("pool_created_hour_min", strconv.FormatInt(w.From.Unix(), 10))
	q.Set("pool_created_hour_max", strconv.FormatInt(w.To.Unix(), 10))
	q.Set("page", strconv.Itoa(max(w.Page, 1)))
	return q
}

// Megafilter reads one page of a window [VERIFY the parameter names and
// whether hour bounds take unix seconds on day 1].
func (k *Caller) Megafilter(ctx context.Context, w Window) ([]Pool, int, *clients.Resp, error) {
	var raw json.RawMessage
	r, err := k.Get(ctx, "/onchain/pools/megafilter", w.Query(), &raw)
	if err != nil {
		return nil, 0, r, err
	}
	ps, n, err := ParsePools(raw)
	return ps, n, r, err
}

// NewPools reads one page of Solana's newest pools (the sampler's fallback).
func (k *Caller) NewPools(ctx context.Context, page int) ([]Pool, int, *clients.Resp, error) {
	var raw json.RawMessage
	q := url.Values{"page": {strconv.Itoa(max(page, 1))}}
	r, err := k.Get(ctx, "/onchain/networks/solana/new_pools", q, &raw)
	if err != nil {
		return nil, 0, r, err
	}
	ps, n, err := ParsePools(raw)
	return ps, n, r, err
}

// PoolsMulti reads up to MultiMax pools in one call. A pool CoinGecko does
// not return is absent from the map.
func (k *Caller) PoolsMulti(ctx context.Context, addrs []string) (map[string]Pool, *clients.Resp, error) {
	if len(addrs) == 0 {
		return map[string]Pool{}, nil, nil
	}
	if len(addrs) > MultiMax {
		return nil, nil, fmt.Errorf("pools/multi takes at most %d pools, got %d", MultiMax, len(addrs))
	}
	var raw json.RawMessage
	r, err := k.Get(ctx, "/onchain/networks/solana/pools/multi/"+strings.Join(addrs, ","),
		url.Values{"include": {"base_token"}}, &raw)
	if err != nil {
		return nil, r, err
	}
	ps, _, err := ParsePools(raw)
	if err != nil {
		return nil, r, err
	}
	out := make(map[string]Pool, len(ps))
	for _, p := range ps {
		out[p.Address] = p
	}
	return out, r, nil
}
