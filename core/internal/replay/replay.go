// Package replay decides the mode and, with no CoinGecko key, loads the
// recording set into the database. Replay sends no request to CoinGecko:
// the sampler, reader and backfill do not run, and the tables are counted
// once from the recording, as of the time it was made.
package replay

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/half-life/core/internal/store"
)

// Set is the recording set in use.
type Set struct {
	Dir      string
	Manifest store.Manifest
}

// Find picks the recording set: fixtures/recorded when it holds one,
// otherwise fixtures/synthetic.
func Find(fixtures string) (Set, error) {
	for _, d := range []string{"recorded", "synthetic"} {
		dir := filepath.Join(fixtures, d)
		if _, err := os.Stat(filepath.Join(dir, "set.json")); err == nil {
			m, err := store.ReadManifest(dir)
			if err != nil {
				return Set{}, fmt.Errorf("%s: %w", dir, err)
			}
			return Set{Dir: dir, Manifest: m}, nil
		}
	}
	return Set{}, fmt.Errorf("no recording set under %s (looked in recorded/ and synthetic/)", fixtures)
}

// Ensure loads the set unless the database already holds it.
func Ensure(ctx context.Context, db *pgxpool.Pool, s Set) (loaded bool, err error) {
	_, hash, ok := store.LoadedSet(ctx, db)
	if ok && hash == s.Manifest.SetHash() {
		return false, nil
	}
	if _, err := store.Load(ctx, db, s.Dir); err != nil {
		return false, err
	}
	return true, nil
}
