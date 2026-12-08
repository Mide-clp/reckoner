package collect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/mide-clp/half-life/core/internal/cg"
)

// Narratives' loops.
const (
	membersLoop = "narratives.members"
	historyLoop = "narratives.history"
)

// Screen settings: the 60 largest CoinGecko categories by market value
// with 8 or more members, each one's 25 largest members.
const (
	ScreenSize       = 60
	ScreenMinMembers = 8
	MembersKept      = 25
	// HistoryPerRun bounds the one-off history reads a run.
	HistoryPerRun = 150
)

// ScreenStill is the 30-day move, in percent, under which a coin counts as
// sitting still. A group where half or more of its coins sit still is left
// out of the screen.
const ScreenStill = 5.0

// ScreenFrom is the first day the screen may be picked: the members as they
// were on 5 December 2026.
var ScreenFrom = time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)

// Bitcoin is what every narrative is measured against; Global is the whole
// market's history, kept under this id in coin_days.
const (
	Bitcoin = "bitcoin"
	Global  = "_global"
)

// screenSkips are the categories left out of the screen, with the reason
// stored beside each: their coins follow a price outside crypto or another
// coin, or the category is a holding or a label rather than a theme.
var screenSkips = []struct {
	re  *regexp.Regexp
	why string
}{
	// yield-bearing tokens are dollar tokens that pay interest; real-world
	// assets are mostly tokenized credit and funds. Both looked far ahead of
	// Bitcoin on 5 Dec only because Bitcoin had fallen 44% in 30 days.
	{regexp.MustCompile(`stablecoin|synthetic-dollar|yield-bearing`), "stablecoins follow the dollar"},
	{regexp.MustCompile(`tokeniz|treasur|gold|commodit|credit|money-market|stocks|securitize|^real-world-assets`), "tokenized assets follow a price outside crypto"},
	{regexp.MustCompile(`wrapped|bridged`), "wrapped and bridged coins follow another coin"},
	{regexp.MustCompile(`portfolio`), "an investor's holdings, not a theme"},
	{regexp.MustCompile(`^binance-|coinlist|made-in-|alleged-sec|compliant`), "a listing programme or label, not a theme"},
}

func screenSkip(id string) string {
	for _, s := range screenSkips {
		if s.re.MatchString(id) {
			return s.why
		}
	}
	return ""
}

