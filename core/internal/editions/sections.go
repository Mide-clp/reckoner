package editions

import (
	"bytes"
	"context"
	"encoding/csv"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/half-life/core/internal/reportcard"
)

// The combined edition (PLAN-v3 A11, redraw 10): beside Launchpads, the
// week's Lists and Narratives go in the same data file, so the one
// fingerprint in the memo seals all three. Both sections are left out of
// an edition frozen before they existed, so older data files keep their
// bytes.

// ListRow is one list's line in the edition: the tokens that first
// appeared on it in the cohort week and what they did a day later.
type ListRow struct {
	ID     string   `json:"id,omitempty"`
	Tokens int      `json:"tokens"`
	N24    int      `json:"n_24h"`
	Mean24 *float64 `json:"mean_24h"` // nil when too few to judge
	Lo24   *float64 `json:"lo_24h"`
	Hi24   *float64 `json:"hi_24h"`
	TooFew bool     `json:"too_few"`
	Gone   int      `json:"gone"`
	GoneOf int      `json:"gone_of"`
	// the comparison group drawn for this list's tokens, read the same way
	Comparison *ListRow `json:"comparison,omitempty"`
}

// DayRecord is one day's record of a feature, hashed at 00:05 UTC the next
// day; its memo carries the hash.
type DayRecord struct {
	Day    string `json:"day"`
	Kind   string `json:"kind"`
	Items  int    `json:"items"`
	SHA256 string `json:"sha256"`
}

// ListsSection is the Lists part of an edition.
type ListsSection struct {
	From      string      `json:"from"` // first appearances from this day
	To        string      `json:"to"`   // to this day, inclusive
	MinTokens int         `json:"min_tokens"`
	Rows      []ListRow   `json:"rows"`
	Days      []DayRecord `json:"days"`
}

// NarrCall is one named narrative as it stood on the section's day.
type NarrCall struct {
	ID         int64    `json:"id"`
	Category   string   `json:"category_id"`
	Name       string   `json:"name"`
	NamedOn    string   `json:"named_on"`
	StageNamed string   `json:"stage_named"`
	Stage      string   `json:"stage"`
	Coins      int      `json:"coins"`
	Signs      int      `json:"warning_signs"`
	SignsHit   int      `json:"signs_hit"`
	VsBitcoin  *float64 `json:"vs_bitcoin"` // its coins, counted equally, against Bitcoin since it was named
}

// NarrSection is the Narratives part of an edition: every narrative named
// by the week's last day, the ones that did badly too.
type NarrSection struct {
	Day   string      `json:"day"`
	Named int         `json:"named_this_week"`
	Calls []NarrCall  `json:"calls"`
	Days  []DayRecord `json:"days"`
}

func rowOf(id string, c reportcard.Card) ListRow {
	h := c.At["24h"]
	r := ListRow{ID: id, Tokens: c.Tokens, N24: h.N, TooFew: h.TooFew, Gone: c.Gone, GoneOf: c.GoneOf}
	if !h.TooFew {
		m := h.Mean
		r.Mean24 = &m
		if c.HasRange {
			lo, hi := c.Lo24, c.Hi24
			r.Lo24, r.Hi24 = &lo, &hi
		}
	}
	return r
}

