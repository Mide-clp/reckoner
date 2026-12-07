package cg

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
)

const sol = clients.CGNetworkSolana

// TokenInfo is what Half-Life reads from a token's info.
type TokenInfo struct {
	Address         string
	Name            string
	Symbol          string
	CoinGeckoID     string
	Categories      []string // GeckoTerminal category ids (gt_category_ids); often empty for a new token
	MintAuthority   *string  // nil: no authority
	FreezeAuthority *string
	AuthorityKnown  bool     // the answer carried both authority fields
	Top10Pct        *float64 // share of supply the ten largest holders own, 0-100
	DevPct          *float64 // developer_holding_percentage, 0-100
	Holders         *int64   // how many wallets hold it; nil when CoinGecko gives none
}

// TokenInfo reads one token's info.
func (k *Caller) TokenInfo(ctx context.Context, mint string) (*TokenInfo, *clients.Resp, error) {
	var ti *clients.CGTokenInfo
	r, err := k.do(ctx, "token info", func(ctx context.Context) (r *clients.Resp, err error) {
		ti, r, err = k.c.g().OnchainTokenInfo(ctx, sol, mint)
		return r, err
	})
	if err != nil {
		return nil, r, err
	}
	a := ti.Data.Attributes
	out := &TokenInfo{Address: a.Address, Name: a.Name, Symbol: a.Symbol, Categories: a.GTCategoryIDs, DevPct: num(a.DeveloperHoldingPct),
		Top10Pct: num(a.Holders.DistributionPct["top_10"]), Holders: a.Holders.Count}
	if a.CoinGeckoCoinID != nil {
		out.CoinGeckoID = *a.CoinGeckoCoinID
	}
	// the platform reads a null as nil, so "known" needs the raw body
	out.MintAuthority, out.FreezeAuthority = authority(a.MintAuthority), authority(a.FreezeAuthority)
	out.AuthorityKnown = r != nil && hasFields(r.Body, "mint_authority", "freeze_authority")
	return out, r, nil
}

// authority normalises an authority field: "", "no", "none" mean none.
// CoinGecko sends "no" for none (seen 3 Dec 2026) or the address.
func authority(s *string) *string {
	if s == nil {
		return nil
	}
	switch *s {
	case "", "no", "none", "null", "false":
		return nil
	}
	return s
}

func hasFields(body []byte, names ...string) bool {
	for _, n := range names {
		if !bytes.Contains(body, []byte(`"`+n+`"`)) {
			return false
		}
	}
	return true
}

// Trade is one swap.
type Trade struct {
	TxHash string
	Wallet string // tx_from_address
	Kind   string // buy or sell
	USD    *float64
	At     time.Time
}

// TradesMax is the most trades one page returns.
const TradesMax = 300

// TradesBetween reads a pool's trades from from to to (one page of up to
// 300, Analyst plan and up), oldest first.
func (k *Caller) TradesBetween(ctx context.Context, pool string, from, to time.Time) ([]Trade, *clients.Resp, error) {
	var l *clients.CGTrades
	r, err := k.do(ctx, "trades", func(ctx context.Context) (r *clients.Resp, err error) {
		l, r, err = k.c.g().OnchainPoolTradesRange(ctx, sol, pool, clients.CGTime(from), clients.CGTime(to), clients.CGTradesOpts{PerPage: TradesMax})
		return r, err
	})
	if err != nil {
		return nil, r, err
	}
	out := make([]Trade, 0, len(l.Data))
	for _, d := range l.Data {
		a := d.Attributes
		t := parseTime(a.BlockTimestamp)
		if a.TxHash == "" || t == nil {
			continue
		}
		out = append(out, Trade{TxHash: a.TxHash, Wallet: a.TxFromAddress, Kind: a.Kind, USD: num(a.VolumeInUSD), At: *t})
	}
	sortTrades(out)
	return out, r, nil
}

func sortTrades(t []Trade) {
	sort.SliceStable(t, func(i, j int) bool { return t[i].At.Before(t[j].At) })
}

// LiquidityEvent is one add or removal of liquidity on a covered venue.
type LiquidityEvent struct {
	TxHash string
	Kind   string // add or remove
	USD    float64
	At     time.Time
}

