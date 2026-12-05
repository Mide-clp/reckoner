//go:build tools

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/half-life/core/internal/app"
	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/store"
)

// runProbeMap maps what the CoinGecko key can do for Solana: one or a few
// calls per endpoint family, printing the status, size, field names, how many
// items came back and the time range of any series in the answer. It never
// prints a value: every address-shaped part of a path or error is masked, and
// sample addresses (a pool, a large holder's wallet) live in memory only.
func runProbeMap(ctx context.Context, cfg Config) error {
	if cfg.CGKey() == "" {
		return fmt.Errorf("the CoinGecko key file is empty or missing")
	}
	clients.UserAgent = app.UserAgent
	pc := clients.NewClients("")
	pc.HTTP.UserAgent = app.UserAgent
	c := cg.New(pc.HTTP, cfg.CGKey).For("probe")
	now := time.Now().UTC()
	calls := 0
	say := func(f string, a ...any) { fmt.Printf(f+"\n", a...) }

	// get makes one call and prints what came back; quiet prints only the status line
	var get func(name, path string, q url.Values) any
	getq := func(quiet bool, name, path string, q url.Values) (any, int) {
		calls++
		t0 := time.Now()
		r, err := c.Raw(ctx, path, q)
		ms := time.Since(t0).Milliseconds()
		status, size := 0, 0
		if r != nil {
			status, size = r.Status, len(r.Body)
		}
		qs := mask(q.Encode())
		if qs != "" {
			qs = "?" + qs
		}
		if err != nil {
			say("## %s\n   GET %s%s -> %d (%d ms) error: %s", name, mask(path), qs, status, ms, mask(err.Error()))
			return nil, status
		}
		var v any
		_ = json.Unmarshal(r.Body, &v)
		say("## %s\n   GET %s%s -> %d, %d bytes, %d ms, items %s", name, mask(path), qs, status, size, ms, items(v))
		if !quiet {
			say("   fields: %s", strings.Join(fieldPaths(v, 45), " "))
			for _, t := range timeRanges(v) {
				say("   times %s", t)
			}
		}
		return v, status
	}
	get = func(name, path string, q url.Values) any { v, _ := getq(false, name, path, q); return v }
	qv := func(kv ...string) url.Values {
		v := url.Values{}
		for i := 0; i+1 < len(kv); i += 2 {
			v.Set(kv[i], kv[i+1])
		}
		return v
	}
	unix := func(t time.Time) string { return strconv.FormatInt(t.Unix(), 10) }

	const net = "/onchain/networks/solana"
	// well-known public token mints (not ours): BONK, JUP
	const bonk, jup = "DezXAZ8z7PnrnRJjz3wXBoRgixCa6xjnB7YaB1pPB263", "JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN"

	say("# key")
	get("key", "/key", nil)
	get("ping", "/ping", nil)

	say("\n# onchain pools and tokens")
	tp := get("token pools (BONK)", net+"/tokens/"+bonk+"/pools", nil)
	pool := str(dig(tp, "data", 0, "attributes", "address"))
	if pool != "" {
		get("pool", net+"/pools/"+pool, nil)
		get("pool info", net+"/pools/"+pool+"/info", nil)
		get("pools multi (1)", net+"/pools/multi/"+pool, nil)
	}
	get("token", net+"/tokens/"+bonk, nil)
	get("token info", net+"/tokens/"+bonk+"/info", nil)
	get("tokens multi (2)", net+"/tokens/multi/"+bonk+","+jup, nil)
	get("simple token price (2)", "/onchain/simple/networks/solana/token_price/"+bonk+","+jup, qv("include_market_cap", "true", "include_24hr_vol", "true", "include_total_reserve_in_usd", "true"))
	get("new pools", net+"/new_pools", nil)
	get("search pools", "/onchain/search/pools", qv("query", "bonk", "network", "solana"))
	get("dexes", net+"/dexes", nil)
	get("recently updated token info", "/onchain/tokens/info_recently_updated", qv("network", "solana"))

	say("\n# trending and megafilter")
	get("trending pools (solana)", net+"/trending_pools", nil)
	get("trending pools (all networks)", "/onchain/networks/trending_pools", nil)
	get("search trending (coins)", "/search/trending", nil)
	get("top gainers and losers", "/coins/top_gainers_losers", qv("vs_currency", "usd"))
	get("megafilter reserve >= $25k", "/onchain/pools/megafilter", qv("networks", "solana", "reserve_in_usd_min", "25000", "sort", "h24_volume_usd_desc", "include", "base_token,dex"))
	sp := get("megafilter: created over 90 days ago, no trades in 24 h", "/onchain/pools/megafilter",
		qv("networks", "solana", "pool_created_hour_min", "2160", "tx_count_max", "0", "tx_count_duration", "24h", "reserve_in_usd_min", "1", "include", "base_token"))
	stopped, stoppedTok := str(dig(sp, "data", 0, "attributes", "address")), id(str(dig(sp, "data", 0, "relationships", "base_token", "data", "id")))

	say("\n# OHLCV and trades")
	if pool != "" {
		get("pool OHLCV day, 1000", net+"/pools/"+pool+"/ohlcv/day", qv("limit", "1000"))
		get("pool OHLCV day before 1 Jan 2023", net+"/pools/"+pool+"/ohlcv/day", qv("limit", "1000", "before_timestamp", unix(time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC))))
		get("pool OHLCV hour, 1000", net+"/pools/"+pool+"/ohlcv/hour", qv("limit", "1000"))
		get("pool OHLCV minute, 1000", net+"/pools/"+pool+"/ohlcv/minute", qv("limit", "1000"))
		get("pool OHLCV minute, 180 days ago", net+"/pools/"+pool+"/ohlcv/minute", qv("limit", "100", "before_timestamp", unix(now.AddDate(0, 0, -180))))
		get("pool OHLCV minute, 2 years ago", net+"/pools/"+pool+"/ohlcv/minute", qv("limit", "100", "before_timestamp", unix(now.AddDate(-2, 0, 0))))
		get("pool trades (latest)", net+"/pools/"+pool+"/trades", nil)
		get("pool trades, 30 days ago (range)", net+"/pools/"+pool+"/trades/range", qv("from_timestamp", unix(now.AddDate(0, 0, -30)), "to_timestamp", unix(now.AddDate(0, 0, -30).Add(10*time.Minute))))
		get("pool trades, 1 year ago (range)", net+"/pools/"+pool+"/trades/range", qv("from_timestamp", unix(now.AddDate(-1, 0, 0)), "to_timestamp", unix(now.AddDate(-1, 0, 0).Add(10*time.Minute))))
	}
	get("token OHLCV day (BONK), 1000", net+"/tokens/"+bonk+"/ohlcv/day", qv("limit", "1000"))
	get("token trades (BONK)", net+"/tokens/"+bonk+"/trades", nil)
	if stopped != "" {
		get("stopped pool: OHLCV day, 1000", net+"/pools/"+stopped+"/ohlcv/day", qv("limit", "1000"))
		get("stopped pool: OHLCV day, 1000, empty days kept", net+"/pools/"+stopped+"/ohlcv/day", qv("limit", "1000", "include_empty_intervals", "true"))
		get("stopped pool: trades", net+"/pools/"+stopped+"/trades", nil)
	}
	if stoppedTok != "" {
		get("stopped token: OHLCV day", net+"/tokens/"+stoppedTok+"/ohlcv/day", qv("limit", "1000"))
	}

	say("\n# holders, holders chart, top holders, top traders")
	for _, d := range []string{"7", "30", "max"} {
		get("holders chart (BONK), days="+d, net+"/tokens/"+bonk+"/holders_chart", qv("days", d))
	}
	if stoppedTok != "" {
		get("holders chart (stopped token), days=max", net+"/tokens/"+stoppedTok+"/holders_chart", qv("days", "max"))
	}
	th := get("top holders (JUP)", net+"/tokens/"+jup+"/top_holders", nil)
	get("top holders (JUP) with PnL", net+"/tokens/"+jup+"/top_holders", qv("holders", "50", "include_pnl_details", "true"))
	get("top traders (BONK)", net+"/tokens/"+bonk+"/top_traders", nil)
	if pool != "" {
		get("top traders (BONK pool)", net+"/pools/"+pool+"/top_traders", nil)
	}
	wallet := firstAt(th, "address")

	say("\n# wallet")
	if wallet != "" {
		say("(a large holder of JUP, picked from the top holders answer; never printed)")
		get("wallet balances (solana)", "/onchain/wallets/"+wallet+"/balances", qv("networks", "solana"))
		get("wallet trades (solana)", net+"/wallets/"+wallet+"/trades", nil)
		get("wallet portfolio", "/onchain/wallets/"+wallet+"/portfolio", nil)
	}

	say("\n# liquidity events")
	pp := get("megafilter: a pumpswap pool over $25k", "/onchain/pools/megafilter", qv("networks", "solana", "dexes", "pumpswap", "reserve_in_usd_min", "25000"))
	if ps := str(dig(pp, "data", 0, "attributes", "address")); ps != "" {
		get("liquidity events (pumpswap pool)", net+"/pools/"+ps+"/liquidity_events", nil)
	}
	if pool != "" {
		get("liquidity events (BONK's largest pool)", net+"/pools/"+pool+"/liquidity_events", nil)
	}

	say("\n# categories")
	get("coin categories (with market data)", "/coins/categories", nil)
	get("coin categories list", "/coins/categories/list", nil)
	oc := get("onchain categories", "/onchain/categories", nil)
	if cid := str(dig(oc, "data", 0, "id")); cid != "" {
		get("onchain category pools (first category)", "/onchain/categories/"+cid+"/pools", qv("network", "solana"))
	}

	say("\n# coins and markets")
	get("coins markets, solana-meme-coins, sparkline", "/coins/markets", qv("vs_currency", "usd", "category", "solana-meme-coins", "per_page", "250", "sparkline", "true", "price_change_percentage", "1h,24h,7d,30d"))
	get("coin (bonk)", "/coins/bonk", qv("localization", "false", "tickers", "false"))
	get("coin market chart (bonk), max", "/coins/bonk/market_chart", qv("vs_currency", "usd", "days", "max"))
	get("coin market chart (bonk), 2 days (5-minute)", "/coins/bonk/market_chart", qv("vs_currency", "usd", "days", "2"))
	get("coin OHLC (bonk), 365", "/coins/bonk/ohlc", qv("vs_currency", "usd", "days", "365"))
	get("coin history (bonk), 1 Jan 2023", "/coins/bonk/history", qv("date", "01-01-2023"))
	get("coin by contract (BONK on solana)", "/coins/solana/contract/"+bonk, nil)
	get("coin contract market chart (BONK), 30", "/coins/solana/contract/"+bonk+"/market_chart", qv("vs_currency", "usd", "days", "30"))
	get("coin circulating supply chart (bonk)", "/coins/bonk/circulating_supply_chart", qv("days", "30"))
	get("coin tickers (bonk)", "/coins/bonk/tickers", nil)
	get("coins list with platforms", "/coins/list", qv("include_platform", "true"))
	get("coins list new", "/coins/list/new", nil)
	get("simple price", "/simple/price", qv("ids", "bonk,solana", "vs_currencies", "usd", "include_last_updated_at", "true"))
	get("token list (solana)", "/token_lists/solana/all.json", nil)
	get("asset platforms", "/asset_platforms", nil)
	get("search", "/search", qv("query", "bonk"))

	say("\n# exchanges")
	get("exchanges", "/exchanges", qv("per_page", "10"))
	get("exchange (raydium)", "/exchanges/raydium", nil)
	get("exchange tickers (raydium)", "/exchanges/raydium/tickers", nil)
	get("exchange volume chart (raydium), 30", "/exchanges/raydium/volume_chart", qv("days", "30"))

	say("\n# derivatives")
	get("derivatives", "/derivatives", nil)
	get("derivatives exchanges", "/derivatives/exchanges", qv("per_page", "10"))

	say("\n# NFTs")
	nl := get("nfts list", "/nfts/list", qv("per_page", "5"))
	get("nfts markets (solana)", "/nfts/markets", qv("asset_platform_id", "solana", "per_page", "10"))
	if nid := str(dig(nl, 0, "id")); nid != "" {
		get("nft (first listed)", "/nfts/"+nid, nil)
		get("nft market chart, 30", "/nfts/"+nid+"/market_chart", qv("days", "30"))
	}

	say("\n# global and DeFi")
	get("global", "/global", nil)
	get("global DeFi", "/global/decentralized_finance_defi", nil)
	get("global market cap chart, max", "/global/market_cap_chart", qv("days", "max"))
	get("fear and greed chart", "/global/fear_and_greed_chart", qv("days", "30"))

	say("\n# public treasuries")
	get("companies holding bitcoin", "/companies/public_treasury/bitcoin", nil)
	get("treasuries holding solana", "/companies/public_treasury/solana", nil)
	get("entities list", "/entities/list", nil)

	say("\n# onramp and news")
	get("news", "/news", nil)
	get("onramp", "/onramp", nil)

	// check 3: pools CoinGecko stopped returning, with and without include_inactive_source
	say("\n# check 3: include_inactive_source")
	if cfg.DatabaseURL != "" {
		if db, err := store.Open(ctx, cfg.DatabaseURL); err == nil {
			var missing []string
			rows, err := db.Query(ctx, `select distinct pool_address from observations where status = 'missing' and pool_address is not null limit 50`)
			if err == nil {
				for rows.Next() {
					var a string
					if rows.Scan(&a) == nil {
						missing = append(missing, a)
					}
				}
				rows.Close()
			}
			var oldest []string
			rows, err = db.Query(ctx, `select first_pool from launches order by born_at limit 50`)
			if err == nil {
				for rows.Next() {
					var a string
					if rows.Scan(&a) == nil {
						oldest = append(oldest, a)
					}
				}
				rows.Close()
			}
			db.Close()
			for _, set := range []struct {
				name  string
				pools []string
			}{{"pools our reader stored as missing", missing}, {"our 50 oldest launches' first pools", oldest}} {
				if len(set.pools) == 0 {
					continue
				}
				say("%s: %d asked", set.name, len(set.pools))
				for _, flag := range []string{"", "true"} {
					q := url.Values{}
					if flag != "" {
						q.Set("include_inactive_source", flag)
					}
					v, _ := getq(true, "pools multi "+map[string]string{"": "plain", "true": "include_inactive_source=true"}[flag], net+"/pools/multi/"+strings.Join(set.pools, ","), q)
					say("   returned %s of %d", items(v), len(set.pools))
				}
			}
		}
	}
	// pools born about 7 days ago that the megafilter lists, with and without the flag
	for _, flag := range []string{"", "true"} {
		pages := 0
		for p := 1; p <= 60; p++ {
			q := qv("networks", "solana", "pool_created_hour_min", "168", "pool_created_hour_max", "169", "page", strconv.Itoa(p))
			if flag != "" {
				q.Set("include_inactive_source", flag)
			}
			v, _ := getq(true, fmt.Sprintf("megafilter born 168 to 169 h ago, page %d", p), "/onchain/pools/megafilter", q)
			n := len(arr(dig(v, "data")))
			if n == 0 {
				break
			}
			pages = p
			if n < cg.PageSize {
				break
			}
		}
		say("   megafilter, pools born 168 to 169 hours ago, include_inactive_source=%q: %d pages", flag, pages)
	}

	// check 4: pools above $25,000, by bisecting the last page that answers
	say("\n# check 4: Solana pools above $25,000")
	has := func(p int) bool {
		v, _ := getq(true, fmt.Sprintf("megafilter >= $25k page %d", p), "/onchain/pools/megafilter", qv("networks", "solana", "reserve_in_usd_min", "25000", "sort", "h24_volume_usd_desc", "page", strconv.Itoa(p)))
		return len(arr(dig(v, "data"))) > 0
	}
	lo, hi := 1, 2
	for has(hi) && hi < 8192 {
		lo, hi = hi, hi*2
	}
	for hi-lo > 1 {
		m := (lo + hi) / 2
		if has(m) {
			lo = m
		} else {
			hi = m
		}
	}
	v, _ := getq(true, "megafilter >= $25k last page", "/onchain/pools/megafilter", qv("networks", "solana", "reserve_in_usd_min", "25000", "sort", "h24_volume_usd_desc", "page", strconv.Itoa(lo)))
	last := len(arr(dig(v, "data")))
	say("   pages answering: %d (last page holds %d): about %d pools", lo, last, (lo-1)*cg.PageSize+last)

	say("\ncalls: %d", calls)
	return nil
}

