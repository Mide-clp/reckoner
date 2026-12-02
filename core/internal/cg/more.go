package cg

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
)

// TokenInfo is what /onchain/networks/solana/tokens/{address}/info says
// about a token [VERIFY every field name on day 1].
type TokenInfo struct {
	Address         string
	Name            string
	Symbol          string
	CoinGeckoID     string
	Categories      []string // CoinGecko category ids
	MintAuthority   *string  // nil: no authority; "" never stored
	FreezeAuthority *string
	AuthorityKnown  bool     // the answer carried the authority fields
	Top10Pct        *float64 // share of supply the ten largest holders own, 0-100
	DevPct          *float64 // developer_holding_percentage, 0-100
}

// TokenInfo reads one token's info.
func (k *Caller) TokenInfo(ctx context.Context, mint string) (*TokenInfo, *clients.Resp, error) {
	var doc struct {
		Data struct {
			Attributes struct {
				Address         string          `json:"address"`
				Name            string          `json:"name"`
				Symbol          string          `json:"symbol"`
				CoinGeckoID     *string         `json:"coingecko_coin_id"`
				Categories      []string        `json:"categories"`
				MintAuthority   json.RawMessage `json:"mint_authority"`
				FreezeAuthority json.RawMessage `json:"freeze_authority"`
				Holders         *struct {
					Distribution map[string]Num `json:"distribution_percentage"`
				} `json:"holders"`
				DevPct Num `json:"developer_holding_percentage"`
			} `json:"attributes"`
		} `json:"data"`
	}
	r, err := k.Get(ctx, "/onchain/networks/solana/tokens/"+url.PathEscape(mint)+"/info", nil, &doc)
	if err != nil {
		return nil, r, err
	}
	a := doc.Data.Attributes
	ti := &TokenInfo{Address: a.Address, Name: a.Name, Symbol: a.Symbol, Categories: a.Categories, DevPct: a.DevPct.V}
	if a.CoinGeckoID != nil {
		ti.CoinGeckoID = *a.CoinGeckoID
	}
	ti.MintAuthority, ti.FreezeAuthority = authority(a.MintAuthority), authority(a.FreezeAuthority)
	ti.AuthorityKnown = len(a.MintAuthority) > 0 && len(a.FreezeAuthority) > 0
	if a.Holders != nil {
		ti.Top10Pct = a.Holders.Distribution["top_10"].V
	}
	return ti, r, nil
}

// authority reads an authority field: null, "", "no" or "none" mean none.
// CoinGecko may send the address or a yes/no word [VERIFY].
func authority(b json.RawMessage) *string {
	var s *string
	if len(b) == 0 || json.Unmarshal(b, &s) != nil || s == nil {
		return nil
	}
	switch *s {
	case "", "no", "none", "null", "false":
		return nil
	}
	return s
}

// Trade is one swap from a pool's trades answer.
type Trade struct {
	TxHash string
	Wallet string // tx_from_address
	Kind   string // buy or sell
	USD    *float64
	At     time.Time
}

// TradesMax is the most trades the endpoint returns (the last 300 in 24 h).
const TradesMax = 300

// Trades reads a pool's latest trades, oldest first.
func (k *Caller) Trades(ctx context.Context, pool string) ([]Trade, *clients.Resp, error) {
	var doc struct {
		Data []struct {
			Attributes struct {
				TxHash    string `json:"tx_hash"`
				TxFrom    string `json:"tx_from_address"`
				Kind      string `json:"kind"`
				VolumeUSD Num    `json:"volume_in_usd"`
				At        string `json:"block_timestamp"`
			} `json:"attributes"`
		} `json:"data"`
	}
	r, err := k.Get(ctx, "/onchain/networks/solana/pools/"+url.PathEscape(pool)+"/trades", nil, &doc)
	if err != nil {
		return nil, r, err
	}
	out := make([]Trade, 0, len(doc.Data))
	for i := len(doc.Data) - 1; i >= 0; i-- {
		a := doc.Data[i].Attributes
		t := parseTime(a.At)
		if a.TxHash == "" || t == nil {
			continue
		}
		out = append(out, Trade{TxHash: a.TxHash, Wallet: a.TxFrom, Kind: a.Kind, USD: a.VolumeUSD.V, At: *t})
	}
	return out, r, nil
}

// LiquidityEvent is one add or removal of liquidity on a covered venue.
type LiquidityEvent struct {
	TxHash string
	Kind   string // add or remove
	USD    float64
	At     time.Time
}

