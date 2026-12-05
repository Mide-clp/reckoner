//go:build tools

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/half-life/core/internal/app"
	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/collect"
)

// runProbe makes one call per CoinGecko endpoint Half-Life reads (about
// twenty in all) and prints what its parsers made of each answer, plus the
// answer's field names (never values), so the day-one [VERIFY] items can
// be checked before the loops write anything. It needs no database.
func runProbe(ctx context.Context, cfg Config) error {
	if cfg.CGKey() == "" {
		return fmt.Errorf("the CoinGecko key file is empty or missing")
	}
	clients.UserAgent = app.UserAgent
	pc := clients.NewClients("")
	pc.HTTP.UserAgent = app.UserAgent
	c := cg.New(pc.HTTP, cfg.CGKey).For("probe")
	now := time.Now().UTC()
	say := func(f string, a ...any) { fmt.Printf(f+"\n", a...) }
	shape := func(r *clients.Resp) {
		if r == nil {
			return
		}
		say("    status %d, fields: %s", r.Status, strings.Join(paths(r.Body), " "))
	}

	say("== key")
	if k, r, err := c.Key(ctx); err != nil {
		say("  error: %v", err)
	} else {
		b, _ := json.Marshal(k)
		say("  %s", b)
		_ = r
	}

	say("== dexes (looking for the launchpad map's venue ids)")
	want := map[string]bool{}
	for _, p := range collect.Pads {
		for _, d := range p.Dexes {
			want[d] = false
		}
	}
	var near []string
	for page := 1; page <= 10; page++ {
		ds, r, err := c.Dexes(ctx, page)
		if err != nil {
			say("  page %d error: %v", page, err)
			break
		}
		if page == 1 {
			shape(r)
		}
		for _, d := range ds {
			if _, ok := want[d.ID]; ok {
				want[d.ID] = true
			}
			l := strings.ToLower(d.ID + " " + d.Name)
			for _, w := range []string{"pump", "meteora", "raydium", "moon", "bonk", "launch"} {
				if strings.Contains(l, w) {
					near = append(near, d.ID)
					break
				}
			}
		}
		if len(ds) == 0 {
			break
		}
	}
	for d, ok := range want {
		say("  %-22s %v", d, ok)
	}
	sort.Strings(near)
	say("  venue ids that look related: %s", strings.Join(near, ", "))

	say("== categories (the map's and the sectors' ids)")
	if cs, r, err := c.Categories(ctx); err != nil {
		say("  error: %v", err)
	} else {
		shape(r)
		have := map[string]bool{}
		for _, x := range cs {
			have[x.ID] = true
		}
		var ids []string
		for _, p := range collect.Pads {
			ids = append(ids, p.Cats...)
		}
		for _, s := range collect.Sectors {
			ids = append(ids, s.Cats...)
		}
		for _, id := range ids {
			say("  %-26s %v", id, have[id])
		}
		var rel []string
		for _, x := range cs {
			l := strings.ToLower(x.ID)
			if strings.Contains(l, "solana") || strings.Contains(l, "bonk") || strings.Contains(l, "pump") || strings.Contains(l, "ai-agent") || strings.Contains(l, "depin") || l == "gaming" || strings.Contains(l, "meme") {
				rel = append(rel, x.ID)
			}
		}
		say("  related ids: %s", strings.Join(rel, ", "))
	}

	say("== megafilter, one page per venue, pools created 1 to 2 hours ago")
	var sample []cg.Pool
	for d := range want {
		w := cg.Window{Dex: d, From: now.Add(-2 * time.Hour), To: now.Add(-time.Hour), Page: 1}
		ps, n, r, err := c.Megafilter(ctx, w, now)
		if err != nil {
			say("  %s: error: %v", d, err)
			continue
		}
		in, desc, comp, mig, otherDex := 0, true, 0, 0, 0
		var oldest, newest time.Time
		for i, p := range ps {
			if !ct(p).Before(w.From) && ct(p).Before(w.To) {
				in++
			}
			if i > 0 && ct(p).After(ct(ps[i-1])) {
				desc = false
			}
			if p.Completed != nil {
				comp++
			}
			if p.MigratedTo != "" {
				mig++
			}
			if p.Dex != d {
				otherDex++
			}
			if oldest.IsZero() || ct(p).Before(oldest) {
				oldest = ct(p)
			}
			if ct(p).After(newest) {
				newest = ct(p)
			}
		}
		say("  %s: %d on the page (%d parsed), %d inside the window, newest first %v, other dex %d, completed field %d, migrated %d, created %s .. %s",
			d, n, len(ps), in, desc, otherDex, comp, mig, oldest.Format("15:04"), newest.Format("15:04"))
		shape(r)
		if len(ps) > 0 && len(sample) < 3 {
			sample = append(sample, ps[0])
		}
	}
	if len(sample) == 0 {
		say("no pools came back; stopping")
		return nil
	}

	say("== pools/multi on %d pools", len(sample))
	var addrs []string
	for _, p := range sample {
		addrs = append(addrs, p.Address)
	}
	if m, r, err := c.PoolsMulti(ctx, addrs); err != nil {
		say("  error: %v", err)
	} else {
		for _, p := range sample {
			q, ok := m[p.Address]
			say("  %s found %v reserve %v price_sol %v swaps %v", p.Dex, ok, q.ReserveUSD != nil, q.PriceSOL != nil, q.Swaps24h != nil)
		}
		shape(r)
	}

	p := sample[0]
	say("== token info for one %s launch", p.Dex)
	if ti, r, err := c.TokenInfo(ctx, p.BaseMint); err != nil {
		say("  error: %v", err)
	} else {
		say("  categories %v, authority known %v, mint authority set %v, freeze set %v, top10 %v, dev %v",
			ti.Categories, ti.AuthorityKnown, ti.MintAuthority != nil, ti.FreezeAuthority != nil, ti.Top10Pct != nil, ti.DevPct != nil)
		shape(r)
	}

	say("== trades in its first hour")
	if ts, r, err := c.TradesBetween(ctx, p.Address, ct(p), ct(p).Add(time.Hour)); err != nil {
		say("  error: %v", err)
	} else {
		kinds, wallets, early, late := map[string]int{}, 0, 0, 0
		for _, t := range ts {
			kinds[t.Kind]++
			if t.Wallet != "" {
				wallets++
			}
			if t.At.Before(ct(p)) {
				early++
			}
			if !t.At.Before(ct(p).Add(time.Hour)) {
				late++
			}
		}
		say("  %d trades %v, with wallet %d, before birth %d, after the hour %d", len(ts), kinds, wallets, early, late)
		shape(r)
	}

	say("== liquidity events on a covered venue")
	var ev *cg.Pool
	for i := range sample {
		if sample[i].Dex == "pumpswap" || sample[i].Dex == "meteora-damm-v2" {
			ev = &sample[i]
		}
	}
	if ev == nil {
		for d := range map[string]bool{"pumpswap": true, "meteora-damm-v2": true} {
			ps, _, _, err := c.Megafilter(ctx, cg.Window{Dex: d, From: now.Add(-48 * time.Hour), To: now.Add(-24 * time.Hour), Page: 1}, now)
			if err == nil && len(ps) > 0 {
				ev = &ps[0]
				break
			}
		}
	}
	if ev == nil {
		say("  no pool on a covered venue to try")
	} else if es, r, err := c.LiquidityEvents(ctx, ev.Address); err != nil {
		say("  %s: error: %v", ev.Dex, err)
	} else {
		zero := 0
		for _, e := range es {
			if e.At.IsZero() {
				zero++
			}
		}
		say("  %s: %d events, %d without a time", ev.Dex, len(es), zero)
		shape(r)
	}

	say("== SOL daily price")
	if ps, r, err := c.SOLDaily(ctx, 3); err != nil {
		say("  error: %v", err)
	} else {
		say("  %d days", len(ps))
		shape(r)
	}

	say("== fear and greed")
	if v, r, err := c.FearGreed(ctx); err != nil {
		say("  error: %v", err)
	} else {
		say("  value present %v", v != nil)
		shape(r)
	}
	return nil
}

// paths lists a JSON body's field paths (arrays by their first element),
// without values.
func paths(b []byte) []string {
	var v any
	if json.Unmarshal(b, &v) != nil {
		return []string{"(not JSON)"}
	}
	set := map[string]bool{}
	var walk func(p string, v any, depth int)
	walk = func(p string, v any, depth int) {
		if depth > 6 {
			return
		}
		switch x := v.(type) {
		case map[string]any:
			for k, y := range x {
				walk(p+"."+k, y, depth+1)
			}
		case []any:
			if len(x) > 0 {
				walk(p+"[]", x[0], depth+1)
			}
		default:
			set[strings.TrimPrefix(p, ".")] = true
		}
	}
	walk("", v, 0)
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func ct(p cg.Pool) time.Time {
	if p.CreatedAt == nil {
		return time.Time{}
	}
	return *p.CreatedAt
}
