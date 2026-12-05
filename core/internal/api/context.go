package api

import (
	"net/http"
	"sort"
	"time"

	"github.com/mide-clp/half-life/core/internal/lifetable"
	"github.com/mide-clp/half-life/core/internal/narratives"
	"github.com/mide-clp/half-life/core/internal/note"
	"github.com/mide-clp/half-life/core/internal/publish"
)

func (s *Server) narratives(w http.ResponseWriter, r *http.Request) {
	res, mc := s.result()
	all := map[string]narratives.Series{}
	names := map[string]string{}
	var last time.Time
	for _, sn := range mc.Snaps {
		all[sn.Sector] = append(all[sn.Sector], narratives.Point{Day: sn.Day, MarketCap: sn.MarketCap, Volume: sn.Volume})
		names[sn.Sector] = sn.Name
		if sn.Day.After(last) {
			last = sn.Day
		}
	}
	for _, d := range mc.Sectors {
		names[d.ID] = d.Name
	}
	sol := map[time.Time]float64{}
	for _, m := range mc.Mood {
		if m.SolUSD != nil {
			sol[narratives.Day(m.Day)] = *m.SolUSD
		}
	}
	shares := narratives.Shares(all, last)
	surv := map[string]publish.SectorRow{}
	for _, x := range res.Sectors {
		surv[x.ID] = x
	}
	type sectorJSON struct {
		ID         string                  `json:"id"`
		Name       string                  `json:"name"`
		MarketCap  float64                 `json:"market_cap"`
		Share      float64                 `json:"share"`
		ChangePts  *float64                `json:"share_change_pts"`
		Volume     float64                 `json:"volume_24h"`
		VolRatio   *float64                `json:"volume_ratio"`
		RelSOL30d  *float64                `json:"rel_sol_30d"`
		Spark      []narratives.IndexPoint `json:"spark"`
		Launches   int                     `json:"launches"`
		Survival7d lifetable.Share         `json:"survival_7d"`
		FigureID   string                  `json:"figure_id"`
	}
	var out []sectorJSON
	var first time.Time
	for id, ser := range all {
		if len(ser) > 0 && (first.IsZero() || ser[0].Day.Before(first)) {
			first = ser[0].Day
		}
		p, _ := ser.At(last)
		x := sectorJSON{ID: id, Name: names[id], MarketCap: p.MarketCap, Share: shares[id], Volume: p.Volume,
			Spark: narratives.Indexed(ser, sol, last, 30), Launches: surv[id].Launches, Survival7d: surv[id].Survival7d, FigureID: surv[id].FigureID}
		if v, ok := narratives.ShareChange(all, id, last, 7); ok {
			x.ChangePts = &v
		}
		if v, ok := narratives.RelSOL(ser, sol, last, 30); ok {
			x.RelSOL30d = &v
		}
		if v, ok := narratives.VolumeRatio(ser, last); ok {
			x.VolRatio = &v
		}
		if x.Survival7d.N == 0 && x.Survival7d.Reason == "" {
			x.Survival7d = lifetable.NewShare(0, 0)
		}
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].MarketCap > out[j].MarketCap })
	var up, down *note.Sector
	var ids []string
	for _, x := range out {
		if x.ChangePts == nil {
			continue
		}
		if up == nil || *x.ChangePts > *up.ChangePts {
			up = &note.Sector{Name: x.Name, ChangePts: x.ChangePts, Share: x.Share}
		}
		if down == nil || *x.ChangePts < *down.ChangePts {
			down = &note.Sector{Name: x.Name, ChangePts: x.ChangePts, Share: x.Share}
		}
	}
	var starts *time.Time
	if up == nil && !first.IsZero() {
		t := first.AddDate(0, 0, 7)
		starts = &t
	}
	for _, x := range out {
		ids = append(ids, x.FigureID)
	}
	s.writeJSON(w, 200, map[string]any{"as_of": res.AsOf, "day": last.Format("2006-01-02"), "sectors": out,
		"sentence": note.Narratives(up, down, res.AsOf, res.Kind, ids, starts), "change_starts": starts,
		"no_sector": map[string]any{"launches": res.NoSector.Launches, "survival_7d": res.NoSector.Survival7d, "figure_id": res.NoSector.FigureID},
		"note":      "Share is each theme's part of the value of the Solana themes Half-Life tracks, from CoinGecko's categories. Change is from two stored snapshots 7 days apart, never CoinGecko's own change field."})
}