// LiquidityEvents reads a pool's latest liquidity adds and removals (one
// page of 50). CoinGecko documents the endpoint for PumpSwap and Meteora
// DAMM v2 pools only. The platform's shape carries no event time field, so the time is read from block_timestamp in the body.
func (k *Caller) LiquidityEvents(ctx context.Context, pool string) ([]LiquidityEvent, *clients.Resp, error) {
	var l *clients.CGLiquidityEvents
	r, err := k.do(ctx, "liquidity events", func(ctx context.Context) (r *clients.Resp, err error) {
		l, r, err = k.c.g().OnchainPoolLiquidityEvents(ctx, sol, pool, clients.CGLiquidityOpts{PerPage: 50})
		return r, err
	})
	if err != nil {
		return nil, r, err
	}
	times := eventTimes(r)
	var out []LiquidityEvent
	for _, d := range l.Data {
		a := d.Attributes
		usd := num(a.VolumeInUSD)
		t, ok := times[a.TxHash]
		if a.TxHash == "" || usd == nil || !ok || (a.Kind != "add" && a.Kind != "remove") {
			continue
		}
		out = append(out, LiquidityEvent{TxHash: a.TxHash, Kind: a.Kind, USD: *usd, At: t})
	}
	return out, r, nil
}

// Named is an id and a name (a dex or an onchain category).
type Named struct{ ID, Name string }

// Dexes reads one page of Solana's venues. The list fit on one page on
// 3 Dec 2026 and a page past the last answers 400, so callers stop when
// More says there is no next page.
func (k *Caller) Dexes(ctx context.Context, page int) ([]Named, *clients.Resp, error) {
	var l *clients.CGDexes
	r, err := k.do(ctx, "dexes", func(ctx context.Context) (r *clients.Resp, err error) {
		l, r, err = k.c.g().OnchainDexes(ctx, sol, page)
		return r, err
	})
	if err != nil {
		return nil, r, err
	}
	out := make([]Named, 0, len(l.Data))
	for _, d := range l.Data {
		out = append(out, Named{ID: id(d.ID), Name: d.Attributes.Name})
	}
	return out, r, nil
}

// Category is one row of /coins/categories.
type Category struct {
	ID, Name             string
	MarketCap, Volume24h *float64
}

// Categories reads every coin category's market value and volume.
func (k *Caller) Categories(ctx context.Context) ([]Category, *clients.Resp, error) {
	var cs []clients.CGCategory
	r, err := k.do(ctx, "categories", func(ctx context.Context) (r *clients.Resp, err error) {
		cs, r, err = k.c.g().Categories(ctx)
		return r, err
	})
	if err != nil {
		return nil, r, err
	}
	out := make([]Category, 0, len(cs))
	for _, c := range cs {
		out = append(out, Category{ID: c.ID, Name: c.Name, MarketCap: c.MarketCap, Volume24h: c.Volume24h})
	}
	return out, r, nil
}

// DayPrice is one day's closing price.
type DayPrice struct {
	Day time.Time
	USD float64
}

// SOLDaily reads SOL's daily USD price for the last days days.
func (k *Caller) SOLDaily(ctx context.Context, days int) ([]DayPrice, *clients.Resp, error) {
	var ch *clients.CGChart
	r, err := k.do(ctx, "market chart", func(ctx context.Context) (r *clients.Resp, err error) {
		ch, r, err = k.c.g().MarketChartWith(ctx, "solana", clients.CGMarketChartOpts{Days: strconv.Itoa(days), Interval: "daily"})
		return r, err
	})
	if err != nil {
		return nil, r, err
	}
	byDay := map[time.Time]float64{}
	var order []time.Time
	for _, p := range ch.Prices {
		d := time.UnixMilli(int64(p[0])).UTC().Truncate(24 * time.Hour)
		if _, ok := byDay[d]; !ok {
			order = append(order, d)
		}
		byDay[d] = p[1] // a day's last price is its close
	}
	out := make([]DayPrice, 0, len(order))
	for _, d := range order {
		out = append(out, DayPrice{Day: d, USD: byDay[d]})
	}
	return out, r, nil
}