// Members freezes, once a UTC day, the 25 largest members of each screened
// category and Bitcoin's day. On the first day with category totals it
// picks the screen: categories largest first, the skipped ones left out,
// each read once; those with 8 or more members are kept until there are
// 60. A run stopped part way goes on from the categories not yet read.
func (d *Deps) Members(ctx context.Context) error {
	c := d.CG.For(membersLoop)
	day := d.now().Truncate(24 * time.Hour)
	var screened int
	if err := d.DB.QueryRow(ctx, `select count(*) from narrative_screen`).Scan(&screened); err != nil {
		return err
	}
	have := func(cat string) (int, error) {
		var n int
		err := d.DB.QueryRow(ctx, `select count(*) from category_members where day = $1 and category_id = $2`, day, cat).Scan(&n)
		return n, err
	}
	read := func(cat string) (int, error) {
		r, err := c.Raw(ctx, "/coins/markets", url.Values{"vs_currency": {"usd"}, "category": {cat}, "order": {"market_cap_desc"},
			"per_page": {fmt.Sprint(MembersKept)}, "page": {"1"}, "price_change_percentage": {"7d,30d"}})
		if err != nil {
			return 0, fmt.Errorf("members of %s: %w", cat, err)
		}
		return d.saveMembers(ctx, day, cat, r.Body, hashOf(r))
	}
	if screened == 0 {
		if day.Before(ScreenFrom) {
			return nil
		}
		if err := d.pickScreen(ctx, day, have, read); err != nil {
			return err
		}
	} else {
		rows, err := d.DB.Query(ctx, `select category_id from narrative_screen order by rank`)
		if err != nil {
			return err
		}
		var cats []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			cats = append(cats, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		var errs []error
		for _, cat := range cats {
			n, err := have(cat)
			if err != nil {
				return err
			}
			if n > 0 {
				continue
			}
			if _, err := read(cat); err != nil {
				if stopping(err) {
					return err
				}
				errs = append(errs, err)
			}
		}
		if len(errs) > 0 {
			return errors.Join(errs...)
		}
	}
	var btc int
	if err := d.DB.QueryRow(ctx, `select count(*) from coin_days where coin_id = $1 and day = $2`, Bitcoin, day).Scan(&btc); err != nil {
		return err
	}
	if btc == 0 {
		r, err := c.Raw(ctx, "/coins/markets", url.Values{"vs_currency": {"usd"}, "ids": {Bitcoin}})
		if err != nil {
			return fmt.Errorf("bitcoin: %w", err)
		}
		if _, err := d.saveMarkets(ctx, day, r.Body); err != nil {
			return err
		}
	}
	return d.leftOut(ctx, c, day)
}

// LeftOutGroups are CoinGecko's groups whose coins follow the dollar, a price
// outside crypto, or another coin. These are stablecoins, fund-like coins
// (index tokens, tokenized funds, treasuries, credit, stocks and commodities),
// and wrapped, bridged and staked coins. They never count in a narrative.
// Every coin among the 250 largest of the first leftOutAlways groups is left
// out. CoinGecko also tags some coins that only have a wrapped or staked copy
// (SPX6900 in bridged-tokens, Lista in liquid-staking-tokens on 5 Dec). So in
// the other groups, a coin is left out only when its own id or name says it is
// wrapped, bridged or staked.
var LeftOutGroups = []string{"stablecoins", "synthetic-dollar", "yield-bearing-stablecoins", "bridged-stablecoins",
	// fund-like: a basket or an asset held for its holders
	"defi-index", "defi-pulse-index-dpi", "index-coop-metaverse-index", "nft-index",
	"tokenized-exchange-traded-funds-etfs", "tokenized-exchange-traded-product-etps", "tokenized-commodity-exchange-traded-products-etps",
	"tokenized-closed-end-funds-cefs", "tokenized-money-market-fund-mmfs", "tokenized-treasuries", "tokenized-non-us-government-securities",
	"tokenized-credit", "tokenized-private-credit", "tokenized-stock", "tokenized-pre-ipo-stocks", "tokenized-gold", "tokenized-silver",
	"tokenized-commodities", "tokenized-bank-deposit",
	"wrapped-tokens", "bridged-tokens", "liquid-staking-tokens", "liquid-restaking-tokens", "liquid-staked-eth", "liquid-staked-sol", "liquid-staked-btc"}

// leftOutAlways is how many of LeftOutGroups leave out every coin in them.
const leftOutAlways = 23

var wrappedName = regexp.MustCompile(`(?i)wrap|bridg|stak|^w[a-z]{2,4}$`)

// LeftOutCoin says whether a coin in group g of LeftOutGroups is left out.
func LeftOutCoin(gi int, id, name string) bool {
	return gi < leftOutAlways || wrappedName.MatchString(id) || wrappedName.MatchString(name)
}

// leftOut decides, once a UTC day, which coins no narrative counts. Each
// group's answer is kept whole; a run stopped part way goes on from the
// groups not yet read. The day is marked complete once every group is in.
func (d *Deps) leftOut(ctx context.Context, c *cg.Caller, day time.Time) error {
	var done int
	if err := d.DB.QueryRow(ctx, `select count(*) from coins_left_out_days where day = $1`, day).Scan(&done); err != nil || done > 0 {
		return err
	}
	for gi, g := range LeftOutGroups {
		var have int
		if err := d.DB.QueryRow(ctx, `select count(*) from category_reads where day = $1 and source = 'left_out_group' and key = $2 and status = 200`, day, g).Scan(&have); err != nil {
			return err
		}
		if have > 0 {
			continue
		}
		r, err := c.Raw(ctx, "/coins/markets", url.Values{"vs_currency": {"usd"}, "category": {g}, "order": {"market_cap_desc"}, "per_page": {"250"}, "page": {"1"}})
		if err != nil {
			return fmt.Errorf("left-out group %s: %w", g, err)
		}
		var rows []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if err := json.Unmarshal(r.Body, &rows); err != nil {
			return fmt.Errorf("left-out group %s: %w", g, err)
		}
		tx, err := d.DB.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into category_reads (day, source, key, fetched_at, status, body, resp_hash) values ($1, 'left_out_group', $2, $3, $4, $5, $6)
			on conflict (day, source, key) do update set fetched_at = excluded.fetched_at, status = excluded.status, body = excluded.body, resp_hash = excluded.resp_hash`,
			day, g, d.now(), r.Status, nullJSON(r.Body), hashOf(r)); err != nil {
			tx.Rollback(ctx)
			return err
		}
		for _, x := range rows {
			if x.ID == "" || !LeftOutCoin(gi, x.ID, x.Name) {
				continue
			}
			if _, err := tx.Exec(ctx, `insert into coins_left_out (day, coin_id, reason) values ($1, $2, $3) on conflict do nothing`,
				day, x.ID, "in CoinGecko's "+g+" group"); err != nil {
				tx.Rollback(ctx)
				return err
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	_, err := d.DB.Exec(ctx, `insert into coins_left_out_days (day, groups, at) values ($1, $2, $3) on conflict do nothing`, day, len(LeftOutGroups), d.now())
	return err
}

// pickScreen picks the screen from today's category totals; with none yet
// it waits for the categories loop.
func (d *Deps) pickScreen(ctx context.Context, day time.Time, have func(string) (int, error), read func(string) (int, error)) error {
	rows, err := d.DB.Query(ctx, `select category_id, coalesce(name, ''), market_cap from category_totals
		where day = $1 and market_cap > 0 order by market_cap desc, category_id`, day)
	if err != nil {
		return err
	}
	type cat struct {
		id, name string
		mcap     float64
	}
	var all []cat
	for rows.Next() {
		var x cat
		if err := rows.Scan(&x.id, &x.name, &x.mcap); err != nil {
			rows.Close()
			return err
		}
		all = append(all, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(all) == 0 {
		return nil // today's totals are not in yet
	}
	type kept struct {
		cat
		n int
	}
	var keep []kept
	for _, x := range all {
		if len(keep) == ScreenSize {
			break
		}
		if why := screenSkip(x.id); why != "" {
			if _, err := d.DB.Exec(ctx, `insert into narrative_screen_skips (category_id, name, market_cap, reason, picked_on)
				values ($1, $2, $3, $4, $5) on conflict do nothing`, x.id, x.name, x.mcap, why, day); err != nil {
				return err
			}
			continue
		}
		n, err := have(x.id)
		if err != nil {
			return err
		}
		if n == 0 {
			var skipped int
			if err := d.DB.QueryRow(ctx, `select count(*) from narrative_screen_skips where category_id = $1`, x.id).Scan(&skipped); err != nil {
				return err
			}
			if skipped > 0 {
				continue // read earlier today and found too small
			}
			if n, err = read(x.id); err != nil {
				return err // the screen must be read in order; the next run goes on from here
			}
		}
		if n < ScreenMinMembers {
			if _, err := d.DB.Exec(ctx, `insert into narrative_screen_skips (category_id, name, market_cap, reason, picked_on)
				values ($1, $2, $3, $4, $5) on conflict do nothing`, x.id, x.name, x.mcap, fmt.Sprintf("%d members, fewer than %d", n, ScreenMinMembers), day); err != nil {
				return err
			}
			continue
		}
		// a group whose coins mostly sit still follows the dollar or another
		// price, whatever its name: against a falling Bitcoin it would look
		// far ahead while its coins did nothing (morpho-ecosystem, 5 Dec)
		var flat, moved int
		if err := d.DB.QueryRow(ctx, `select count(*) filter (where abs(change_30d) < $3), count(change_30d) from category_members
			where day = $1 and category_id = $2`, day, x.id, ScreenStill).Scan(&flat, &moved); err != nil {
			return err
		}
		if moved > 0 && flat*2 >= moved {
			if _, err := d.DB.Exec(ctx, `insert into narrative_screen_skips (category_id, name, market_cap, reason, picked_on)
				values ($1, $2, $3, $4, $5) on conflict do nothing`, x.id, x.name, x.mcap,
				fmt.Sprintf("%d of its %d coins moved less than %g%% in 30 days: they follow the dollar or another price", flat, moved, ScreenStill), day); err != nil {
				return err
			}
			continue
		}
		keep = append(keep, kept{x, n})
	}
	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for i, k := range keep {
		if _, err := tx.Exec(ctx, `insert into narrative_screen (category_id, name, rank, market_cap, members, picked_on) values ($1, $2, $3, $4, $5, $6)`,
			k.id, k.name, i+1, k.mcap, k.n, day); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

type marketRow struct {
	ID          string          `json:"id"`
	Symbol      string          `json:"symbol"`
	Name        string          `json:"name"`
	Price       json.RawMessage `json:"current_price"`
	MarketCap   json.RawMessage `json:"market_cap"`
	Volume      json.RawMessage `json:"total_volume"`
	Change7d    json.RawMessage `json:"price_change_percentage_7d_in_currency"`
	Change30d   json.RawMessage `json:"price_change_percentage_30d_in_currency"`
	ATH         json.RawMessage `json:"ath"`
	LastUpdated *time.Time      `json:"last_updated"`
}

// saveMembers keeps one category's markets answer as that day's members
// and each member's day; it returns how many members it held.
func (d *Deps) saveMembers(ctx context.Context, day time.Time, cat string, body []byte, hash *string) (int, error) {
	var v []marketRow
	if err := json.Unmarshal(body, &v); err != nil {
		return 0, fmt.Errorf("members of %s: %w", cat, err)
	}
	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	n := 0
	for _, x := range v {
		if x.ID == "" {
			continue
		}
		n++
		if _, err := tx.Exec(ctx, `insert into category_members (day, category_id, rank, coin_id, symbol, name, price_usd, market_cap, volume_24h,
			change_7d, change_30d, ath_usd, last_updated, fetched_at, resp_hash) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
			on conflict do nothing`, day, cat, n, x.ID, x.Symbol, x.Name, numOf(x.Price), numOf(x.MarketCap), numOf(x.Volume),
			numOf(x.Change7d), numOf(x.Change30d), numOf(x.ATH), x.LastUpdated, d.now(), hash); err != nil {
			return 0, err
		}
		if err := saveMarketDay(ctx, tx, day, x); err != nil {
			return 0, err
		}
	}
	if n == 0 {
		// an empty category still counts as read today
		if _, err := tx.Exec(ctx, `insert into narrative_screen_skips (category_id, reason, picked_on) values ($1, 'no members', $2)
			on conflict do nothing`, cat, day); err != nil {
			return 0, err
		}
	}
	return n, tx.Commit(ctx)
}

func (d *Deps) saveMarkets(ctx context.Context, day time.Time, body []byte) (int, error) {
	var v []marketRow
	if err := json.Unmarshal(body, &v); err != nil {
		return 0, err
	}
	for _, x := range v {
		if err := saveMarketDay(ctx, d.DB, day, x); err != nil {
			return 0, err
		}
	}
	return len(v), nil
}

func saveMarketDay(ctx context.Context, q execer, day time.Time, x marketRow) error {
	_, err := q.Exec(ctx, `insert into coin_days (coin_id, day, price_usd, market_cap, volume, source) values ($1, $2, $3, $4, $5, 'markets')
		on conflict do nothing`, x.ID, day, numOf(x.Price), numOf(x.MarketCap), numOf(x.Volume))
	return err
}

// History reads, once per coin, the daily history of Bitcoin, the whole
// market and every member of a screened category, HistoryPerRun a run.
// Only CoinGecko's midnight points are kept, one a day. A coin CoinGecko
// does not know (4xx other than 429) is not asked again; a failed or
// throttled read is.
func (d *Deps) History(ctx context.Context) error {
	c := d.CG.For(historyLoop)
	rows, err := d.DB.Query(ctx, `with want as (
			select $1::text as coin_id, 0 as o union all select $2, 1
			union all select distinct m.coin_id, 2 from category_members m join narrative_screen s using (category_id))
		select coin_id from (select coin_id, min(o) o from want group by coin_id) w
		where (select count(*) from narrative_screen) > 0
		  and not exists (select 1 from coin_history_reads h where h.coin_id = w.coin_id
			and (h.status = 200 or (h.status between 400 and 499 and h.status <> 429)))
		order by o, coin_id limit $3`, Bitcoin, Global, HistoryPerRun)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var errs []error
	for _, id := range ids {
		path := "/coins/" + url.PathEscape(id) + "/market_chart"
		if id == Global {
			path = "/global/market_cap_chart"
		}
		r, err := c.Raw(ctx, path, url.Values{"vs_currency": {"usd"}, "days": {"max"}})
		if err != nil && (stopping(err) || r == nil) {
			return err
		}
		status := r.Status
		var points []dayPoint
		if err == nil {
			if points, err = parseHistory(id, r.Body); err != nil {
				status = 0
			}
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("history of %s: %w", id, err))
		}
		if serr := d.saveHistory(ctx, id, status, points, hashOf(r)); serr != nil {
			return serr
		}
	}
	return errors.Join(errs...)
}

type dayPoint struct {
	day                 time.Time
	price, mcap, volume *float64
}

// parseHistory keeps one point a UTC day, the one at midnight; the last
// point of a history read is "now" and is left out.
func parseHistory(id string, body []byte) ([]dayPoint, error) {
	var v struct {
		Prices  [][2]*float64 `json:"prices"`
		Caps    [][2]*float64 `json:"market_caps"`
		Volumes [][2]*float64 `json:"total_volumes"`
		Chart   *struct {
			Caps    [][2]*float64 `json:"market_cap"`
			Volumes [][2]*float64 `json:"volume"`
		} `json:"market_cap_chart"`
	}
	if err := json.Unmarshal(body, &v); err != nil {
		return nil, err
	}
	if v.Chart != nil {
		v.Caps, v.Volumes = v.Chart.Caps, v.Chart.Volumes
	}
	by := map[int64]*dayPoint{}
	var order []int64
	put := func(xs [][2]*float64, set func(p *dayPoint, x *float64)) {
		for _, x := range xs {
			if x[0] == nil {
				continue
			}
			ms := int64(*x[0])
			if ms%86_400_000 != 0 {
				continue
			}
			p := by[ms]
			if p == nil {
				p = &dayPoint{day: time.UnixMilli(ms).UTC()}
				by[ms] = p
				order = append(order, ms)
			}
			set(p, x[1])
		}
	}
	put(v.Prices, func(p *dayPoint, x *float64) { p.price = x })
	put(v.Caps, func(p *dayPoint, x *float64) { p.mcap = x })
	put(v.Volumes, func(p *dayPoint, x *float64) { p.volume = x })
	if len(order) == 0 && id != Global && len(v.Prices) == 0 && len(v.Caps) == 0 {
		return nil, fmt.Errorf("no points")
	}
	out := make([]dayPoint, 0, len(order))
	for _, ms := range order {
		out = append(out, *by[ms])
	}
	return out, nil
}

func (d *Deps) saveHistory(ctx context.Context, id string, status int, points []dayPoint, hash *string) error {
	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var first, last *time.Time
	if len(points) > 0 {
		days := make([]time.Time, len(points))
		price := make([]*float64, len(points))
		mcap := make([]*float64, len(points))
		vol := make([]*float64, len(points))
		for i, p := range points {
			days[i], price[i], mcap[i], vol[i] = p.day, p.price, p.mcap, p.volume
			if first == nil || p.day.Before(*first) {
				first = &points[i].day
			}
			if last == nil || p.day.After(*last) {
				last = &points[i].day
			}
		}
		if _, err := tx.Exec(ctx, `insert into coin_days (coin_id, day, price_usd, market_cap, volume, source)
			select $1, d::date, p, m, v, 'history' from unnest($2::timestamptz[], $3::float8[], $4::float8[], $5::float8[]) as t(d, p, m, v)
			on conflict (coin_id, day) do nothing`, id, days, price, mcap, vol); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `insert into coin_history_reads (coin_id, fetched_at, status, points, first_day, last_day, resp_hash)
		values ($1, $2, $3, $4, $5, $6, $7) on conflict (coin_id) do update set fetched_at = excluded.fetched_at, status = excluded.status,
		points = excluded.points, first_day = excluded.first_day, last_day = excluded.last_day, resp_hash = excluded.resp_hash`,
		id, d.now(), status, len(points), first, last, hash); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// pricesLoop reads, once a UTC day, the price of every coin frozen in a
// named narrative, so its result can be worked out from its own coins
// even when they leave the category's largest 25.
const pricesLoop = "narratives.prices"

// CallPrices reads today's price of every coin in a named narrative that
// has none today, 250 a call.
func (d *Deps) CallPrices(ctx context.Context) error {
	day := d.now().Truncate(24 * time.Hour)
	rows, err := d.DB.Query(ctx, `select distinct m.coin_id from narrative_call_members m
		where not exists (select 1 from coin_days c where c.coin_id = m.coin_id and c.day = $1) order by 1`, day)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	c := d.CG.For(pricesLoop)
	for i := 0; i < len(ids); i += 250 {
		batch := ids[i:min(i+250, len(ids))]
		r, err := c.Raw(ctx, "/coins/markets", url.Values{"vs_currency": {"usd"}, "ids": {strings.Join(batch, ",")}, "per_page": {"250"}})
		if err != nil {
			return fmt.Errorf("prices of named narratives' coins: %w", err)
		}
		if _, err := d.saveMarkets(ctx, day, r.Body); err != nil {
			return err
		}
	}
	return nil
}
