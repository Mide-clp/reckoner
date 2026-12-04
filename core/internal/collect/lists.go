package collect

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// listsLoop records CoinGecko's own lists (PLAN-v3, A1).
const listsLoop = "lists"

// List is one of CoinGecko's lists, as one request.
type List struct {
	Name   string
	Path   string
	Query  url.Values
	Kind   string // pool or coin
	Hourly bool   // read on the first run of each hour only
	Page   int    // rank offset: (Page-1) * 20
	// View names one of trending pools' shorter time views (5m, 1h, 6h); its
	// members are stored with the view as their side, and a first
	// appearance on any view counts once for the list (PLAN-v3.1: views of
	// the same list, not added)
	View string
}

// Lists are read every 15 minutes (top gainers and losers hourly): what
// CoinGecko showed as trending or new at that moment. None can be read for
// a past time, so each answer is kept whole as well as by member.
var Lists = []List{
	{Name: "trending_pools", Path: "/onchain/networks/solana/trending_pools", Query: url.Values{"include": {"base_token"}, "page": {"1"}}, Kind: "pool", Page: 1},
	{Name: "trending_pools", Path: "/onchain/networks/solana/trending_pools", Query: url.Values{"include": {"base_token"}, "page": {"2"}}, Kind: "pool", Page: 2},
	{Name: "trending_pools", Path: "/onchain/networks/solana/trending_pools", Query: url.Values{"include": {"base_token"}, "page": {"3"}}, Kind: "pool", Page: 3},
	{Name: "trending_pools", Path: "/onchain/networks/solana/trending_pools", Query: url.Values{"include": {"base_token"}, "duration": {"5m"}}, Kind: "pool", Page: 1, View: "5m"},
	{Name: "trending_pools", Path: "/onchain/networks/solana/trending_pools", Query: url.Values{"include": {"base_token"}, "duration": {"1h"}}, Kind: "pool", Page: 1, View: "1h"},
	{Name: "trending_pools", Path: "/onchain/networks/solana/trending_pools", Query: url.Values{"include": {"base_token"}, "duration": {"6h"}}, Kind: "pool", Page: 1, View: "6h"},
	{Name: "trending_search_pools", Path: "/onchain/pools/trending_search", Query: url.Values{"include": {"base_token"}}, Kind: "pool", Page: 1},
	{Name: "new_pools", Path: "/onchain/networks/solana/new_pools", Query: url.Values{"include": {"base_token"}}, Kind: "pool", Page: 1},
	{Name: "search_trending", Path: "/search/trending", Kind: "coin", Page: 1},
	{Name: "top_gainers_losers", Path: "/coins/top_gainers_losers", Query: url.Values{"vs_currency": {"usd"}}, Kind: "coin", Hourly: true, Page: 1},
}

// Horizons are the follow-up readings after a first appearance (A2).
var Horizons = []struct {
	Key string
	Dur time.Duration
}{{"1h", time.Hour}, {"6h", 6 * time.Hour}, {"24h", 24 * time.Hour}}

// Member is one entry of a list as read.
type Member struct {
	Side       string
	Rank       int
	Kind       string
	ID         string // pool address or coin id
	BaseMint   string
	Name       string
	Symbol     string
	PriceUSD   *float64
	ReserveUSD *float64
	Volume24h  *float64
	CreatedAt  *time.Time // pools: when the pool was made
	Network    string     // pools: the network CoinGecko names, when it does
}

