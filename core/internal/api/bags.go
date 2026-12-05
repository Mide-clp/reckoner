package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/collect"
	"github.com/mide-clp/half-life/core/internal/lifetable"
	"github.com/mide-clp/half-life/core/internal/publish"
)

// bagRow is one holding that is a sampled launch, placed on its cohort's
// life table at the age it has reached.
type bagRow struct {
	cg.Holding
	Launchpad string    `json:"launchpad"`
	BornAt    time.Time `json:"born_at"`
	Age       string    `json:"age"` // the oldest reading age reached; "" under 1 hour
	Cohort    string    `json:"cohort_week"`
	Survival  *float64  `json:"survival"`
	Lo        *float64  `json:"lo"`
	Hi        *float64  `json:"hi"`
	N         int       `json:"n"`
	Reason    string    `json:"reason,omitempty"`
}

// bags is F21: the signed-in wallet's own holdings only. Balances are
// read through the service's key under a per-wallet allowance and never
// stored.
func (s *Server) bags(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if s.Hooks.Bags == nil {
		writeErr(w, http.StatusConflict, "My bags reads live balances. This copy shows sample data, so it cannot read a wallet.")
		return
	}
	visitor := r.RemoteAddr
	if s.lim != nil {
		visitor = s.lim.Client(r)
	}
	hs, at, err := s.Hooks.Bags(r.Context(), walletOf(r), visitor)
	switch {
	case errors.Is(err, collect.ErrAllowance), errors.Is(err, collect.ErrVisitorAllowance):
		writeErr(w, http.StatusTooManyRequests, err.Error())
		return
	case err != nil:
		writeErr(w, http.StatusBadGateway, "Your balances could not be read just now. Try again in a few minutes.")
		return
	}
	res, _ := s.result()
	mints := make([]string, 0, len(hs))
	for _, h := range hs {
		mints = append(mints, h.Mint)
	}
	type lrow struct {
		pad  string
		born time.Time
	}
	found := map[string]lrow{}
	rows, err := s.DB.Query(r.Context(), `select base_mint, launchpad_id, born_at from launches where base_mint = any($1)`, mints)
	if err == nil {
		for rows.Next() {
			var m string
			var x lrow
			if rows.Scan(&m, &x.pad, &x.born) == nil {
				found[m] = x
			}
		}
		rows.Close()
	}
	in, out := []bagRow{}, []cg.Holding{}
	for _, h := range hs {
		x, ok := found[h.Mint]
		if !ok {
			out = append(out, h)
			continue
		}
		b := bagRow{Holding: h, Launchpad: x.pad, BornAt: x.born}
		for _, a := range lifetable.Ages {
			if res.AsOf.Sub(x.born) >= a.Dur {
				b.Age = a.Key
			}
		}
		wk := publish.Monday(x.born)
		b.Cohort = wk.Format("2006-01-02")
		t, ok := res.Tables[publish.TableKey(x.pad, "liquid_5k", b.Cohort)]
		switch {
		case b.Age == "":
			b.Reason = "younger than 1 hour"
		case !ok:
			b.Reason = "the week it was born in has no table yet"
		default:
			if row, ok := t.RowAt(b.Age); ok {
				b.Survival, b.Lo, b.Hi, b.N, b.Reason = row.Survival, row.Lo, row.Hi, row.AtRisk, row.Reason
			}
		}
		in = append(in, b)
	}
	s.writeJSON(w, 200, map[string]any{"wallet": walletOf(r), "read_at": at, "in_sample": in, "not_in_sample": out,
		"definition": "liquid_5k", "allowance_per_day": collect.BagsPerWallet,
		"holdings_read_max": 100,
		"note":              "Only your own wallet's holdings are shown. Balances are read through Half-Life's CoinGecko key, at most 10 times a day, and are not stored. One page of up to 100 holdings is read, so a wallet holding more is shown in part."})
}
