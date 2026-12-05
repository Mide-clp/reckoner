package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mide-clp/half-life/core/internal/editions"
	"github.com/mide-clp/half-life/core/internal/store"
)

// runFreezeRange freezes a range edition (Lists and Narratives for the days
// FROM to TO), as of now. It sends no memo: anchor it with `anchor ID`.
func runFreezeRange(ctx context.Context, cfg Config, args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: half-life freeze FROM TO (YYYY-MM-DD, both days included)")
	}
	from, err1 := time.Parse("2006-01-02", args[0])
	to, err2 := time.Parse("2006-01-02", args[1])
	if err1 != nil || err2 != nil {
		return fmt.Errorf("dates are YYYY-MM-DD")
	}
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	id, err := editions.FreezeRange(ctx, db, from, to, time.Now(), cfg.EditionsDir)
	if errors.Is(err, editions.ErrExists) {
		fmt.Printf("edition %d already covers %s; it is not rebuilt\n", id, args[0])
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Printf("froze edition %d: %s\n", id, editions.RangeLabel(from, to))
	return nil
}
