package api

import (
	"encoding/json"
	"net/http"
	"time"
)

// calls is every narrative the detector has named (A6 to A8), newest
// first: its stage then and now, its coins as frozen on the day, its
// warning signs with their thresholds and the latest reading of each, and
// the detector's runs. The outcome after 7 days is added once it is due.
func (s *Server) calls(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	type cond struct {
		Key       string   `json:"key"`
		Op        string   `json:"op"`
		Threshold float64  `json:"threshold"`
		AtCall    float64  `json:"at_call"`
		Latest    *float64 `json:"latest"`
		LatestDay *string  `json:"latest_day"`
		Hit       bool     `json:"hit"`
		// the first day the sign was hit (HANDOFF 5 Dec 01:34)
		HitOn *string `json:"hit_on"`
	}
	type point struct {
		Day string  `json:"day"`
		V   float64 `json:"v"`
	}
	type topCoin struct {
		Coin   string  `json:"coin"`
		Symbol string  `json:"symbol"`
		Change float64 `json:"change_7d"`
	}
	type member struct {
		Rank      int      `json:"rank"`
		Coin      string   `json:"coin"`
		Symbol    *string  `json:"symbol"`
		Name      *string  `json:"name"`
		Price     *float64 `json:"price_usd"`
		MarketCap *float64 `json:"market_cap"`
	}
	type call struct {
		ID         int64           `json:"id"`
		Category   string          `json:"category_id"`
		Name       string          `json:"name"`
		Day        string          `json:"named_on"`
		MadeAt     time.Time       `json:"made_at"`
		Stage      string          `json:"stage"`
		Current    string          `json:"stage_now"`
		Leader     *string         `json:"top_coin"`
		Measures   json.RawMessage `json:"measures"`
		Members    []member        `json:"coins"`
		Conditions []cond          `json:"warning_signs"`
		// its coins, counted equally, against Bitcoin since the day it was
		// named: one point a day (0.05 is 5% better than Bitcoin), and the latest
		Series []point `json:"since_series"`
		// the same coins over the 90 days before the naming, ending at 0 on
		// the day: looking back, it flatters the past (coins that left or
		// died are missing) and is never part of the record
		Back  []point  `json:"looking_back"`
		Since *float64 `json:"since"`
		Top   *topCoin `json:"top_coin_week"`
		Ahead [2]int   `json:"ahead_this_week"` // coins ahead of Bitcoin over the last 7 days, of those read
	}
	rows, err := s.DB.Query(ctx, `select id, category_id, name, day::text, made_at, stage, current, leader, measures from narrative_calls order by day desc, category_id`)
	if err != nil {
		writeErr(w, 500, "The narratives could not be read.")
		return
	}
	out := []*call{}
	by := map[int64]*call{}
	for rows.Next() {
		c := &call{Members: []member{}, Conditions: []cond{}, Series: []point{}, Back: []point{}}
		if err := rows.Scan(&c.ID, &c.Category, &c.Name, &c.Day, &c.MadeAt, &c.Stage, &c.Current, &c.Leader, &c.Measures); err != nil {
			rows.Close()
			writeErr(w, 500, "The narratives could not be read.")
			return
		}
		out = append(out, c)
		by[c.ID] = c
	}
	rows.Close()
	mrows, err := s.DB.Query(ctx, `select m.call_id, m.rank, m.coin_id, upper(k.symbol), k.name, m.price_usd::float8, m.market_cap::float8 from narrative_call_members m
		join narrative_calls c on c.id = m.call_id left join category_members k on k.day = c.day and k.category_id = c.category_id and k.coin_id = m.coin_id
		order by m.call_id, m.rank`)
	if err == nil {
		for mrows.Next() {
			var id int64
			var m member
			if mrows.Scan(&id, &m.Rank, &m.Coin, &m.Symbol, &m.Name, &m.Price, &m.MarketCap) == nil && by[id] != nil {
				by[id].Members = append(by[id].Members, m)
			}
		}
		mrows.Close()
	}
	crows, err := s.DB.Query(ctx, `select k.call_id, k.key, k.op, k.threshold::float8, k.at_call::float8, c.value::float8, c.day::text, coalesce(c.read and not c.holds, false),
			(select min(y.day)::text from narrative_checks y where y.call_id = k.call_id and y.key = k.key and y.read and not y.holds)
		from narrative_call_conditions k left join lateral (select * from narrative_checks x where x.call_id = k.call_id and x.key = k.key order by day desc limit 1) c on true
		order by k.call_id, k.key`)
	if err == nil {
		for crows.Next() {
			var id int64
			var c cond
			if crows.Scan(&id, &c.Key, &c.Op, &c.Threshold, &c.AtCall, &c.Latest, &c.LatestDay, &c.Hit, &c.HitOn) == nil && by[id] != nil {
				by[id].Conditions = append(by[id].Conditions, c)
			}
		}
		crows.Close()
	}
	// Bitcoin's last 30 days and each call's coins since it was named, from
	// the daily prices narratives keep (coin_days)
	type btcLine struct {
		Day    string  `json:"day"`
		From   float64 `json:"from"`
		To     float64 `json:"to"`
		Change float64 `json:"change_30d"`
	}
	var btc *btcLine
	var b btcLine
	if s.DB.QueryRow(ctx, `select l.day::text, f.price_usd::float8, l.price_usd::float8 from
		(select day, price_usd from coin_days where coin_id = 'bitcoin' and price_usd > 0 order by day desc limit 1) l
		join coin_days f on f.coin_id = 'bitcoin' and f.day = l.day - 30 and f.price_usd > 0`).Scan(&b.Day, &b.From, &b.To) == nil {
		b.Change = b.To/b.From - 1
		btc = &b
	}
	srows, err := s.DB.Query(ctx, `with b as (select day, price_usd::float8 p from coin_days where coin_id = 'bitcoin' and price_usd > 0)
		select m.call_id, d.day::text, avg((d.price_usd::float8 / d0.price_usd::float8) / (b.p / b0.p)) - 1
		from narrative_call_members m join narrative_calls c on c.id = m.call_id
		join coin_days d0 on d0.coin_id = m.coin_id and d0.day = c.day and d0.price_usd > 0
		join coin_days d on d.coin_id = m.coin_id and d.day >= c.day and d.price_usd > 0
		join b on b.day = d.day join b b0 on b0.day = c.day
		group by 1, 2 order by 1, 2`)
	if err == nil {
		for srows.Next() {
			var id int64
			var p point
			if srows.Scan(&id, &p.Day, &p.V) == nil && by[id] != nil {
				by[id].Series = append(by[id].Series, p)
				v := p.V
				by[id].Since = &v
			}
		}
		srows.Close()
	}
	brows, err := s.DB.Query(ctx, `with b as (select day, price_usd::float8 p from coin_days where coin_id = 'bitcoin' and price_usd > 0)
		select m.call_id, d.day::text, avg((d.price_usd::float8 / d0.price_usd::float8) / (b.p / b0.p)) - 1
		from narrative_call_members m join narrative_calls c on c.id = m.call_id
		join coin_days d0 on d0.coin_id = m.coin_id and d0.day = c.day and d0.price_usd > 0
		join coin_days d on d.coin_id = m.coin_id and d.day >= c.day - 90 and d.day <= c.day and d.price_usd > 0
		join b on b.day = d.day join b b0 on b0.day = c.day
		group by 1, 2 order by 1, 2`)
	if err == nil {
		for brows.Next() {
			var id int64
			var p point
			if brows.Scan(&id, &p.Day, &p.V) == nil && by[id] != nil {
				by[id].Back = append(by[id].Back, p)
			}
		}
		brows.Close()
	}
	wrows, err := s.DB.Query(ctx, `with l as (select max(day) d from coin_days where coin_id = 'bitcoin' and price_usd > 0),
		w as (select x.coin_id, x.price_usd::float8 / y.price_usd::float8 - 1 ch from l
			join coin_days x on x.day = l.d and x.price_usd > 0 join coin_days y on y.coin_id = x.coin_id and y.day = l.d - 7 and y.price_usd > 0)
		select m.call_id, m.coin_id, coalesce((select upper(symbol) from category_members k where k.coin_id = m.coin_id and symbol is not null order by day desc limit 1), m.coin_id),
			w.ch, w.ch > (select ch from w where coin_id = 'bitcoin')
		from narrative_call_members m join w on w.coin_id = m.coin_id order by m.call_id, w.ch desc`)
	if err == nil {
		for wrows.Next() {
			var id int64
			var t topCoin
			var ahead *bool
			if wrows.Scan(&id, &t.Coin, &t.Symbol, &t.Change, &ahead) == nil && by[id] != nil {
				c := by[id]
				if c.Top == nil {
					tc := t
					c.Top = &tc
				}
				c.Ahead[1]++
				if ahead != nil && *ahead {
					c.Ahead[0]++
				}
			}
		}
		wrows.Close()
	}
	type run struct {
		Day        string  `json:"day"`
		Categories int     `json:"categories"`
		Placed     int     `json:"placed"`
		Calls      int     `json:"named"`
		Note       *string `json:"note"`
	}
	runs := []run{}
	rrows, err := s.DB.Query(ctx, `select day::text, categories, placed, calls, note from narrative_runs order by day desc`)
	if err == nil {
		for rrows.Next() {
			var x run
			if rrows.Scan(&x.Day, &x.Categories, &x.Placed, &x.Calls, &x.Note) == nil {
				runs = append(runs, x)
			}
		}
		rrows.Close()
	}
	s.writeJSON(w, 200, map[string]any{"named": out, "runs": runs, "bitcoin": btc})
}