// SnapshotLists reads every list due this run and saves each answer whole,
// its members with rank, and each member's first appearance of the UTC day
// with its follow-up readings. A list that fails is saved as its status, so
// a gap is on the record; the run goes on to the next list.
func (d *Deps) SnapshotLists(ctx context.Context) error {
	c := d.CG.For(listsLoop)
	var errs []string
	first := d.now().Minute() < 15
	for _, l := range Lists {
		if l.Hourly && !first {
			continue
		}
		r, err := c.Raw(ctx, l.Path, l.Query)
		if err != nil && stopping(err) {
			return err
		}
		at := d.now()
		status := 0
		var body []byte
		if r != nil {
			status = r.Status
			if json.Valid(r.Body) {
				body = r.Body
			}
		}
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s %s: %v", l.Name, l.Query.Encode(), err))
			body = nil
		}
		var members []Member
		if body != nil {
			members = ParseMembers(l, body)
		}
		var items *int
		if body != nil {
			n := len(members)
			items = &n
		}
		if err := d.saveSnapshot(ctx, l, at, status, items, body, hashOf(r), members); err != nil {
			return err
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

func (d *Deps) saveSnapshot(ctx context.Context, l List, at time.Time, status int, items *int, body []byte, hash *string, members []Member) error {
	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var id int64
	if err := tx.QueryRow(ctx, `insert into list_snapshots (list, params, fetched_at, status, items, body, resp_hash)
		values ($1, $2, $3, $4, $5, $6, $7) returning id`, l.Name, l.Query.Encode(), at, status, items, nullJSON(body), hash).Scan(&id); err != nil {
		return err
	}
	day := at.UTC().Truncate(24 * time.Hour)
	for _, m := range members {
		if _, err := tx.Exec(ctx, `insert into list_members (snapshot_id, list, side, rank, fetched_at, kind, member, base_mint, name, symbol, price_usd, reserve_usd, volume_24h)
			values ($1, $2, $3, $4, $5, $6, $7, nullif($8, ''), nullif($9, ''), nullif($10, ''), $11, $12, $13) on conflict do nothing`,
			id, l.Name, m.Side+l.View, m.Rank, at, m.Kind, m.ID, m.BaseMint, m.Name, m.Symbol, m.PriceUSD, m.ReserveUSD, m.Volume24h); err != nil {
			return err
		}
		if m.Network != "" && m.Network != "solana" {
			continue // kept in the record; only Solana pools are followed (trending search covers every network)
		}
		var app int64
		followed := Followed(l.Name, m.ID)
		err := tx.QueryRow(ctx, `insert into list_appearances (list, side, day, kind, member, base_mint, first_seen_at, first_rank, price_usd, reserve_usd, followed, pool_created_at)
			values ($1, $2, $3, $4, $5, nullif($6, ''), $7, $8, $9, $10, $11, $12) on conflict (list, side, day, member) do nothing returning id`,
			l.Name, m.Side, day, m.Kind, m.ID, m.BaseMint, at, m.Rank, m.PriceUSD, m.ReserveUSD, followed, m.CreatedAt).Scan(&app)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // seen on this list earlier today
		}
		if err != nil {
			return err
		}
		if !followed {
			continue
		}
		for _, h := range Horizons {
			if _, err := tx.Exec(ctx, `insert into followups (appearance_id, horizon, due_at) values ($1, $2, $3) on conflict do nothing`,
				app, h.Key, at.Add(h.Dur)); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

// NewPoolsCut is the new pools rule (A2): a new pool is followed when the
// first byte of the SHA-256 of its address is under 71, about 500 of the
// roughly 1,800 seen a day (measured 4 Dec). The rule knows nothing of the
// pool, its time or its outcome, and anyone can recompute it.
const NewPoolsCut = 71

// Followed is whether a token's first appearance on list is followed:
// always, except on new pools, where the rule above decides.
func Followed(list, member string) bool {
	if list != "new_pools" {
		return true
	}
	h := sha256.Sum256([]byte(member))
	return h[0] < NewPoolsCut
}

// ParseMembers reads a list's members in the order shown. Pool lists rank
// from (Page-1)*20+1; top gainers and losers rank each side from 1.
func ParseMembers(l List, body []byte) []Member {
	var out []Member
	off := (max(l.Page, 1) - 1) * 20
	switch l.Kind {
	case "pool":
		var v struct {
			Data []struct {
				Attributes struct {
					Address string                     `json:"address"`
					Name    string                     `json:"name"`
					Price   json.RawMessage            `json:"base_token_price_usd"`
					Reserve json.RawMessage            `json:"reserve_in_usd"`
					Volume  map[string]json.RawMessage `json:"volume_usd"`
					Created *time.Time                 `json:"pool_created_at"`
				} `json:"attributes"`
				Relationships struct {
					Network struct {
						Data struct {
							ID string `json:"id"`
						} `json:"data"`
					} `json:"network"`
					Base struct {
						Data struct {
							ID string `json:"id"`
						} `json:"data"`
					} `json:"base_token"`
				} `json:"relationships"`
			} `json:"data"`
			Included []struct {
				ID         string `json:"id"`
				Attributes struct {
					Name   string `json:"name"`
					Symbol string `json:"symbol"`
				} `json:"attributes"`
			} `json:"included"`
		}
		if json.Unmarshal(body, &v) != nil {
			return nil
		}
		tok := map[string][2]string{}
		for _, t := range v.Included {
			tok[t.ID] = [2]string{t.Attributes.Name, t.Attributes.Symbol}
		}
		for i, p := range v.Data {
			a := p.Attributes
			if a.Address == "" {
				continue
			}
			bid := p.Relationships.Base.Data.ID
			m := Member{Rank: off + i + 1, Kind: "pool", ID: a.Address, BaseMint: strings.TrimPrefix(bid, "solana_"), Name: a.Name,
				PriceUSD: numOf(a.Price), ReserveUSD: numOf(a.Reserve), Volume24h: numOf(a.Volume["h24"]), CreatedAt: a.Created,
				Network: p.Relationships.Network.Data.ID}
			if t, ok := tok[bid]; ok {
				m.Symbol = t[1]
			}
			out = append(out, m)
		}
	case "coin":
		var v struct {
			Coins []struct {
				Item struct {
					ID     string `json:"id"`
					Name   string `json:"name"`
					Symbol string `json:"symbol"`
					Data   struct {
						Price json.RawMessage `json:"price"`
					} `json:"data"`
				} `json:"item"`
			} `json:"coins"`
			Gainers []coinMove `json:"top_gainers"`
			Losers  []coinMove `json:"top_losers"`
		}
		if json.Unmarshal(body, &v) != nil {
			return nil
		}
		for i, c := range v.Coins {
			if c.Item.ID == "" {
				continue
			}
			out = append(out, Member{Rank: off + i + 1, Kind: "coin", ID: c.Item.ID, Name: c.Item.Name, Symbol: c.Item.Symbol, PriceUSD: numOf(c.Item.Data.Price)})
		}
		for _, side := range []struct {
			name string
			xs   []coinMove
		}{{"gainers", v.Gainers}, {"losers", v.Losers}} {
			for i, c := range side.xs {
				if c.ID == "" {
					continue
				}
				out = append(out, Member{Side: side.name, Rank: i + 1, Kind: "coin", ID: c.ID, Name: c.Name, Symbol: c.Symbol,
					PriceUSD: numOf(c.USD), Volume24h: numOf(c.Vol)})
			}
		}
	}
	return out
}

type coinMove struct {
	ID     string          `json:"id"`
	Name   string          `json:"name"`
	Symbol string          `json:"symbol"`
	USD    json.RawMessage `json:"usd"`
	Vol    json.RawMessage `json:"usd_24h_vol"`
}

// numOf reads a number sent as a number or as a decimal string.
func numOf(b json.RawMessage) *float64 {
	s := strings.Trim(strings.TrimSpace(string(b)), `"`)
	if s == "" || s == "null" {
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	return &v
}

func nullJSON(b []byte) any {
	if b == nil {
		return nil
	}
	return string(b)
}