var addrRe = regexp.MustCompile(`[1-9A-HJ-NP-Za-km-z]{32,44}`)

// mask hides every address-shaped string.
func mask(s string) string { return addrRe.ReplaceAllString(s, "{address}") }

func id(s string) string { return strings.TrimPrefix(s, "solana_") }

func str(v any) string {
	s, _ := v.(string)
	return s
}

func arr(v any) []any {
	a, _ := v.([]any)
	return a
}

// dig walks v by keys (string) and indexes (int).
func dig(v any, path ...any) any {
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m, ok := v.(map[string]any)
			if !ok {
				return nil
			}
			v = m[k]
		case int:
			a, ok := v.([]any)
			if !ok || k >= len(a) {
				return nil
			}
			v = a[k]
		}
	}
	return v
}

// firstAt is the first string under a key named key, depth first.
func firstAt(v any, key string) string {
	switch x := v.(type) {
	case map[string]any:
		if s, ok := x[key].(string); ok && s != "" {
			return s
		}
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if s := firstAt(x[k], key); s != "" {
				return s
			}
		}
	case []any:
		for _, e := range x {
			if s := firstAt(e, key); s != "" {
				return s
			}
		}
	}
	return ""
}

// items says how many things came back: the top-level list, or data's.
func items(v any) string {
	if a, ok := v.([]any); ok {
		return strconv.Itoa(len(a))
	}
	if a, ok := dig(v, "data").([]any); ok {
		return strconv.Itoa(len(a))
	}
	if m, ok := v.(map[string]any); ok {
		return fmt.Sprintf("object of %d keys", len(m))
	}
	return "-"
}

