package api

import (
	"net/http"
	"time"

	"github.com/mide-clp/half-life/core/internal/collect"
)

// meterParts group the loops by what their calls are for, as How it works
// names them (HANDOFF redraw 12). A loop in no part is counted in "Other".
var meterParts = []struct {
	Key   string
	Loops []string
}{
	{"lists", []string{"lists", "lists.coins"}},
	{"later", []string{"followups", "controls", "panel"}},
	{"launchpads", []string{"launchpads.map", "sampler", "reader", "birth", "deaths", "sol.price", "buyers", "backfill"}},
	{"narratives", []string{"categories", "narratives", "narratives.members", "narratives.history", "narratives.prices", "mood"}},
	{"wallets", []string{"wallet", "bags"}},
}

// meter is GET /api/meter: today's CoinGecko calls by part, as the client
// counted them before each call, against the app's daily allowance.
func (s *Server) meter(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	day := time.Now().UTC().Format("2006-01-02")
	got := map[string]int{}
	rows, err := s.DB.Query(ctx, `select host, calls from api_calls where day = $1::date and host like 'coingecko-%'`, day)
	if err != nil {
		writeErr(w, 500, "The call count could not be read.")
		return
	}
	for rows.Next() {
		var h string
		var n int
		if rows.Scan(&h, &n) == nil {
			got[h] = n
		}
	}
	rows.Close()
	type part struct {
		Key   string `json:"key"`
		Calls int    `json:"calls"`
	}
	parts := []part{}
	sum := 0
	for _, p := range meterParts {
		n := 0
		for _, l := range p.Loops {
			n += got[collect.QuotaHost(l)]
		}
		parts = append(parts, part{p.Key, n})
		sum += n
	}
	total := got[collect.AppHost]
	if total == 0 {
		total = sum
	}
	if other := total - sum; other > 0 {
		parts = append(parts, part{"other", other})
	}
	s.writeJSON(w, 200, map[string]any{"day": day, "at": time.Now().UTC(), "calls": total, "allowance": s.S.DailyCalls, "reserve": collect.Reserve, "parts": parts})
}
