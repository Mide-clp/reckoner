package api

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/mide-clp/reckoner/core/internal/reportcard"
)

// listsCard caches the report card for a few minutes: it is read from the
// database, and readings land every 5 minutes.
var listsCard struct {
	sync.Mutex
	at   time.Time
	out  map[string]any
	from *time.Time
	cmp  map[string]reportcard.Comparison
}

const listsCardTTL = 5 * time.Minute

type horizonJSON struct {
	N      int     `json:"n"`
	Mean   float64 `json:"mean"`
	Median float64 `json:"median"`
	TooFew bool    `json:"too_few"`
	// of the n tokens, those whose market was still there at this check
	Trading       int     `json:"still_trading"`
	Up            int     `json:"went_up"`
	Down          int     `json:"went_down"`
	MedianTrading float64 `json:"middle_still_trading"`
	Typical       float64 `json:"typical_move"` // the middle of their changes' sizes, up or down
	Stale         int     `json:"stale"`        // price unchanged because nobody traded: not in n
}

// listsCardHandler is the report card, with a row for each list since the
// recorder started. A row has the tokens followed and the mean price change
// at 1, 6 and 24 hours, with the number behind each. It also has the likely
// range at 24 hours, the share gone, and the comparison group with its draws
// and the listed tokens it was drawn for.
// Every mean carries its n. Under reportcard.MinTokens it is marked too few
// to judge.
func (s *Server) listsCardHandler(w http.ResponseWriter, r *http.Request) {
	out, _, _, err := s.reportCard(r.Context())
	if err != nil {
		writeErr(w, 500, "The lists could not be read.")
		return
	}
	s.writeJSON(w, 200, out)
}

// reportCard is the report card as sent, with each row's comparison and the
// recorder's first day, cached for listsCardTTL.
func (s *Server) reportCard(ctx context.Context) (map[string]any, map[string]reportcard.Comparison, *time.Time, error) {
	listsCard.Lock()
	defer listsCard.Unlock()
	if listsCard.out != nil && time.Since(listsCard.at) < listsCardTTL {
		return listsCard.out, listsCard.cmp, listsCard.from, nil
	}
	// the recorder's first and last reads. The card runs to the last one, so a
	// replayed snapshot never claims days it did not see. On a live service the
	// last read is now.
	var from, last *time.Time
	if err := s.DB.QueryRow(ctx, `select min(fetched_at), max(fetched_at) from list_snapshots`).Scan(&from, &last); err != nil {
		return nil, nil, nil, err
	}
	cmps := map[string]reportcard.Comparison{}
	now := time.Now().UTC()
	if last != nil && last.Before(now) {
		now = last.UTC().Add(time.Minute)
	}
	out := map[string]any{"from": nil, "to": now, "min_tokens": reportcard.MinTokens, "resamples": reportcard.Resamples,
		"gone_rule": "pool money under $1,000, or 90% of its pool money lost since it first appeared, at any check within 24 hours",
		"rows":      []any{}}
	// how many daily list records exist and how many are on Solana: the
	// page says "written to Solana" only once one is
	var made, onChain int
	if err := s.DB.QueryRow(ctx, `select count(distinct day), count(distinct day) filter (where memo_status = 'confirmed') from day_records where kind in ('lists', 'edition')`).Scan(&made, &onChain); err == nil {
		rec := map[string]any{"made": made, "on_solana": onChain}
		// the newest record on Solana, for the link to it
		var day, sig string
		if err := s.DB.QueryRow(ctx, `select day::text, memo_signature from day_records where kind in ('lists', 'edition') and memo_status = 'confirmed' and memo_signature is not null order by day desc, kind limit 1`).Scan(&day, &sig); err == nil {
			rec["latest"] = map[string]string{"day": day, "signature": sig}
		}
		out["records"] = rec
		out["cluster"] = s.S.Cluster
	}
	if from != nil {
		in, err := reportcard.Load(ctx, s.DB, *from, now)
		if err != nil {
			return nil, nil, nil, err
		}
		hz := func(c reportcard.Card) map[string]horizonJSON {
			m := map[string]horizonJSON{}
			for _, h := range reportcard.Horizons {
				x := c.At[h]
				m[h] = horizonJSON{N: x.N, Mean: x.Mean, Median: x.Median, TooFew: x.TooFew, Trading: x.Trading, Up: x.Up, Down: x.Down,
					MedianTrading: x.MedianTrading, Typical: x.Typical, Stale: x.Stale}
			}
			return m
		}
		card := func(c reportcard.Card) map[string]any {
			o := map[string]any{"tokens": c.Tokens, "empty_at_start": c.Empty, "at": hz(c), "gone": map[string]any{"n": c.Gone, "of": c.GoneOf, "share": c.GoneShare}}
			if c.HasRange {
				o["range_24h"] = map[string]float64{"lo": c.Lo24, "hi": c.Hi24}
			}
			return o
		}
		var rows []any
		for _, id := range reportcard.Rows {
			x := in[id]
			cmp := reportcard.Compare(x.Tokens, x.Matched, x.Controls, 1)
			cmps[id] = cmp
			row := card(cmp.List)
			row["id"] = id
			row["comparison"] = card(cmp.Control)
			// the listed tokens that got a comparison token: the like to set it beside
			row["compared"] = card(cmp.Matched)
			row["draws"] = x.Draws
			if cmp.HasDiff {
				row["diff_24h"] = cmp.Diff24
			}
			rows = append(rows, row)
		}
		out["from"], out["rows"] = from.UTC(), rows
	}
	listsCard.at, listsCard.out, listsCard.cmp, listsCard.from = time.Now(), out, cmps, from
	return out, cmps, from, nil
}
