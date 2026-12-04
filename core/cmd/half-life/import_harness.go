package main

import (
	"context"
	"fmt"

	"github.com/mide-clp/half-life/core/internal/harnessimport"
	"github.com/mide-clp/half-life/core/internal/store"
)

// runImportHarness loads the harness export (scripts/harness-export.sh) into
// this copy's database. It never connects to the harness.
func runImportHarness(ctx context.Context, cfg Config, dir string) error {
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	rs, err := harnessimport.Load(ctx, db, dir)
	for _, r := range rs {
		state := "loaded"
		if r.Skipped {
			state = "already loaded"
		}
		priv := ""
		if r.Private {
			priv = " (private: not for pages or the repository)"
		}
		fmt.Printf("%-40s %-46s %7d rows, %s%s\n", r.File, r.Table, r.Rows, state, priv)
	}
	return err
}
