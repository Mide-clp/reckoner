package api

import (
	"net/http"
	"sort"
	"time"
)

// The Solana view of narratives (A9): GeckoTerminal's busiest token groups,
// each through up to 20 of its busiest Solana pools as read once a day from
// 5 Dec, every pool counted equally, against Bitcoin. CoinGecko keeps no
// past of which pools were in a group, so nothing is looked back on: until
// a week of readings exists (12 Dec) the numbers run from 5 Dec and no
// group has a stage. The view names nothing and keeps no record.
const (
	solanaFrom     = "2026-12-05"
	solanaPools    = 20 // pools counted a group, at most
	solanaMinPools = 10 // a group with fewer Solana pools gets no number
	solanaGroups   = 50
)

type solanaGroup struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Pools   int      `json:"pools"`   // Solana pools read on the latest day, up to 20
	Counted int      `json:"counted"` // of those, the ones with a price on both days
	Change  *float64 `json:"change"`  // its pools against Bitcoin, mean (0.05 is 5% better)
	Volume  *float64 `json:"volume"`  // its pools' 24-hour trading, latest day against the day compared with
	Top     *struct {
		Name   string  `json:"name"`
		Pool   string  `json:"pool"`
		Change float64 `json:"change"`
	} `json:"top"`
	Stage string `json:"stage"` // too_early until a week of readings exists
}

func (s *Server) solanaView(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var last *time.Time
	if err := s.DB.QueryRow(ctx, `select max(day) from onchain_category_pools where network = 'solana'`).Scan(&last); err != nil {
		writeErr(w, 500, "The Solana token groups could not be read.")
		return
	}
	from, _ := time.Parse("2006-01-02", solanaFrom)
	stagesFrom := from.AddDate(0, 0, 7)
	out := map[string]any{"from": solanaFrom, "stages_from": stagesFrom.Format("2006-01-02"), "min_pools": solanaMinPools, "max_pools": solanaPools, "groups": []solanaGroup{}}
	if last == nil || last.Before(from) {
		s.writeJSON(w, 200, out)
		return
	}
	L := *last
	early := L.Before(stagesFrom)
	C := from
	if !early {
		C = L.AddDate(0, 0, -7)
	}
	out["as_of"], out["compared_with"], out["early"] = L.Format("2006-01-02"), C.Format("2006-01-02"), early
	var btcL, btcC *float64
	_ = s.DB.QueryRow(ctx, `select (select price_usd::float8 from coin_days where coin_id = 'bitcoin' and day = $1),
		(select price_usd::float8 from coin_days where coin_id = 'bitcoin' and day = $2)`, L, C).Scan(&btcL, &btcC)
	rel := 1.0
	if btcL != nil && btcC != nil && *btcC > 0 {
		rel = *btcL / *btcC
	} else if !L.Equal(C) {
		out["no_bitcoin"] = true
	}
	// the busiest groups on the latest day that hold any Solana pool, with
	// their first 20 Solana pools and each pool's price on the day compared with
	rows, err := s.DB.Query(ctx, `with g as (
			select c.category_id, coalesce(c.name, c.category_id) name, c.volume_24h from onchain_categories c
			where c.day = $1 and exists (select 1 from onchain_category_pools p where p.day = $1 and p.category_id = c.category_id and p.network = 'solana')
			order by c.volume_24h desc nulls last, c.category_id limit $4),
		p as (select p.*, row_number() over (partition by p.category_id order by p.rank) k from onchain_category_pools p
			where p.day = $1 and p.network = 'solana' and p.category_id in (select category_id from g)),
		c as (select distinct on (pool) pool, price_usd::float8 price, volume_24h::float8 vol from onchain_category_pools where day = $2 and network = 'solana' and price_usd > 0 order by pool, rank)
		select g.category_id, g.name, p.pool, coalesce(p.name, p.pool), p.price_usd::float8, c.price, p.volume_24h::float8, c.vol
		from g join p on p.category_id = g.category_id and p.k <= $3 left join c on c.pool = p.pool
		order by g.volume_24h desc nulls last, g.category_id, p.rank`, L, C, solanaPools, solanaGroups)
	if err != nil {
		writeErr(w, 500, "The Solana token groups could not be read.")
		return
	}
	defer rows.Close()
	var groups []*solanaGroup
	by := map[string]*solanaGroup{}
	// trading compares like with like: the pools read on both days
	sum, vol, volC := map[string]float64{}, map[string]float64{}, map[string]float64{}
	for rows.Next() {
		var id, name, pool, pname string
		var p, pc, pv, gv *float64
		if err := rows.Scan(&id, &name, &pool, &pname, &p, &pc, &pv, &gv); err != nil {
			writeErr(w, 500, "The Solana token groups could not be read.")
			return
		}
		g := by[id]
		if g == nil {
			g = &solanaGroup{ID: id, Name: name, Stage: "too_early"}
			by[id] = g
			groups = append(groups, g)
		}
		g.Pools++
		if p != nil && pc != nil && *p > 0 && *pc > 0 {
			if pv != nil && gv != nil {
				vol[id] += *pv
				volC[id] += *gv
			}
			ch := (*p / *pc)/rel - 1
			g.Counted++
			sum[id] += ch
			if g.Top == nil || ch > g.Top.Change {
				g.Top = &struct {
					Name   string  `json:"name"`
					Pool   string  `json:"pool"`
					Change float64 `json:"change"`
				}{pname, pool, ch}
			}
		}
	}
	if err := rows.Err(); err != nil {
		writeErr(w, 500, "The Solana token groups could not be read.")
		return
	}
	beating := 0
	for _, g := range groups {
		if g.Counted >= solanaMinPools {
			m := sum[g.ID] / float64(g.Counted)
			g.Change = &m
			if m > 0 {
				beating++
			}
			if c := volC[g.ID]; c > 0 {
				x := vol[g.ID] / c
				g.Volume = &x
			}
		} else {
			g.Top = nil
		}
	}
	// groups with a number first, best against Bitcoin first; then the rest
	sort.SliceStable(groups, func(i, j int) bool {
		a, b := groups[i], groups[j]
		if (a.Change == nil) != (b.Change == nil) {
			return a.Change != nil
		}
		return a.Change != nil && *a.Change > *b.Change
	})
	list := make([]solanaGroup, len(groups))
	for i, g := range groups {
		list[i] = *g
	}
	out["groups"], out["total"], out["beating"] = list, len(list), beating
	s.writeJSON(w, 200, out)
}
