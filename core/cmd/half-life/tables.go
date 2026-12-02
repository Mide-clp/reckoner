package main

import (
	"context"
	"fmt"

	"github.com/mide-clp/half-life/core/internal/lifetable"
	"github.com/mide-clp/half-life/core/internal/model"
	"github.com/mide-clp/half-life/core/internal/note"
	"github.com/mide-clp/half-life/core/internal/publish"
	"github.com/mide-clp/half-life/core/internal/replay"
	"github.com/mide-clp/half-life/core/internal/store"
)

// runTables loads the recording set (replay), publishes, and prints a summary.
func runTables(ctx context.Context, cfg Config) error {
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	set, err := replay.Find(cfg.Fixtures)
	if err != nil {
		return err
	}
	if _, err := replay.Ensure(ctx, db, set); err != nil {
		return err
	}
	d, err := model.Load(ctx, db, set.Manifest.AsOf)
	if err != nil {
		return err
	}
	r := publish.Compute(d, set.Manifest.Kind)
	if err := publish.Save(ctx, db, r); err != nil {
		return err
	}
	fmt.Printf("as of %s, cohort %s, %d figures\n", r.AsOf, r.Cohort.Label(), len(r.Figures))
	fmt.Println(r.SentenceFor(publish.All, "liquid_5k").Text)
	for _, p := range append([]publish.PadInfo{{}}, r.Pads...) {
		id := p.ID
		if id == "" {
			id = publish.All
		}
		t := r.Tables[publish.TableKey(id, "liquid_5k", r.Cohort.Key())]
		line := fmt.Sprintf("%-18s n=%5d hl=%-8s", id, t.N, t.HalfLife)
		for _, row := range t.Rows {
			v := "  -  "
			if row.Survival != nil {
				v = note.Pct(*row.Survival)
			}
			line += fmt.Sprintf(" %s:%s(%d/%d)", row.Age, v, row.Alive, row.AtRisk)
		}
		fmt.Println(line)
		fmt.Printf("   runners %+v  funnel %+v  share %v\n", fmtShare(r.Runners[id+"|"+r.Cohort.Key()]), r.Funnels[id+"|"+r.Cohort.Key()], p.SampledShare)
	}
	for _, c := range r.Causes["all|liquid_5k"] {
		fmt.Printf("cause %s %d %s\n", c.Cause, c.Count, fmtShare(c.Share))
	}
	for _, c := range r.Checks[publish.All] {
		fmt.Printf("check %s:", c.CheckID)
		for _, row := range c.Rows {
			fmt.Printf(" %s %d %s;", row.Outcome, row.N, fmtShare(row.Survival7d))
		}
		fmt.Println()
	}
	for _, s := range r.Sectors {
		fmt.Printf("sector %s %d %s\n", s.ID, s.Launches, fmtShare(s.Survival7d))
	}
	fmt.Printf("buyers %d base %v; sampled share %v\n", len(r.Buyers), r.BaseShare, r.SampledShare)
	return nil
}

func fmtShare(s lifetable.Share) string {
	if s.Value == nil {
		return fmt.Sprintf("n/a (n=%d)", s.N)
	}
	return fmt.Sprintf("%s [%s] n=%d", note.Pct(*s.Value), note.Range(*s.Lo, *s.Hi), s.N)
}
