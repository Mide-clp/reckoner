package api

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/half-life/core/internal/figures"
	"github.com/mide-clp/half-life/core/internal/labels"
	"github.com/mide-clp/half-life/core/internal/lifetable"
	"github.com/mide-clp/half-life/core/internal/links"
	"github.com/mide-clp/half-life/core/internal/publish"
)

// member is one launch behind a figure, with its status for that figure.
type member struct {
	l      lifetable.Launch
	status string
}

var stateWord = map[lifetable.State]string{
	lifetable.NotYet: "not_yet", lifetable.Unread: "unread", lifetable.Alive: "alive", lifetable.Died: "dead", lifetable.Dead: "dead",
}

func ageIndex(k string) int {
	for i, a := range lifetable.Ages {
		if a.Key == k {
			return i
		}
	}
	return 4
}

// members lists the launches a figure counted.
func members(res *publish.Result, f figures.Figure) []member {
	sc := f.Scope
	def, ok := lifetable.DefinitionByKey(sc.Definition)
	if !ok {
		def, _ = lifetable.DefinitionByKey("liquid_5k")
	}
	age := sc.Age
	if age == "" {
		age = "7d"
	}
	ai := ageIndex(age)
	causeOf := map[int64]string{}
	if strings.HasPrefix(sc.Split, "cause:") {
		for _, d := range res.Deaths {
			if d.Floor == def.Key {
				causeOf[d.Launch] = d.Cause
			}
		}
	}
	var out []member
	for _, l := range res.Data.Launches {
		if sc.Launchpad != publish.All && l.Launchpad != sc.Launchpad {
			continue
		}
		if l.BornAt.Before(sc.From) || !l.BornAt.Before(sc.To) {
			continue
		}
		st := stateWord[lifetable.States(l, def, res.AsOf)[ai]]
		parts := strings.Split(sc.Split, ":")
		switch parts[0] {
		case "":
		case "check":
			found := false
			for _, c := range res.Data.Checks[l.ID] {
				if len(parts) == 3 && c.CheckID == parts[1] && c.Outcome == parts[2] {
					found = true
				}
			}
			if !found {
				continue
			}
		case "sector":
			ss := res.Data.Sectors[l.ID]
			if parts[1] == "none" {
				if len(ss) > 0 {
					continue
				}
			} else {
				found := false
				for _, s := range ss {
					found = found || s == parts[1]
				}
				if !found {
					continue
				}
			}
		case "cause":
			if causeOf[l.ID] != parts[1] {
				continue
			}
			st = "dead"
		case "funnel":
			switch parts[1] {
			case "graduated":
				if l.GraduatedAt == nil {
					continue
				}
			case "listed":
				if !l.Listed {
					continue
				}
			case "liquid_7d":
				if st != "alive" {
					continue
				}
			}
		case "runner":
			switch lifetable.Runner(l) {
			case lifetable.RunnerYes:
				st = "runner"
			case lifetable.RunnerNo:
				st = "not_a_runner"
			default:
				st = "too_few_readings"
			}
		}
		out = append(out, member{l, st})
	}
	return out
}