// LiquidityEvents reads a pool's liquidity adds and removals. CoinGecko
// documents the endpoint for PumpSwap and Meteora DAMM v2 only [VERIFY the
// path and field names on day 1].
func (k *Caller) LiquidityEvents(ctx context.Context, pool string) ([]LiquidityEvent, *clients.Resp, error) {
	var doc struct {
		Data []struct {
			Attributes struct {
				TxHash    string `json:"tx_hash"`
				Kind      string `json:"kind"`
				EventType string `json:"event_type"`
				VolumeUSD Num    `json:"volume_in_usd"`
				ValueUSD  Num    `json:"value_in_usd"`
				At        string `json:"block_timestamp"`
			} `json:"attributes"`
		} `json:"data"`
	}
	r, err := k.Get(ctx, "/onchain/networks/solana/pools/"+url.PathEscape(pool)+"/liquidity_events", nil, &doc)
	if err != nil {
		return nil, r, err
	}
	var out []LiquidityEvent
	for _, d := range doc.Data {
		a := d.Attributes
		kind := a.Kind
		if kind == "" {
			kind = a.EventType
		}
		switch kind {
		case "remove", "remove_liquidity", "withdraw", "burn":
			kind = "remove"
		case "add", "add_liquidity", "deposit", "mint":
			kind = "add"
		default:
			continue
		}
		usd := a.VolumeUSD.V
		if usd == nil {
			usd = a.ValueUSD.V
		}
		t := parseTime(a.At)
		if a.TxHash == "" || usd == nil || t == nil {
			continue
		}
		out = append(out, LiquidityEvent{TxHash: a.TxHash, Kind: kind, USD: *usd, At: *t})
	}
	return out, r, nil
}

// Named is an id and a name (a dex or an onchain category).
type Named struct {
	ID   string
	Name string
}

func (k *Caller) named(ctx context.Context, path string, page int) ([]Named, *clients.Resp, error) {
	var doc struct {
		Data []struct {
			ID         string `json:"id"`
			Attributes struct {
				Name string `json:"name"`
			} `json:"attributes"`
		} `json:"data"`
	}
	var q url.Values
	if page > 0 {
		q = url.Values{"page": {strconv.Itoa(page)}}
	}
	r, err := k.Get(ctx, path, q, &doc)
	if err != nil {
		return nil, r, err
	}
	out := make([]Named, 0, len(doc.Data))
	for _, d := range doc.Data {
		out = append(out, Named{ID: d.ID, Name: d.Attributes.Name})
	}
	return out, r, nil
}

// Dexes reads one page of Solana's venues.
func (k *Caller) Dexes(ctx context.Context, page int) ([]Named, *clients.Resp, error) {
	return k.named(ctx, "/onchain/networks/solana/dexes", page)
}

// OnchainCategories reads one page of the onchain categories.
func (k *Caller) OnchainCategories(ctx context.Context, page int) ([]Named, *clients.Resp, error) {
	return k.named(ctx, "/onchain/categories", page)
}

// Category is one row of /coins/categories.
type Category struct {
	ID        string
	Name      string
	MarketCap *float64
	Volume24h *float64
}

// Categories reads every coin category's market value and volume.
func (k *Caller) Categories(ctx context.Context) ([]Category, *clients.Resp, error) {
	var doc []struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		MarketCap Num    `json:"market_cap"`
		Volume    Num    `json:"volume_24h"`
	}
	r, err := k.Get(ctx, "/coins/categories", nil, &doc)
	if err != nil {
		return nil, r, err
	}
	out := make([]Category, 0, len(doc))
	for _, d := range doc {
		out = append(out, Category{ID: d.ID, Name: d.Name, MarketCap: d.MarketCap.V, Volume24h: d.Volume.V})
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
	var doc struct {
		Prices [][2]float64 `json:"prices"`
	}
	q := url.Values{"vs_currency": {"usd"}, "days": {strconv.Itoa(days)}, "interval": {"daily"}}
	r, err := k.Get(ctx, "/coins/solana/market_chart", q, &doc)
	if err != nil {
		return nil, r, err
	}
	byDay := map[time.Time]float64{}
	var order []time.Time
	for _, p := range doc.Prices {
		d := time.UnixMilli(int64(p[0])).UTC().Truncate(24 * time.Hour)
		if _, ok := byDay[d]; !ok {
			order = append(order, d)
		}
		byDay[d] = p[1] // the last price of a day is its close
	}
	out := make([]DayPrice, 0, len(order))
	for _, d := range order {
		out = append(out, DayPrice{Day: d, USD: byDay[d]})
	}
	return out, r, nil
}

// FearGreed reads the latest Fear and Greed value (0-100) [VERIFY the path
// and plan on day 1]. Answers nil when the answer holds no value.
func (k *Caller) FearGreed(ctx context.Context) (*int, *clients.Resp, error) {
	var doc struct {
		Data []struct {
			Value Num `json:"value"`
		} `json:"data"`
		Value Num `json:"value"`
	}
	r, err := k.Get(ctx, "/global/fear_and_greed_chart", url.Values{"days": {"1"}}, &doc)
	if err != nil {
		return nil, r, err
	}
	v := doc.Value.Int()
	if len(doc.Data) > 0 {
		if x := doc.Data[len(doc.Data)-1].Value.Int(); x != nil {
			v = x
		}
	}
	if v != nil && (*v < 0 || *v > 100) {
		return nil, r, fmt.Errorf("fear and greed value %d is outside 0 to 100", *v)
	}
	return v, r, nil
}

// KeyUsage is the key's plan and this month's calls.
type KeyUsage = clients.KeyUsage

// Key reads the key's plan and monthly use.
func (k *Caller) Key(ctx context.Context) (*KeyUsage, *clients.Resp, error) {
	var out KeyUsage
	r, err := k.Get(ctx, "/key", nil, &out)
	if err != nil {
		return nil, r, err
	}
	return &out, r, nil
}
