package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/mide-clp/half-life/core/internal/dayedition"
	"github.com/mide-clp/half-life/core/internal/store"
)

// runEdition prints one day's edition as it would be sealed, without
// writing or sending anything.
func runEdition(ctx context.Context, cfg Config, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: half-life edition DAY (YYYY-MM-DD)")
	}
	day, err := time.Parse("2006-01-02", args[0])
	if err != nil {
		return fmt.Errorf("the day is YYYY-MM-DD")
	}
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	b, _, err := dayedition.Lines(ctx, db, day)
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(b)
	return err
}
