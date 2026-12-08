// Package testdb gives a test its own migrated database on the test
// Postgres named by RECKONER_TEST_DATABASE_URL (make test-db starts one on
// 127.0.0.1:5542). Tests that need it skip when the variable is unset.
package testdb

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/reckoner/core/internal/store"
)

// Env names the admin connection string.
const Env = "RECKONER_TEST_DATABASE_URL"

// Open makes a fresh database, migrates it and drops it when the test ends.
func Open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	admin := os.Getenv(Env)
	if admin == "" {
		admin = os.Getenv("HALFLIFE_TEST_DATABASE_URL") // the setting's first name
	}
	if admin == "" {
		t.Skipf("%s is not set; run make test-db", Env)
	}
	ctx := context.Background()
	name := fmt.Sprintf("hl_t_%d", time.Now().UnixNano())
	ac, err := pgx.Connect(ctx, admin)
	if err != nil {
		t.Fatalf("connect to the test server: %v", err)
	}
	if _, err := ac.Exec(ctx, "create database "+name); err != nil {
		ac.Close(ctx)
		t.Fatalf("create database: %v", err)
	}
	u, err := url.Parse(admin)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	db, err := store.Open(ctx, u.String())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() {
		db.Close()
		_, _ = ac.Exec(ctx, "drop database if exists "+name+" with (force)")
		ac.Close(ctx)
	})
	return db
}
