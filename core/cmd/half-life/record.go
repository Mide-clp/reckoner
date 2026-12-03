package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/half-life/core/internal/store"
)

// runRecord writes what live mode collected as a recording set in dir,
// then refuses the set if any file holds a configured secret.
func runRecord(ctx context.Context, cfg Config, dir string) error {
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	return record(ctx, db, cfg, dir)
}

// record writes a recording set of the live data in db to dir.
func record(ctx context.Context, db *pgxpool.Pool, cfg Config, dir string) error {
	var n int
	if err := db.QueryRow(ctx, `select count(*) from launches`).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("the database holds no launches; run live mode first")
	}
	var loaded int
	_ = db.QueryRow(ctx, `select count(*) from recording`).Scan(&loaded)
	if loaded > 0 {
		return fmt.Errorf("this database holds a loaded recording, not live data; record from a live database")
	}
	var err error
	salt := make([]byte, 32)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	now := time.Now().UTC()
	m := store.Manifest{Kind: "recorded", RecordedOn: now.Format("2006-01-02"), AsOf: now.Truncate(time.Minute),
		Note: "Recorded from CoinGecko by Half-Life's own loops. Wallet addresses and early-buy transactions are replaced by pseudonyms."}
	if m, err = store.Dump(ctx, db, dir, m, hex.EncodeToString(salt)); err != nil {
		return err
	}
	if err := scanSet(dir, cfg.secrets()); err != nil {
		return err
	}
	log.Printf("recorded set written to %s: %d launches, %d readings, as of %s\n", dir, m.Rows["launches"], m.Rows["observations"], m.AsOf.Format(time.RFC3339))
	return nil
}

// rpcKey is the api-key part of an RPC URL, if any.
func rpcKey(u string) string {
	if i := strings.Index(u, "api-key="); i >= 0 {
		k := u[i+len("api-key="):]
		if j := strings.IndexAny(k, "&#"); j >= 0 {
			k = k[:j]
		}
		return k
	}
	return ""
}

// scanSet fails when any file of the set holds one of the secrets.
func scanSet(dir string, secrets []string) error {
	files, err := filepath.Glob(filepath.Join(dir, "*"))
	if err != nil {
		return err
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		body := raw
		if strings.HasSuffix(f, ".gz") {
			if body, err = store.ReadRows(dir, strings.TrimSuffix(filepath.Base(f), ".json.gz")); err != nil {
				return err
			}
		}
		for _, s := range secrets {
			if len(s) >= 8 && bytes.Contains(body, []byte(s)) {
				_ = os.RemoveAll(dir)
				return fmt.Errorf("%s holds a secret; the set was deleted", filepath.Base(f))
			}
		}
	}
	return nil
}