// More says whether a list answer links a next page.
func More(r *clients.Resp) bool {
	if r == nil {
		return false
	}
	var doc struct {
		Links struct {
			Next *string `json:"next"`
		} `json:"links"`
	}
	return json.Unmarshal(r.Body, &doc) == nil && doc.Links.Next != nil && *doc.Links.Next != ""
}

// FearGreed reads the latest Fear and Greed value (0-100). The platform does
// not carry this endpoint. On 3 Dec 2026 /global/fear_and_greed_chart
// answered {"fear_and_greed": [[time, value], ...]} on the operator's plan.
func (k *Caller) FearGreed(ctx context.Context) (*int, *clients.Resp, error) {
	var doc struct {
		Pairs [][]clients.CGDec `json:"fear_and_greed"`
	}
	r, err := k.raw(ctx, "/global/fear_and_greed_chart", url.Values{"days": {"1"}}, &doc)
	if err != nil {
		return nil, r, err
	}
	var v *float64
	if n := len(doc.Pairs); n > 0 && len(doc.Pairs[n-1]) >= 2 {
		v = num(doc.Pairs[n-1][1])
	}
	if v == nil {
		return nil, r, nil
	}
	if *v < 0 || *v > 100 {
		return nil, r, fmt.Errorf("fear and greed value %v is outside 0 to 100", *v)
	}
	n := int(*v)
	return &n, r, nil
}

// KeyUsage is the key's plan and this month's calls.
type KeyUsage = clients.KeyUsage

// Key reads the key's plan and monthly use.
func (k *Caller) Key(ctx context.Context) (*KeyUsage, *clients.Resp, error) {
	var out KeyUsage
	r, err := k.raw(ctx, "/key", nil, &out)
	if err != nil {
		return nil, r, err
	}
	return &out, r, nil
}

// Holding is one token a wallet holds.
type Holding struct {
	Mint     string   `json:"mint"`
	Symbol   string   `json:"symbol"`
	Name     string   `json:"name"`
	ValueUSD *float64 `json:"value_usd"`
	CoinID   string   `json:"-"` // CoinGecko's coin id, when it has one
	Native   bool     `json:"-"` // SOL itself, not a token account
	PoolUSD  *float64 `json:"-"` // the money in its pools now, as GeckoTerminal reads it
}

// SOLCoin is CoinGecko's coin id for SOL.
const SOLCoin = "solana"

// BalancesPages is the most pages of 100 one wallet read takes.
const BalancesPages = 5

// Balances reads a wallet's Solana balances, SOL itself first, and how
// many it holds in all: pages of 100, largest first, until one is short or
// BalancesPages are read. They are handed to the caller and never stored.
func (k *Caller) Balances(ctx context.Context, wallet string) ([]Holding, int, *clients.Resp, error) {
	var out []Holding
	var r *clients.Resp
	total := 0
	for page := 1; page <= BalancesPages; page++ {
		var b *clients.CGWalletBalances
		p := *k
		p.private = true // the URL holds the wallet: never recorded
		var err error
		r, err = p.do(ctx, "wallet balances", func(ctx context.Context) (r *clients.Resp, err error) {
			b, r, err = k.c.g().OnchainWalletBalances(ctx, wallet, []string{sol}, url.Values{"per_page": {"100"}, "page": {strconv.Itoa(page)}})
			return r, err
		})
		if err != nil {
			if page > 1 {
				break // what was read stands; the page says how many it holds
			}
			return nil, 0, r, err
		}
		got := b.Data.Attributes.Balances
		total = max(total, int(b.Data.Attributes.TotalHoldings))
		for _, x := range got {
			h := Holding{Mint: x.Address, Symbol: x.Symbol, Name: x.Name, ValueUSD: num(x.ValueUSD), PoolUSD: num(x.TotalReserveInUSD)}
			if x.CoinGeckoCoinID != nil {
				h.CoinID = *x.CoinGeckoCoinID
			}
			if x.TokenType == "native" {
				h.Native, h.Mint, h.CoinID = true, "", SOLCoin
				if h.Symbol == "" {
					h.Symbol, h.Name = "SOL", "Solana"
				}
				out = append([]Holding{h}, out...)
				continue
			}
			if x.Address == "" {
				continue
			}
			out = append(out, h)
		}
		if len(got) < 100 || len(out) >= total {
			break
		}
	}
	return out, max(total, len(out)), r, nil
}