func dayRecords(ctx context.Context, db *pgxpool.Pool, kind string, from, to time.Time) ([]DayRecord, error) {
	rows, err := db.Query(ctx, `select day::text, kind, items, sha256 from day_records where sha256 is not null and kind = $1 and day >= $2 and day < $3 order by day`, kind, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DayRecord{}
	for rows.Next() {
		var d DayRecord
		if err := rows.Scan(&d.Day, &d.Kind, &d.Items, &d.SHA256); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// LoadLists reads the Lists section for the cohort week starting week.
// Nil when no token first appeared on a list that week.
func LoadLists(ctx context.Context, db *pgxpool.Pool, week time.Time) (*ListsSection, error) {
	end := week.AddDate(0, 0, 7)
	in, err := reportcard.Load(ctx, db, week, end)
	if err != nil {
		return nil, err
	}
	s := &ListsSection{From: week.Format("2006-01-02"), To: end.AddDate(0, 0, -1).Format("2006-01-02"), MinTokens: reportcard.MinTokens}
	some := false
	for _, id := range reportcard.Rows {
		x := in[id]
		cmp := reportcard.Compare(x.Tokens, x.Controls, 1)
		r := rowOf(id, cmp.List)
		c := rowOf(id, cmp.Control)
		c.ID = ""
		r.Comparison = &c
		s.Rows = append(s.Rows, r)
		some = some || r.Tokens > 0
	}
	if !some {
		return nil, nil
	}
	if s.Days, err = dayRecords(ctx, db, "lists", week, end); err != nil {
		return nil, err
	}
	return s, nil
}

// LoadNarratives reads the Narratives section as of the week's last day.
// Nil when nothing had been named by then.
func LoadNarratives(ctx context.Context, db *pgxpool.Pool, week time.Time) (*NarrSection, error) {
	end := week.AddDate(0, 0, 7)
	last := end.AddDate(0, 0, -1)
	rows, err := db.Query(ctx, `
		with c as (select * from narrative_calls where day <= $1),
		b as (select day, price_usd::float8 p from coin_days where coin_id = 'bitcoin' and price_usd > 0),
		since as (
			select m.call_id, avg((d.price_usd::float8 / d0.price_usd::float8) / (b.p / b0.p)) - 1 v
			from narrative_call_members m join c on c.id = m.call_id
			join coin_days d0 on d0.coin_id = m.coin_id and d0.day = c.day and d0.price_usd > 0
			join coin_days d on d.coin_id = m.coin_id and d.price_usd > 0
				and d.day = (select max(day) from b where b.day <= $1) and d.day > c.day
			join b on b.day = d.day join b b0 on b0.day = c.day
			group by 1)
		select c.id, c.category_id, c.name, c.day::text, c.stage,
			coalesce((select s.to_stage from narrative_stages s where s.call_id = c.id and s.day <= $1 order by s.day desc limit 1), c.stage),
			(select count(*) from narrative_call_members m where m.call_id = c.id),
			(select count(*) from narrative_call_conditions k where k.call_id = c.id),
			(select count(*) from narrative_checks x where x.call_id = c.id and x.read and not x.holds
				and x.day = (select max(y.day) from narrative_checks y where y.call_id = c.id and y.day <= $1)),
			since.v
		from c left join since on since.call_id = c.id
		order by c.day, c.category_id`, last)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	s := &NarrSection{Day: last.Format("2006-01-02"), Calls: []NarrCall{}}
	for rows.Next() {
		var n NarrCall
		if err := rows.Scan(&n.ID, &n.Category, &n.Name, &n.NamedOn, &n.StageNamed, &n.Stage, &n.Coins, &n.Signs, &n.SignsHit, &n.VsBitcoin); err != nil {
			return nil, err
		}
		if n.NamedOn >= week.Format("2006-01-02") {
			s.Named++
		}
		s.Calls = append(s.Calls, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if len(s.Calls) == 0 {
		return nil, nil
	}
	if s.Days, err = dayRecords(ctx, db, "narratives", week, end); err != nil {
		return nil, err
	}
	return s, nil
}

func fp(p *float64) string {
	if p == nil {
		return ""
	}
	return strconv.FormatFloat(*p, 'f', 6, 64)
}

// sectionFiles adds lists.csv and narratives.csv when the edition has them.
func sectionFiles(ds *Dataset, out map[string][]byte, rows map[string]int) {
	if ds.Lists != nil {
		var b bytes.Buffer
		b.WriteString(header(ds) + "\n")
		cw := csv.NewWriter(&b)
		_ = cw.Write([]string{"list", "group", "appeared_from", "appeared_to", "tokens", "read_at_24h", "mean_change_24h", "range_lo", "range_hi", "too_few", "gone", "gone_of"})
		n := 0
		for _, r := range ds.Lists.Rows {
			for _, x := range []struct {
				g string
				r *ListRow
			}{{"list", &r}, {"comparison", r.Comparison}} {
				if x.r == nil {
					continue
				}
				_ = cw.Write([]string{r.ID, x.g, ds.Lists.From, ds.Lists.To, itoa(x.r.Tokens), itoa(x.r.N24), fp(x.r.Mean24), fp(x.r.Lo24), fp(x.r.Hi24),
					strconv.FormatBool(x.r.TooFew), itoa(x.r.Gone), itoa(x.r.GoneOf)})
				n++
			}
		}
		cw.Flush()
		out["lists.csv"], rows["lists.csv"] = b.Bytes(), n
	}
	if ds.Narratives != nil {
		var b bytes.Buffer
		b.WriteString(header(ds) + "\n")
		cw := csv.NewWriter(&b)
		_ = cw.Write([]string{"narrative", "category_id", "named_on", "stage_named", "stage_on", "stage", "coins", "warning_signs", "signs_hit", "vs_bitcoin_since_named"})
		for _, c := range ds.Narratives.Calls {
			_ = cw.Write([]string{c.Name, c.Category, c.NamedOn, c.StageNamed, ds.Narratives.Day, c.Stage, itoa(c.Coins), itoa(c.Signs), itoa(c.SignsHit), fp(c.VsBitcoin)})
		}
		cw.Flush()
		out["narratives.csv"], rows["narratives.csv"] = b.Bytes(), len(ds.Narratives.Calls)
	}
}
