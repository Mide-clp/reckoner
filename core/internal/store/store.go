// Package store opens the database and applies Half-Life's migrations.
package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	pdb "github.com/mide-clp/longtail-platform/go/db"

	"github.com/mide-clp/half-life/core/migrations"
)

// Open connects to dsn (or DATABASE_URL when empty), waiting up to
// DATABASE_WAIT (default 2m) for the database in either mode, and migrates.
func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	if dsn == "" {
		dsn = pdb.DSN()
	}
	pool, err := pdb.Start(ctx, dsn, pdb.Options{}, pdb.Folder{FS: migrations.FS, Dir: "."})
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	return pool, nil
}
