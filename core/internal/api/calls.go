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
	type member struct {
		Rank      int      `json:"rank"`
		Coin      string   `json:"coin"`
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
	}
	rows, err := s.DB.Query(ctx, `select id, category_id, name, day::text, made_at, stage, current, leader, measures from narrative_calls order by day desc, category_id`)
	if err != nil {
		writeErr(w, 500, "The narratives could not be read.")
		return
	}
	out := []*call{}
	by := map[int64]*call{}
	for rows.Next() {
		c := &call{Members: []member{}, Conditions: []cond{}}
		if err := rows.Scan(&c.ID, &c.Category, &c.Name, &c.Day, &c.MadeAt, &c.Stage, &c.Current, &c.Leader, &c.Measures); err != nil {
			rows.Close()
			writeErr(w, 500, "The narratives could not be read.")
			return
		}
		out = append(out, c)
		by[c.ID] = c
	}
	rows.Close()
	mrows, err := s.DB.Query(ctx, `select call_id, rank, coin_id, price_usd::float8, market_cap::float8 from narrative_call_members order by call_id, rank`)
	if err == nil {
		for mrows.Next() {
			var id int64
			var m member
			if mrows.Scan(&id, &m.Rank, &m.Coin, &m.Price, &m.MarketCap) == nil && by[id] != nil {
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
	s.writeJSON(w, 200, map[string]any{"named": out, "runs": runs})
}
