package publish

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Save replaces the published tables with r, in one transaction.
func Save(ctx context.Context, db *pgxpool.Pool, r *Result) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `truncate life_tables, funnels, figures, deaths, buyers restart identity`); err != nil {
		return err
	}
	tableIDs := map[string]int64{}
	for k, t := range r.Tables {
		rows, _ := json.Marshal(t.Rows)
		parts := strings.SplitN(k, "|", 3)
		fk := parts[0] + "|" + parts[2]
		var runners *int
		if rs, ok := r.Runners[fk]; ok && parts[1] == "liquid_5k" {
			v := rs.K
			runners = &v
		}
		var share *float64
		if p, ok := r.Pad(t.Launchpad); ok {
			share = p.SampledShare
		} else if t.Launchpad == All {
			share = r.SampledShare
		}
		var id int64
		if err := tx.QueryRow(ctx, `insert into life_tables (launchpad_id, cohort_from, cohort_to, definition, split, rows, half_life_hours, n, runners, sampled_share, computed_at, input_hash)
			values ($1, $2, $3, $4, null, $5, $6, $7, $8, $9, $10, $11) returning id`,
			t.Launchpad, t.From, t.To, t.Definition, rows, t.HalfLifeHours, t.N, runners, share, r.AsOf, t.InputHash).Scan(&id); err != nil {
			return err
		}
		tableIDs[k] = id
	}
	for k, f := range r.Funnels {
		parts := strings.SplitN(k, "|", 2)
		var w Week
		for _, x := range r.Weeks {
			if x.Key() == parts[1] {
				w = x
			}
		}
		if _, err := tx.Exec(ctx, `insert into funnels (launchpad_id, cohort_from, cohort_to, launched, graduated, liquid_7d, listed, computed_at)
			values ($1, $2, $3, $4, $5, $6, $7, $8)`, parts[0], w.From, w.End(), f.Launched, f.Graduated, f.Liquid7d, f.Listed, r.AsOf); err != nil {
			return err
		}
	}
	var frows [][]any
	for _, f := range r.Figures {
		detail, _ := json.Marshal(map[string]any{"title": f.Title, "definition": f.Definition, "counts": f.Counts, "scope": f.Scope})
		var tid *int64
		if f.Scope.Split == "" && f.Scope.Definition != "" {
			if id, ok := tableIDs[TableKey(f.Scope.Launchpad, f.Scope.Definition, f.Scope.From.Format("2006-01-02"))]; ok {
				tid = &id
			}
		}
		hashes := f.Hashes
		if hashes == nil {
			hashes = []string{}
		}
		frows = append(frows, []any{f.ID, f.Value, f.Lo, f.Hi, f.Unit, f.N, f.Reason, f.Sentence, f.Source, f.AsOf, tid, hashes, detail})
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"figures"},
		[]string{"id", "value", "lo", "hi", "unit", "n", "reason", "sentence", "source", "as_of", "table_id", "resp_hashes", "detail"},
		pgx.CopyFromRows(frows)); err != nil {
		return err
	}
	var drows [][]any
	for _, d := range r.Deaths {
		var tx *string
		if d.Tx != "" {
			t := d.Tx
			tx = &t
		}
		drows = append(drows, []any{d.Launch, d.Floor, d.Age, d.Cause, tx, r.AsOf})
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"deaths"}, []string{"launch_id", "floor", "age", "cause", "tx_signature", "decided_at"}, pgx.CopyFromRows(drows)); err != nil {
		return err
	}
	for _, b := range r.Buyers {
		if _, err := tx.Exec(ctx, `insert into buyers (wallet, early_buys, alive_7d, share, lo, hi, launchpads, last_seen, computed_at)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, b.Wallet, b.EarlyBuys, b.Alive7d, b.Share, b.Lo, b.Hi, b.Launchpads, b.LastSeen, r.AsOf); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
