package collect

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// categoriesLoop reads Narratives' daily inputs.
const categoriesLoop = "categories"

// Category settings.
const (
	// OnchainCategoryPages bounds the onchain categories read in a day.
	OnchainCategoryPages = 10
	// OnchainCategoryPools is how many onchain categories, busiest by 24-hour
	// volume, have their Solana pools read each day (one call each).
	OnchainCategoryPools = 50
	// OnchainCategorySolana is how many Solana pools a group's pools read
	// aims for: a second page is read when the first holds fewer.
	OnchainCategorySolana = 20
)

// Categories reads, once a UTC day: every coin category's totals, the
// whole market (/global), the onchain categories page by page, and the
// Solana pools of the OnchainCategoryPools busiest of them. Each answer is
// kept whole and by row. A read already saved today is not made again, so
// a run stopped part way goes on from there.
func (d *Deps) Categories(ctx context.Context) error {
	c := d.CG.For(categoriesLoop)
	day := d.now().Truncate(24 * time.Hour)
	done := map[string]bool{}
	rows, err := d.DB.Query(ctx, `select source || '/' || key from category_reads where day = $1 and status = 200`, day)
	if err != nil {
		return err
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return err
		}
		done[k] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	// read makes one call unless it was answered today, saves the answer,
	// and hands a good body to parse inside the same transaction. A failed
	// answer is saved as its status and noted; the run goes on.
	var errs []string
	read := func(source, key, path string, q url.Values, parse func(tx execer, body []byte) error) (bool, error) {
		if done[source+"/"+key] {
			return false, nil
		}
		r, err := c.Raw(ctx, path, q)
		if err != nil && (stopping(err) || r == nil) {
			return false, err
		}
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s %s: %v", source, key, err))
		}
		var body []byte
		status := r.Status
		if err == nil && json.Valid(r.Body) {
			body = r.Body
		}
		tx, terr := d.DB.Begin(ctx)
		if terr != nil {
			return false, terr
		}
		defer tx.Rollback(ctx)
		if _, terr := tx.Exec(ctx, `insert into category_reads (day, source, key, fetched_at, status, body, resp_hash) values ($1, $2, $3, $4, $5, $6, $7)
			on conflict (day, source, key) do update set fetched_at = excluded.fetched_at, status = excluded.status, body = excluded.body, resp_hash = excluded.resp_hash`,
			day, source, key, d.now(), status, nullJSON(body), hashOf(r)); terr != nil {
			return false, terr
		}
		if body != nil {
			if perr := parse(tx, body); perr != nil {
				return false, fmt.Errorf("%s %s: %w", source, key, perr)
			}
		}
		if terr := tx.Commit(ctx); terr != nil {
			return false, terr
		}
		return true, nil
	}

	if _, err := read("coins_categories", "", "/coins/categories", nil, func(tx execer, b []byte) error { return saveCategoryTotals(ctx, tx, day, b) }); err != nil {
		return err
	}
	if _, err := read("global", "", "/global", nil, func(execer, []byte) error { return nil }); err != nil {
		return err
	}
	if err := d.saveGlobalDays(ctx); err != nil {
		return err
	}
	for page := 1; page <= OnchainCategoryPages; page++ {
		key := strconv.Itoa(page)
		n := -1
		if _, err := read("onchain_categories", key, "/onchain/categories", url.Values{"page": {key}}, func(tx execer, b []byte) error {
			var err error
			n, err = saveOnchainCategories(ctx, tx, day, page, b)
			return err
		}); err != nil {
			return err
		}
		if n == -1 { // read earlier today: how many it held is in the table
			if err := d.DB.QueryRow(ctx, `select count(*) from onchain_categories where day = $1 and page = $2`, day, page).Scan(&n); err != nil {
				return err
			}
		}
		if n == 0 {
			break
		}
	}
	ids, err := d.busiestOnchainCategories(ctx, day)
	if err != nil {
		return err
	}
	// The pools endpoint has no network filter, so a page holds every
	// network's busiest pools; a second page is read when the first holds
	// fewer than OnchainCategorySolana Solana pools.
	for _, id := range ids {
		for page := 1; page <= 2; page++ {
			key := id
			if page > 1 {
				var sol, all int
				if err := d.DB.QueryRow(ctx, `select count(*) filter (where network = 'solana'), count(*) from onchain_category_pools where day = $1 and category_id = $2`,
					day, id).Scan(&sol, &all); err != nil {
					return err
				}
				if sol >= OnchainCategorySolana || all < 20 {
					break
				}
				key = fmt.Sprintf("%s/%d", id, page)
			}
			q := url.Values{"include": {"base_token"}, "page": {strconv.Itoa(page)}}
			if _, err := read("onchain_category_pools", key, "/onchain/categories/"+url.PathEscape(id)+"/pools", q, func(tx execer, b []byte) error {
				for _, m := range ParseMembers(List{Kind: "pool", Page: page}, b) {
					if _, err := tx.Exec(ctx, `insert into onchain_category_pools (day, category_id, rank, pool, base_mint, name, price_usd, reserve_usd, volume_24h, network)
						values ($1, $2, $3, $4, nullif($5, ''), nullif($6, ''), $7, $8, $9, nullif($10, '')) on conflict do nothing`,
						day, id, m.Rank, m.ID, m.BaseMint, m.Name, m.PriceUSD, m.ReserveUSD, m.Volume24h, poolNetwork(m)); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				return err
			}
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

// globalDay reads the whole market's value and its one-day volume, in US
// dollars, from a /global answer. ok is false when the answer has no value
// above 0.
func globalDay(body []byte) (mcap float64, volume *float64, ok bool) {
	var v struct {
		Data struct {
			Cap    map[string]json.RawMessage `json:"total_market_cap"`
			Volume map[string]json.RawMessage `json:"total_volume"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &v); err != nil {
		return 0, nil, false
	}
	c := numOf(v.Data.Cap["usd"])
	if c == nil || *c <= 0 {
		return 0, nil, false
	}
	return *c, numOf(v.Data.Volume["usd"]), true
}

// saveGlobalDays keeps the whole market's day from each saved /global
// answer that has none yet. The whole market's history is read only once.
// Without these days it would end on the day before that read, and a
// group's share of the market could not be worked out after it.
func (d *Deps) saveGlobalDays(ctx context.Context) error {
	rows, err := d.DB.Query(ctx, `select r.day, r.body from category_reads r where r.source = 'global' and r.status = 200 and r.body is not null
		and not exists (select 1 from coin_days c where c.coin_id = $1 and c.day = r.day) order by 1`, Global)
	if err != nil {
		return err
	}
	type day struct {
		day  time.Time
		body []byte
	}
	var days []day
	for rows.Next() {
		var x day
		if err := rows.Scan(&x.day, &x.body); err != nil {
			rows.Close()
			return err
		}
		days = append(days, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, x := range days {
		mcap, volume, ok := globalDay(x.body)
		if !ok {
			continue
		}
		if _, err := d.DB.Exec(ctx, `insert into coin_days (coin_id, day, market_cap, volume, source) values ($1, $2, $3, $4, 'global')
			on conflict do nothing`, Global, x.day, mcap, volume); err != nil {
			return err
		}
	}
	return nil
}

// poolNetwork is the network CoinGecko names for a pool, or, when it names
// none, the base token's prefix (Solana mints are kept without theirs).
func poolNetwork(m Member) string {
	if m.Network != "" {
		return m.Network
	}
	if i := strings.Index(m.BaseMint, "_"); i > 0 {
		return m.BaseMint[:i]
	}
	if m.BaseMint != "" {
		return "solana"
	}
	return ""
}

func (d *Deps) busiestOnchainCategories(ctx context.Context, day time.Time) ([]string, error) {
	rows, err := d.DB.Query(ctx, `select category_id from onchain_categories where day = $1
		order by volume_24h desc nulls last, category_id limit $2`, day, OnchainCategoryPools)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func saveCategoryTotals(ctx context.Context, tx execer, day time.Time, b []byte) error {
	var v []struct {
		ID        string          `json:"id"`
		Name      string          `json:"name"`
		MarketCap json.RawMessage `json:"market_cap"`
		Change    json.RawMessage `json:"market_cap_change_24h"`
		Volume    json.RawMessage `json:"volume_24h"`
		Top3      []string        `json:"top_3_coins_id"`
		Updated   *time.Time      `json:"updated_at"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	for _, x := range v {
		if x.ID == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `insert into category_totals (day, category_id, name, market_cap, change_24h, volume_24h, top_3, updated_at)
			values ($1, $2, $3, $4, $5, $6, $7, $8) on conflict do nothing`,
			day, x.ID, x.Name, numOf(x.MarketCap), numOf(x.Change), numOf(x.Volume), x.Top3, x.Updated); err != nil {
			return err
		}
	}
	return nil
}

func saveOnchainCategories(ctx context.Context, tx execer, day time.Time, page int, b []byte) (int, error) {
	var v struct {
		Data []struct {
			ID         string `json:"id"`
			Attributes struct {
				Name    string          `json:"name"`
				Reserve json.RawMessage `json:"reserve_in_usd"`
				FDV     json.RawMessage `json:"fdv_usd"`
				Volume  json.RawMessage `json:"h24_volume_usd"`
				Tx      json.RawMessage `json:"h24_tx_count"`
				Change  json.RawMessage `json:"volume_change_percentage"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return 0, err
	}
	n := 0
	for _, x := range v.Data {
		if x.ID == "" {
			continue
		}
		a := x.Attributes
		var txs *int64
		if f := numOf(a.Tx); f != nil {
			t := int64(*f)
			txs = &t
		}
		var change any
		if len(a.Change) > 0 && string(a.Change) != "null" {
			change = string(a.Change)
		}
		if _, err := tx.Exec(ctx, `insert into onchain_categories (day, category_id, name, page, reserve_usd, fdv_usd, volume_24h, tx_24h, volume_change)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9) on conflict do nothing`,
			day, x.ID, a.Name, page, numOf(a.Reserve), numOf(a.FDV), numOf(a.Volume), txs, change); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
