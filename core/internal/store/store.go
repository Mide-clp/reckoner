// Package store opens the database, applies Half-Life's migrations and
// moves whole tables in and out as JSON (the recording format).
package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	pdb "github.com/mide-clp/longtail-platform/go/db"

	"github.com/mide-clp/half-life/core/migrations"
)

// Open connects to dsn (or DATABASE_URL when empty) and migrates.
func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	if dsn == "" {
		dsn = pdb.DSN()
	}
	pool, err := pdb.ConnectTo(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	if _, err := pdb.MigrateWith(ctx, pool, pdb.Options{}, pdb.Folder{FS: migrations.FS, Dir: "."}); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return pool, nil
}