func (s *Server) pools(w http.ResponseWriter, r *http.Request) {
	res, _ := s.result()
	f, ok := res.Figures[r.URL.Query().Get("figure")]
	if !ok {
		writeErr(w, 404, "Name a figure: /api/pools?figure=<id>.")
		return
	}
	ms := members(res, f)
	status := r.URL.Query().Get("status")
	counts := map[string]int{}
	var keep []member
	for _, m := range ms {
		counts[m.status]++
		if status == "" || m.status == status {
			keep = append(keep, m)
		}
	}
	sort.Slice(keep, func(i, j int) bool {
		if !keep[i].l.BornAt.Equal(keep[j].l.BornAt) {
			return keep[i].l.BornAt.After(keep[j].l.BornAt)
		}
		return keep[i].l.ID > keep[j].l.ID
	})
	off, _ := strconv.Atoi(r.URL.Query().Get("cursor"))
	if off < 0 || off > len(keep) {
		off = 0
	}
	end := off + 50
	if end > len(keep) {
		end = len(keep)
	}
	page := keep[off:end]
	ids := make([]int64, len(page))
	for i, m := range page {
		ids[i] = m.l.ID
	}
	type info struct{ mint, name, symbol, pool string }
	byID := map[int64]info{}
	rows, err := s.DB.Query(r.Context(), `select id, base_mint, name, symbol, first_pool from launches where id = any($1)`, ids)
	if err == nil {
		for rows.Next() {
			var id int64
			var x info
			if rows.Scan(&id, &x.mint, &x.name, &x.symbol, &x.pool) == nil {
				byID[id] = x
			}
		}
		rows.Close()
	}
	type poolJSON struct {
		Address        string    `json:"address"`
		Mint           string    `json:"mint"`
		Name           string    `json:"name"`
		Symbol         string    `json:"symbol"`
		Launchpad      string    `json:"launchpad"`
		BornAt         time.Time `json:"born_at"`
		Status         string    `json:"status"`
		LastAge        string    `json:"last_age"`
		LastReserveUSD *float64  `json:"last_reserve_usd"`
	}
	out := []poolJSON{}
	for _, m := range page {
		x := byID[m.l.ID]
		p := poolJSON{Address: x.pool, Mint: x.mint, Name: x.name, Symbol: x.symbol, Launchpad: m.l.Launchpad, BornAt: m.l.BornAt, Status: m.status}
		for _, a := range lifetable.Ages {
			if rd, ok := m.l.Readings[a.Key]; ok && rd.ObservedAt != nil {
				p.LastAge, p.LastReserveUSD = a.Key, rd.ReserveUSD
			}
		}
		out = append(out, p)
	}
	var next any
	if end < len(keep) {
		next = strconv.Itoa(end)
	}
	s.writeJSON(w, 200, map[string]any{"figure_id": f.ID, "pools": out, "next_cursor": next, "total": len(keep), "counts": counts})
}