func (s *Server) mood(w http.ResponseWriter, r *http.Request) {
	res, mc := s.result()
	days := mc.Mood
	if len(days) > 14 {
		days = days[len(days)-14:]
	}
	missing := []string{}
	var latest any
	if n := len(days); n > 0 {
		l := days[n-1]
		if l.FearGreed == nil {
			missing = append(missing, "fear_greed")
		}
		latest = map[string]any{"day": l.Day.Format("2006-01-02"), "fear_greed": l.FearGreed, "sol_usd": l.SolUSD, "sol_change_7d": l.SolChange}
	}
	out := []map[string]any{}
	for _, d := range days {
		out = append(out, map[string]any{"day": d.Day.Format("2006-01-02"), "fear_greed": d.FearGreed, "sol_usd": d.SolUSD, "new_pools": d.NewPools})
	}
	s.writeJSON(w, 200, map[string]any{"as_of": res.AsOf, "days": out, "latest": latest, "missing": missing,
		"note": "Mood is context. It is not part of any survival number. New pools are the pools Half-Life checked that day, not every pool launched."})
}

func (s *Server) buyers(w http.ResponseWriter, r *http.Request) {
	res, _ := s.result()
	bands := res.BuyerBands
	if bands == nil {
		bands = []publish.BuyerBand{}
	}
	// a wallet is listed only when its owner chose to make it public
	public := []publish.Buyer{}
	if len(res.Buyers) > 0 {
		opted := map[string]bool{}
		rows, err := s.DB.Query(r.Context(), `select wallet from wallet_prefs where buyer_public`)
		if err == nil {
			for rows.Next() {
				var wa string
				if rows.Scan(&wa) == nil {
					opted[wa] = true
				}
			}
			rows.Close()
		}
		for _, b := range res.Buyers {
			if opted[b.Wallet] {
				public = append(public, b)
			}
		}
	}
	s.writeJSON(w, 200, map[string]any{"as_of": res.AsOf, "base_share": res.BaseShare, "ranked_on_born_before": res.BandsRankedBefore,
		"base": "tokens born from ranked_on_born_before on with a recorded early buy", "min_buys": publish.BuyerMin,
		"qualifying_wallets": len(res.Buyers), "bands": bands, "public_wallets": public,
		"note": "Wallet addresses are personal: none is listed unless its owner signed in and chose to show it. Early buys are read from CoinGecko pool trades, at most 300 a pool, so busy pools are under-counted. Wallets are ranked on tokens launched before ranked_on_born_before. The bands report only later tokens, so a band is not scored on the record it was ranked on. Shares are pulled toward the average for small samples. This is not advice."})
}

// pipeline is the line of stations, counted over the 24 hours before as_of.
func (s *Server) pipeline(w http.ResponseWriter, r *http.Request) {
	res, _ := s.result()
	end := res.AsOf
	start := end.Add(-24 * time.Hour)
	bin := func(t time.Time) int {
		if t.Before(start) || t.After(end) {
			return -1
		}
		i := int(t.Sub(start) / time.Hour)
		if i > 23 {
			i = 23
		}
		return i
	}
	type station struct {
		ID    string `json:"id"`
		Label string `json:"label"`
		Count int    `json:"count_24h"`
		Spark []int  `json:"spark"`
		Note  string `json:"note,omitempty"`
	}
	mk := func(id, label string) *station { return &station{ID: id, Label: label, Spark: make([]int, 24)} }
	sampled, r1, r24, r7 := mk("sampled", "Picked to check"), mk("read_1h", "Checked at 1 hour"), mk("read_24h", "Checked at 1 day"), mk("read_7d", "Checked at 7 days")
	for _, l := range res.Data.Launches {
		if i := bin(l.BornAt); i >= 0 {
			sampled.Count++
			sampled.Spark[i]++
		}
		for _, x := range []struct {
			age string
			st  *station
		}{{"1h", r1}, {"24h", r24}, {"7d", r7}} {
			if rd, ok := l.Readings[x.age]; ok && rd.ObservedAt != nil {
				if i := bin(*rd.ObservedAt); i >= 0 {
					x.st.Count++
					x.st.Spark[i]++
				}
			}
		}
	}
	born := mk("born", "Launched on Solana")
	if res.SampledShare != nil && *res.SampledShare > 0 {
		for i, v := range sampled.Spark {
			born.Spark[i] = int(float64(v) / *res.SampledShare)
		}
		born.Count = int(float64(sampled.Count) / *res.SampledShare)
		born.Note = "estimated from the share of picked tokens; Half-Life does not see every launch"
	} else {
		born.Note = "not known: no tokens picked yet"
	}
	// product review finding 2: name what it counts; it is the base of
	// the week's tables, cohort.n on every other route
	tables := mk("tables", "Picked tokens, launched "+res.Cohort.Label())
	tables.Count = res.Cohort.N
	tables.Note = "the tokens this week's tables are about"
	s.writeJSON(w, 200, map[string]any{"as_of": res.AsOf, "stations": []*station{born, sampled, r1, r24, r7, tables}})
}
