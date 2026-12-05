package api

import (
	"net/http"
	"time"
)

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
