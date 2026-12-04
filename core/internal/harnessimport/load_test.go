package harnessimport

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mide-clp/half-life/core/internal/testdb"
)

// Files load into their own tables with the label; the same file loads once;
// a private file is marked; a bad name is refused.
func TestLoad(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "private"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(p, s string) {
		if err := os.WriteFile(filepath.Join(dir, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("themes.csv", "id,slug,evidence\n1,privacy,\"{\"\"a\"\": 1}\"\n2,ai,\n")
	write("private/source_scores_other.csv", "source_id,n\nfeed:ds_boosts,40\n")
	rs, err := Load(ctx, db, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 2 || rs[0].Rows != 1 || !rs[0].Private || rs[1].Rows != 2 || rs[1].Skipped {
		t.Fatalf("results: %+v", rs)
	}
	var slug, ev, label string
	if err := db.QueryRow(ctx, `select slug, evidence from harness_import.themes where id = '1'`).Scan(&slug, &ev); err != nil || slug != "privacy" || ev != `{"a": 1}` {
		t.Fatalf("row: %q %q %v", slug, ev, err)
	}
	if err := db.QueryRow(ctx, `select label from imports where file = 'themes.csv'`).Scan(&label); err != nil || label != Label {
		t.Fatalf("label: %q %v", label, err)
	}
	rs, err = Load(ctx, db, dir)
	if err != nil || !rs[1].Skipped || rs[1].Rows != 2 {
		t.Fatalf("second load: %+v %v", rs, err)
	}
	write("themes.csv", "id,slug,evidence\n1,privacy,\n")
	rs, err = Load(ctx, db, dir)
	if err != nil || rs[1].Skipped || rs[1].Rows != 1 {
		t.Fatalf("changed file: %+v %v", rs, err)
	}
	// a file no longer exported takes its table with it
	if err := os.Remove(filepath.Join(dir, "private", "source_scores_other.csv")); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(ctx, db, dir); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(ctx, `select count(*) from imports where file like 'private/%'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("stale import kept: %d %v", n, err)
	}
	if err := db.QueryRow(ctx, `select count(*) from information_schema.tables where table_schema = 'harness_import' and table_name = 'source_scores_other'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("stale table kept: %d %v", n, err)
	}
	write("bad-name.csv", "a\n1\n")
	if _, err := Load(ctx, db, dir); err == nil {
		t.Error("a file name that is not a table name should be refused")
	}
}