func (s *Server) pool(w http.ResponseWriter, r *http.Request) {
	res, _ := s.result()
	c := choice(r)
	addr := r.PathValue("address")
	ctx := r.Context()
	var (
		id                   int64
		mint, name, sym, pad string
		first, current       string
		born                 time.Time
		grad                 *time.Time
		coin                 *string
	)
	err := s.DB.QueryRow(ctx, `select l.id, l.base_mint, l.name, l.symbol, l.launchpad_id, l.first_pool, l.current_pool, l.born_at, l.graduated_at, l.coingecko_coin_id
		from launches l where l.first_pool = $1 or l.current_pool = $1 or l.base_mint = $1
		   or exists (select 1 from launch_pools p where p.launch_id = l.id and p.pool_address = $1) limit 1`, addr).
		Scan(&id, &mint, &name, &sym, &pad, &first, &current, &born, &grad, &coin)
	if err != nil {
		writeErr(w, 404, "Half-Life has not followed a pool or token at that address.")
		return
	}
	if grad != nil && grad.After(res.AsOf) {
		grad = nil
	}
	l, inData := res.Data.Launch(id)
	var states []lifetable.State
	if inData {
		states = lifetable.States(l, c.Def, res.AsOf)
	}
	type readingJSON struct {
		Age        string     `json:"age"`
		DueAt      time.Time  `json:"due_at"`
		ObservedAt *time.Time `json:"observed_at"`
		Status     string     `json:"status"`
		OnTime     *bool      `json:"on_time"`
		ReserveUSD *float64   `json:"reserve_usd"`
		ReserveSOL *float64   `json:"reserve_sol"`
		Volume     *float64   `json:"volume_24h_usd"`
		Swaps      *int       `json:"swaps_24h"`
		PriceUSD   *float64   `json:"price_usd"`
		Pool       string     `json:"pool_address"`
		Graduated  bool       `json:"graduated"`
		Hash       *string    `json:"resp_hash"`
		State      string     `json:"state"`
	}
	var readings []readingJSON
	rows, err := s.DB.Query(ctx, `select age, due_at, observed_at, status, reserve_usd::float8, reserve_sol::float8, volume_24h_usd::float8, swaps_24h, price_usd::float8, pool_address, graduated, resp_hash
		from observations where launch_id = $1 order by due_at`, id)
	if err == nil {
		for rows.Next() {
			var x readingJSON
			if rows.Scan(&x.Age, &x.DueAt, &x.ObservedAt, &x.Status, &x.ReserveUSD, &x.ReserveSOL, &x.Volume, &x.Swaps, &x.PriceUSD, &x.Pool, &x.Graduated, &x.Hash) != nil {
				continue
			}
			if x.ObservedAt != nil && x.ObservedAt.After(res.AsOf) {
				x.ObservedAt, x.Status, x.ReserveUSD, x.ReserveSOL, x.Volume, x.Swaps, x.PriceUSD, x.Hash = nil, "due", nil, nil, nil, nil, nil, nil
			}
			if x.ObservedAt != nil {
				ot := x.Status == lifetable.StatusOK || x.Status == lifetable.StatusMissing
				x.OnTime = &ot
			}
			x.State = "not_yet"
			if states != nil {
				x.State = stateWord[states[ageIndex(x.Age)]]
			}
			readings = append(readings, x)
		}
		rows.Close()
	}
	type checkJSON struct {
		CheckID   string   `json:"check_id"`
		Label     string   `json:"label"`
		Term      string   `json:"term"`
		Outcome   string   `json:"outcome"`
		Value     *float64 `json:"value"`
		Threshold *float64 `json:"threshold"`
		Reason    string   `json:"reason"`
		Claim     string   `json:"claim"`
		Source    string   `json:"source"`
	}
	checks := []checkJSON{}
	for _, cl := range publish.CheckLabels {
		for _, ch := range res.Data.Checks[id] {
			if ch.CheckID == cl.ID {
				checks = append(checks, checkJSON{ch.CheckID, cl.Label, cl.Term, ch.Outcome, ch.Value, ch.Threshold, ch.Reason, ch.Claim, ch.Source})
			}
		}
	}
	var removal any
	var rUSD float64
	var rTx string
	var rAt time.Time
	if err := s.DB.QueryRow(ctx, `select usd::float8, tx_signature, at from liquidity_events
		where kind = 'remove' and at <= $2 and pool_address in (select pool_address from launch_pools where launch_id = $1)
		order by usd desc limit 1`, id, res.AsOf).Scan(&rUSD, &rTx, &rAt); err == nil {
		removal = map[string]any{"usd": rUSD, "tx_signature": rTx, "at": rAt, "tx_url": links.TxLink(rTx, "")}
	}
	var death any
	if c.Def.Trading == false {
		for _, d := range res.Deaths {
			if d.Launch == id && d.Floor == c.Def.Key {
				death = map[string]any{"cause": d.Cause, "age": d.Age, "tx_signature": d.Tx}
			}
		}
	}
	pname := res.PadName(pad)
	ls := append(append(links.PairLinks(current), links.TokenLinks(mint)...), links.CoinLinks(deref(coin))...)
	if first != current {
		ls = append(links.PairLinks(first)[:1], ls...)
		ls[0].Label = "Solscan first pool"
	}
	runner := false
	if inData {
		runner = lifetable.Runner(l) == lifetable.RunnerYes
	}
	listed := coin != nil
	var gradPool any
	if grad != nil {
		gradPool = current
	}
	s.writeJSON(w, 200, map[string]any{
		"pool": map[string]any{"address": current, "first_pool": first, "mint": mint, "name": name, "symbol": sym,
			"launchpad": pad, "launchpad_name": pname, "born_at": born, "graduated_at": grad, "graduated_pool": gradPool,
			"coingecko_coin_id": coin, "listed": listed,
			"labels": labels.Derive(labels.Input{Sectors: res.Data.Sectors[id], Graduated: grad != nil, Listed: listed, Launchpad: pname, Mint: mint}),
			"links":  ls},
		"floor": c.Floor, "alive": c.Alive, "definition": c.Def.Key,
		"readings": readings, "checks": checks, "largest_removal": removal, "death": death, "runner": runner,
		"as_of": res.AsOf,
		"note":  "This page shows what was read. It gives no score, no target and no advice.",
	})
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
