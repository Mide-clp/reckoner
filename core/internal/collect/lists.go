package collect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// listsLoop snapshots CoinGecko's own lists.
const listsLoop = "lists"

// List is one of CoinGecko's lists, as one request.
type List struct {
	Name  string
	Path  string
	Query url.Values
}

// Lists are the lists saved on every run: what CoinGecko showed as trending
// or new at that moment. None can be read for a past time.
var Lists = []List{
	{"trending_pools", "/onchain/networks/solana/trending_pools", url.Values{"include": {"base_token"}, "duration": {"5m"}}},
	{"trending_pools", "/onchain/networks/solana/trending_pools", url.Values{"include": {"base_token"}, "duration": {"1h"}}},
	{"trending_pools", "/onchain/networks/solana/trending_pools", url.Values{"include": {"base_token"}, "duration": {"6h"}}},
	{"trending_pools", "/onchain/networks/solana/trending_pools", url.Values{"include": {"base_token"}, "duration": {"24h"}}},
	{"new_pools", "/onchain/networks/solana/new_pools", url.Values{"include": {"base_token"}}},
	{"trending_search_pools", "/onchain/pools/trending_search", url.Values{"include": {"base_token"}}},
	{"search_trending", "/search/trending", nil},
	{"top_gainers_losers", "/coins/top_gainers_losers", url.Values{"vs_currency": {"usd"}}},
}

// SnapshotLists reads every list once and saves each answer whole, with
// when it was read. A list that fails is saved as its status, so a gap is
// on the record; the run goes on to the next list.
func (d *Deps) SnapshotLists(ctx context.Context) error {
	c := d.CG.For(listsLoop)
	var errs []string
	for _, l := range Lists {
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
			errs = append(errs, fmt.Sprintf("%s %s: %v", l.Name, l.Query.Get("duration"), err))
			body = nil
		}
		var items *int
		if body != nil {
			if n, ok := countItems(body); ok {
				items = &n
			}
		}
		if _, err := d.DB.Exec(ctx, `insert into list_snapshots (list, params, fetched_at, status, items, body, resp_hash)
			values ($1, $2, $3, $4, $5, $6, $7)`, l.Name, l.Query.Encode(), at, status, items, nullJSON(body), hashOf(r)); err != nil {
			return err
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// countItems is the length of the answer's main list: data, coins (search
// trending) or top_gainers plus top_losers.
func countItems(b []byte) (int, bool) {
	var v struct {
		Data       json.RawMessage   `json:"data"`
		Coins      []json.RawMessage `json:"coins"`
		TopGainers []json.RawMessage `json:"top_gainers"`
		TopLosers  []json.RawMessage `json:"top_losers"`
	}
	if json.Unmarshal(b, &v) != nil {
		return 0, false
	}
	var data []json.RawMessage
	if len(v.Data) > 0 && json.Unmarshal(v.Data, &data) == nil {
		return len(data), true
	}
	if v.Coins != nil {
		return len(v.Coins), true
	}
	if v.TopGainers != nil || v.TopLosers != nil {
		return len(v.TopGainers) + len(v.TopLosers), true
	}
	return 0, false
}

func nullJSON(b []byte) any {
	if b == nil {
		return nil
	}
	return string(b)
}
