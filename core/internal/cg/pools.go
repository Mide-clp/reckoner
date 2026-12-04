package cg

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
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
	// it migrated to [VERIFY the field names on day 1].
	Completed  *bool
	MigratedTo string
}

// FromCG reads the fields Half-Life uses from one platform pool resource.
// Ok is false for a pool without an address or base token.
func FromCG(r clients.CGResource[clients.CGPoolAttrs]) (Pool, bool) {
	a := r.Attributes
	addr := a.Address
	if addr == "" {
		addr = id(r.ID)
	}
	base := id(r.Rel("base_token").ID)
	if addr == "" || base == "" {
		return Pool{}, false
	}
	p := Pool{Address: addr, Name: a.Name, CreatedAt: parseTime(a.PoolCreatedAt), BaseMint: base,
		QuoteMint: id(r.Rel("quote_token").ID), Dex: id(r.Rel("dex").ID),
		PriceUSD: num(a.BaseTokenPriceUSD), PriceSOL: num(a.BaseTokenPriceNative), ReserveUSD: num(a.ReserveUSD),
		Volume24h: num(a.VolumeUSD["h24"])}
	if t, ok := a.Transactions["h24"]; ok {
		s := t.Buys + t.Sells
		p.Swaps24h = &s
	}
	if len(a.LaunchpadDetails) > 0 {
		var d struct {
			Completed  *bool  `json:"completed"`
			MigratedTo string `json:"migrated_destination_pool_address"`
		}
		if json.Unmarshal(a.LaunchpadDetails, &d) == nil {
			p.Completed, p.MigratedTo = d.Completed, d.MigratedTo
		}
	}
	return p, true
}

func fromList(l *clients.CGPools) []Pool {
	if l == nil {
		return nil
	}
	out := make([]Pool, 0, len(l.Data))
	for _, r := range l.Data {
		if p, ok := FromCG(r); ok {
			out = append(out, p)
		}
	}
	return out
}

// ParsePools reads a pool list body; n is the count of items in it.
func ParsePools(body []byte) ([]Pool, int, error) {
	var l clients.CGPools
	if err := json.Unmarshal(body, &l); err != nil {
		return nil, 0, fmt.Errorf("pool list: %w", err)
	}
	return fromList(&l), len(l.Data), nil
}

// PageSize is how many pools a megafilter page holds.
const PageSize = 20

// Window is one sampler request: a venue's pools created in [From, To),
// newest first. The request never sorts or filters by volume, liquidity,
// trend or score.
type Window struct {
	Dex      string
	From, To time.Time
	Page     int
}

// Filter is the megafilter query for w read at now. pool_created_hour
// bounds a pool's age in hours and takes fractions (checked 3 Dec 2026),
// so page 1 starts at the window's end; the bounds are rounded outward to
// a thousandth of an hour (3.6 s) and the caller keeps only pools created
// inside [From, To).
func (w Window) Filter(now time.Time) clients.CGMegafilter {
	young := math.Max(0, math.Floor(now.Sub(w.To).Hours()*1000)/1000)
	old := math.Ceil(now.Sub(w.From).Hours()*1000) / 1000
	return clients.CGMegafilter{Networks: []string{clients.CGNetworkSolana}, Dexes: []string{w.Dex}, Include: []string{"base_token", "dex"},
		Page: max(w.Page, 1), Sort: "pool_created_at_desc",
		Min: map[string]float64{"pool_created_hour": young}, Max: map[string]float64{"pool_created_hour": old}}
}

// Query is the query string Filter sends, for tests.
func (w Window) Query(now time.Time) url.Values { return w.Filter(now).Values() }

// Megafilter reads one page of a window, read at now.
func (k *Caller) Megafilter(ctx context.Context, w Window, now time.Time) ([]Pool, int, *clients.Resp, error) {
	var l *clients.CGPools
	r, err := k.do(ctx, "megafilter", func(ctx context.Context) (r *clients.Resp, err error) {
		l, r, err = k.c.g().OnchainMegafilter(ctx, w.Filter(now))
		return r, err
	})
	if err != nil {
		return nil, 0, r, err
	}
	return fromList(l), len(l.Data), r, nil
}

// Sweep is a request for Solana pools on any venue whose reserve is at
// least Floor dollars now, in Sort order (newest first when empty); Old,
// when set, bounds a pool's age in hours.
type Sweep struct {
	Floor float64
	Old   float64
	Sort  string
	Page  int
}

// Filter is the megafilter query for q.
func (q Sweep) Filter() clients.CGMegafilter {
	f := clients.CGMegafilter{Networks: []string{clients.CGNetworkSolana}, Include: []string{"base_token", "dex"},
		Page: max(q.Page, 1), Sort: q.Sort, Min: map[string]float64{"reserve_in_usd": q.Floor}}
	if f.Sort == "" {
		f.Sort = "pool_created_at_desc"
	}
	if q.Old > 0 {
		f.Max = map[string]float64{"pool_created_hour": math.Ceil(q.Old*1000) / 1000}
	}
	return f
}

// MegafilterSweep reads one page of q.
func (k *Caller) MegafilterSweep(ctx context.Context, q Sweep) ([]Pool, int, *clients.Resp, error) {
	var l *clients.CGPools
	r, err := k.do(ctx, "megafilter", func(ctx context.Context) (r *clients.Resp, err error) {
		l, r, err = k.c.g().OnchainMegafilter(ctx, q.Filter())
		return r, err
	})
	if err != nil {
		return nil, 0, r, err
	}
	return fromList(l), len(l.Data), r, nil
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
	var l *clients.CGPools
	r, err := k.do(ctx, "pools/multi", func(ctx context.Context) (*clients.Resp, error) {
		var rs []*clients.Resp
		var err error
		l, rs, err = k.c.g().OnchainPoolsMulti(ctx, clients.CGNetworkSolana, addrs, url.Values{"include": {"base_token"}})
		if len(rs) > 0 {
			return rs[0], err
		}
		return nil, err
	})
	if err != nil {
		return nil, r, err
	}
	out := map[string]Pool{}
	for _, p := range fromList(l) {
		out[p.Address] = p
	}
	return out, r, nil
}