// fieldPaths are the answer's field names, arrays folded to [], at most max.
func fieldPaths(v any, max int) []string {
	seen := map[string]bool{}
	var out []string
	var walk func(v any, p string, depth int)
	walk = func(v any, p string, depth int) {
		if depth > 6 {
			return
		}
		switch x := v.(type) {
		case map[string]any:
			keys := make([]string, 0, len(x))
			for k := range x {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			if len(keys) > 60 {
				// a map keyed by ids or addresses: one sample
				if !seen[p+".{key}"] {
					seen[p+".{key}"] = true
					out = append(out, p+".{key}")
				}
				walk(x[keys[0]], p+".{key}", depth+1)
				return
			}
			for _, k := range keys {
				name := k
				if addrRe.MatchString(k) {
					name = "{address}"
				}
				walk(x[k], strings.TrimPrefix(p+"."+name, "."), depth+1)
			}
		case []any:
			if len(x) > 0 {
				walk(x[0], p+"[]", depth+1)
			} else if !seen[p+"[]"] {
				seen[p+"[]"] = true
				out = append(out, p+"[] (empty)")
			}
		default:
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	walk(v, "", 0)
	if len(out) > max {
		out = append(out[:max], fmt.Sprintf("... %d more", len(out)-max))
	}
	return out
}

type span struct {
	min, max time.Time
	n        int
}

// timeRanges finds time series in an answer: arrays of arrays whose first
// element is a unix time (seconds or milliseconds) or a date, and string
// fields that parse as times. It reports each path's count and range.
func timeRanges(v any) []string {
	spans := map[string]*span{}
	add := func(p string, t time.Time) {
		if t.Year() < 2009 || t.Year() > 2100 {
			return
		}
		s := spans[p]
		if s == nil {
			s = &span{min: t, max: t}
			spans[p] = s
		}
		if t.Before(s.min) {
			s.min = t
		}
		if t.After(s.max) {
			s.max = t
		}
		s.n++
	}
	asTime := func(x any) (time.Time, bool) {
		switch y := x.(type) {
		case float64:
			if y > 1e12 {
				return time.UnixMilli(int64(y)).UTC(), true
			}
			if y > 1e9 {
				return time.Unix(int64(y), 0).UTC(), true
			}
		case string:
			for _, f := range []string{time.RFC3339Nano, "2006-01-02T15:04:05Z", "2006-01-02 15:04:05", "2006-01-02"} {
				if t, err := time.Parse(f, y); err == nil {
					return t.UTC(), true
				}
			}
		}
		return time.Time{}, false
	}
	var walk func(v any, p string, depth int)
	walk = func(v any, p string, depth int) {
		if depth > 7 {
			return
		}
		switch x := v.(type) {
		case map[string]any:
			for k, e := range x {
				name := k
				if addrRe.MatchString(k) || len(x) > 60 {
					name = "{key}"
				}
				walk(e, p+"."+name, depth+1)
			}
		case []any:
			for _, e := range x {
				if row, ok := e.([]any); ok && len(row) > 0 {
					if t, ok := asTime(row[0]); ok {
						add(p+"[][0]", t)
						continue
					}
				}
				walk(e, p+"[]", depth+1)
			}
		case string:
			if t, ok := asTime(x); ok {
				add(p, t)
			}
		}
	}
	walk(v, "", 0)
	keys := make([]string, 0, len(spans))
	for k := range spans {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return spans[keys[i]].n > spans[keys[j]].n })
	var out []string
	for i, k := range keys {
		if i == 4 {
			break
		}
		s := spans[k]
		out = append(out, fmt.Sprintf("%s: %d, %s to %s", strings.TrimPrefix(k, "."), s.n, s.min.Format("2006-01-02 15:04"), s.max.Format("2006-01-02 15:04")))
	}
	return out
}

// runProbeMap2 is the second pass: history depth on an old pool, a token that
// stopped trading, our own dead and missing pools, a trading wallet, a young
// token's holder chart and the trades range. Counts and dates only.
func runProbeMap2(ctx context.Context, cfg Config) error {
	if cfg.CGKey() == "" {
		return fmt.Errorf("the CoinGecko key file is empty or missing")
	}
	clients.UserAgent = app.UserAgent
	pc := clients.NewClients("")
	pc.HTTP.UserAgent = app.UserAgent
	c := cg.New(pc.HTTP, cfg.CGKey).For("probe")
	now := time.Now().UTC()
	calls := 0
	say := func(f string, a ...any) { fmt.Printf(f+"\n", a...) }
	get := func(name, path string, q url.Values) any {
		calls++
		r, err := c.Raw(ctx, path, q)
		status := 0
		if r != nil {
			status = r.Status
		}
		if err != nil {
			say("## %s -> %d: %s", name, status, mask(err.Error()))
			return nil
		}
		var v any
		_ = json.Unmarshal(r.Body, &v)
		say("## %s -> %d, items %s", name, status, items(v))
		for _, t := range timeRanges(v) {
			say("   times %s", t)
		}
		return v
	}
	qv := func(kv ...string) url.Values {
		v := url.Values{}
		for i := 0; i+1 < len(kv); i += 2 {
			v.Set(kv[i], kv[i+1])
		}
		return v
	}
	unix := func(t time.Time) string { return strconv.FormatInt(t.Unix(), 10) }
	const net = "/onchain/networks/solana"
	const bonk = "DezXAZ8z7PnrnRJjz3wXBoRgixCa6xjnB7YaB1pPB263"

	say("# depth on an old pool")
	tp := get("BONK pools", net+"/tokens/"+bonk+"/pools", qv("sort", "h24_volume_usd_liquidity_desc"))
	old, oldAt := "", ""
	for _, p := range arr(dig(tp, "data")) {
		at := str(dig(p, "attributes", "pool_created_at"))
		if oldAt == "" || at < oldAt {
			old, oldAt = str(dig(p, "attributes", "address")), at
		}
	}
	if old != "" {
		say("oldest BONK pool listed: created %s", oldAt)
		get("old pool: OHLCV day, 1000", net+"/pools/"+old+"/ohlcv/day", qv("limit", "1000"))
		get("old pool: OHLCV day before 400 days ago", net+"/pools/"+old+"/ohlcv/day", qv("limit", "1000", "before_timestamp", unix(now.AddDate(0, 0, -400))))
		get("old pool: OHLCV hour before 300 days ago", net+"/pools/"+old+"/ohlcv/hour", qv("limit", "100", "before_timestamp", unix(now.AddDate(0, 0, -300))))
	}

	say("\n# tokens that stopped trading")
	sp := get("megafilter: created over 180 days ago, 24 h volume under $1", "/onchain/pools/megafilter",
		qv("networks", "solana", "pool_created_hour_min", "4320", "h24_volume_usd_max", "1", "reserve_in_usd_min", "1", "include", "base_token"))
	for i, p := range arr(dig(sp, "data")) {
		if i == 3 {
			break
		}
		a := str(dig(p, "attributes", "address"))
		say("pool %d: created %s, 24 h volume %v, reserve %v", i+1, str(dig(p, "attributes", "pool_created_at")), dig(p, "attributes", "volume_usd", "h24"), dig(p, "attributes", "reserve_in_usd"))
		get(fmt.Sprintf("stopped pool %d: OHLCV day, 1000", i+1), net+"/pools/"+a+"/ohlcv/day", qv("limit", "1000"))
		get(fmt.Sprintf("stopped pool %d: OHLCV day, empty days kept", i+1), net+"/pools/"+a+"/ohlcv/day", qv("limit", "1000", "include_empty_intervals", "true"))
		if i == 0 {
			get("stopped pool 1: trades", net+"/pools/"+a+"/trades", nil)
			get("stopped pool 1: holders chart, max", net+"/tokens/"+id(str(dig(p, "relationships", "base_token", "data", "id")))+"/holders_chart", qv("days", "max"))
		}
	}

	say("\n# our own pools")
	var missing, dead, young []string
	var youngMint string
	if db, err := store.Open(ctx, cfg.DatabaseURL); err == nil {
		q := func(sql string) []string {
			var out []string
			rows, err := db.Query(ctx, sql)
			if err != nil {
				say("query: %v", err)
				return nil
			}
			for rows.Next() {
				var a string
				if rows.Scan(&a) == nil {
					out = append(out, a)
				}
			}
			rows.Close()
			return out
		}
		var n int
		_ = db.QueryRow(ctx, `select count(*) from observations where status = 'missing'`).Scan(&n)
		say("readings stored missing (CoinGecko did not return the pool twice): %d", n)
		missing = q(`select distinct pool_address from observations where status = 'missing' and pool_address is not null limit 30`)
		dead = q(`select l.first_pool from launches l join observations o on o.launch_id = l.id and o.age = '24h'
			where o.status = 'ok' and coalesce(o.reserve_usd, 0) < 100 order by l.born_at limit 30`)
		young = q(`select l.base_mint from launches l join observations o on o.launch_id = l.id and o.age = '24h'
			where o.status = 'ok' and o.reserve_usd >= 5000 order by l.born_at limit 1`)
		db.Close()
	}
	if len(young) > 0 {
		youngMint = young[0]
	}
	for _, set := range []struct {
		name  string
		pools []string
	}{{"stored missing", missing}, {"dead by 1 day (under $100)", dead}} {
		if len(set.pools) == 0 {
			say("%s: none", set.name)
			continue
		}
		for _, flag := range []string{"", "true"} {
			qq := url.Values{}
			if flag != "" {
				qq.Set("include_inactive_source", flag)
			}
			v := get(fmt.Sprintf("pools multi, %s, include_inactive_source=%q", set.name, flag), net+"/pools/multi/"+strings.Join(set.pools, ","), qq)
			say("   returned %s of %d", items(v), len(set.pools))
		}
		for _, flag := range []string{"", "true"} {
			qq := url.Values{}
			if flag != "" {
				qq.Set("include_inactive_source", flag)
			}
			get(fmt.Sprintf("one pool, %s, include_inactive_source=%q", set.name, flag), net+"/pools/"+set.pools[0], qq)
		}
		get(fmt.Sprintf("OHLCV day, first %s pool", set.name), net+"/pools/"+set.pools[0]+"/ohlcv/day", qv("limit", "1000"))
		get(fmt.Sprintf("OHLCV minute, first %s pool", set.name), net+"/pools/"+set.pools[0]+"/ohlcv/minute", qv("limit", "1000"))
	}
	if youngMint != "" {
		say("\n# a young token (born about 2 days ago, $5,000 or more at 1 day)")
		get("young token: holders chart, 7", net+"/tokens/"+youngMint+"/holders_chart", qv("days", "7"))
		get("young token: holders chart, max", net+"/tokens/"+youngMint+"/holders_chart", qv("days", "max"))
		get("young token: info (holders.last_updated)", net+"/tokens/"+youngMint+"/info", nil)
	}

	say("\n# a trading wallet and the trades range")
	tr := get("BONK token trades", net+"/tokens/"+bonk+"/trades", nil)
	if w := str(dig(tr, "data", 0, "attributes", "tx_from_address")); w != "" {
		say("(a wallet seen trading BONK in the last minutes; never printed)")
		get("wallet trades", net+"/wallets/"+w+"/trades", nil)
		get("wallet balances", "/onchain/wallets/"+w+"/balances", qv("networks", "solana"))
	}
	if p := str(dig(tr, "data", 0, "attributes", "pool_address")); p != "" {
		get("trades range, last hour", net+"/pools/"+p+"/trades/range", qv("from_timestamp", unix(now.Add(-time.Hour)), "to_timestamp", unix(now)))
		get("trades range, a day ago", net+"/pools/"+p+"/trades/range", qv("from_timestamp", unix(now.Add(-25*time.Hour)), "to_timestamp", unix(now.Add(-24*time.Hour))))
		get("trades, before a day ago", net+"/pools/"+p+"/trades", qv("before_timestamp", unix(now.Add(-24*time.Hour))))
	}
	say("\ncalls: %d", calls)
	return nil
}

// runProbeLists prints the saved list snapshots of the last day by list,
// parameters and status. It makes no CoinGecko call.
func runProbeLists(ctx context.Context, cfg Config) error {
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	rows, err := db.Query(ctx, `select list, params, status, count(*), min(items), max(items), max(fetched_at), coalesce(sum(octet_length(body::text)), 0)
		from list_snapshots where fetched_at > now() - interval '1 day' group by 1, 2, 3 order by 1, 2, 3`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var l, p string
		var st, n int
		var lo, hi *int
		var last time.Time
		var size int64
		if err := rows.Scan(&l, &p, &st, &n, &lo, &hi, &last, &size); err != nil {
			return err
		}
		fmt.Printf("%-22s %-32s status %d: %d snapshots, items %v to %v, last %s, %d KB\n", l, p, st, n, deref(lo), deref(hi), last.UTC().Format("15:04"), size/1024)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var m, a int
	_ = db.QueryRow(ctx, `select (select count(*) from list_members where fetched_at > now() - interval '1 day'),
		(select count(*) from list_appearances where day = (now() at time zone 'utc')::date)`).Scan(&m, &a)
	fmt.Printf("members in the last day: %d; first appearances today: %d\n", m, a)
	var hs, it int
	_ = db.QueryRow(ctx, `select (select count(*) from information_schema.schemata where schema_name = 'harness_import'),
		(select count(*) from information_schema.tables where table_schema = 'public' and table_name = 'imports')`).Scan(&hs, &it)
	fmt.Printf("harness import schema present: %v; imports table present: %v\n", hs > 0, it > 0)
	pr, err := db.Query(ctx, `select r.day::text, r.pages, r.done, (select count(*) from panel_pools p where p.day = r.day) from panel_runs r order by r.day desc limit 3`)
	if err == nil {
		for pr.Next() {
			var day string
			var pages, n int
			var done bool
			if pr.Scan(&day, &pages, &done, &n) == nil {
				fmt.Printf("panel %s: %d pages, %d pools, done %v\n", day, pages, n, done)
			}
		}
		pr.Close()
	}
	fr, err := db.Query(ctx, `select horizon, status, count(*) from followups group by 1, 2 order by 1, 2`)
	if err != nil {
		return err
	}
	defer fr.Close()
	for fr.Next() {
		var h, st string
		var n int
		if fr.Scan(&h, &st, &n) == nil {
			fmt.Printf("follow-ups %-4s %-8s %d\n", h, st, n)
		}
	}
	return fr.Err()
}

func deref(p *int) any {
	if p == nil {
		return "-"
	}
	return *p
}

// runProbeRange checks the trades range call with from and to (unix
// seconds), on BONK's busiest pool: the last 10 minutes and 30 days ago.
func runProbeRange(ctx context.Context, cfg Config) error {
	clients.UserAgent = app.UserAgent
	pc := clients.NewClients("")
	pc.HTTP.UserAgent = app.UserAgent
	c := cg.New(pc.HTTP, cfg.CGKey).For("probe")
	now := time.Now().UTC()
	r, err := c.Raw(ctx, "/onchain/networks/solana/tokens/DezXAZ8z7PnrnRJjz3wXBoRgixCa6xjnB7YaB1pPB263/pools", nil)
	if err != nil {
		return err
	}
	var v any
	_ = json.Unmarshal(r.Body, &v)
	pool := str(dig(v, "data", 0, "attributes", "address"))
	for _, w := range []struct {
		name     string
		from, to time.Time
	}{{"last 10 minutes", now.Add(-10 * time.Minute), now}, {"10 minutes, 30 days ago", now.AddDate(0, 0, -30), now.AddDate(0, 0, -30).Add(10 * time.Minute)},
		{"10 minutes, 180 days ago", now.AddDate(0, 0, -180), now.AddDate(0, 0, -180).Add(10 * time.Minute)}} {
		r, err := c.Raw(ctx, "/onchain/networks/solana/pools/"+pool+"/trades/range", url.Values{"from": {strconv.FormatInt(w.from.Unix(), 10)},
			"to": {strconv.FormatInt(w.to.Unix(), 10)}, "per_page": {"300"}})
		if err != nil {
			fmt.Printf("trades range, %s: %s\n", w.name, mask(err.Error()))
			continue
		}
		var t any
		_ = json.Unmarshal(r.Body, &t)
		fmt.Printf("trades range, %s: %d, items %s, next cursor %v\n", w.name, r.Status, items(t), dig(t, "meta", "next_cursor") != nil)
		for _, s := range timeRanges(t) {
			fmt.Printf("   times %s\n", s)
		}
	}
	return nil
}
