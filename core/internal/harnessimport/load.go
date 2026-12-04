// Package harnessimport loads the research harness's exported CSV files
// into schema harness_import, one table per file, and records each file's
// SHA-256 in imports. Nothing here connects to the harness: the files were
// written by scripts/harness-export.sh, read-only.
package harnessimport

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Label is the words every harness figure carries (PLAN-v3, rule 7).
const Label = "made before 1 December 2026 by the research system this app is built on"

// Result is what loading one file did.
type Result struct {
	File    string
	Table   string
	Rows    int
	Private bool
	Skipped bool // the same file (by SHA-256) was loaded before
}

var ident = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// Load reads every *.csv in dir (and dir/private, marked private) into
// harness_import.<name>. A file already loaded with the same SHA-256 is
// skipped; a changed file replaces its table.
func Load(ctx context.Context, db *pgxpool.Pool, dir string) ([]Result, error) {
	var files []string
	for _, pat := range []string{"*.csv", "private/*.csv"} {
		m, err := filepath.Glob(filepath.Join(dir, pat))
		if err != nil {
			return nil, err
		}
		files = append(files, m...)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no CSV files in %s", dir)
	}
	sort.Strings(files)
	// a file no longer in the export takes its table with it
	present := map[string]bool{}
	for _, f := range files {
		rel, _ := filepath.Rel(dir, f)
		present[rel] = true
	}
	old, err := db.Query(ctx, `select file, tbl from imports`)
	if err != nil {
		return nil, err
	}
	var gone [][2]string
	for old.Next() {
		var f, tbl string
		if old.Scan(&f, &tbl) == nil && !present[f] {
			gone = append(gone, [2]string{f, tbl})
		}
	}
	old.Close()
	for _, g := range gone {
		if !strings.HasPrefix(g[1], "harness_import.") || !ident.MatchString(strings.TrimPrefix(g[1], "harness_import.")) {
			continue
		}
		if _, err := db.Exec(ctx, `drop table if exists `+g[1]); err != nil {
			return nil, err
		}
		if _, err := db.Exec(ctx, `delete from imports where file = $1`, g[0]); err != nil {
			return nil, err
		}
	}
	var out []Result
	for _, f := range files {
		r, err := loadFile(ctx, db, dir, f)
		if err != nil {
			return out, fmt.Errorf("%s: %w", filepath.Base(f), err)
		}
		out = append(out, r)
	}
	return out, nil
}

func loadFile(ctx context.Context, db *pgxpool.Pool, dir, path string) (Result, error) {
	rel, _ := filepath.Rel(dir, path)
	private := strings.HasPrefix(rel, "private"+string(filepath.Separator))
	name := strings.TrimSuffix(filepath.Base(path), ".csv")
	if !ident.MatchString(name) {
		return Result{}, fmt.Errorf("file name %q is not a table name", name)
	}
	res := Result{File: rel, Table: "harness_import." + name, Private: private}
	b, err := os.ReadFile(path)
	if err != nil {
		return res, err
	}
	sum := sha256.Sum256(b)
	sha := hex.EncodeToString(sum[:])
	var had string
	err = db.QueryRow(ctx, `select sha256 from imports where file = $1`, rel).Scan(&had)
	if err == nil && had == sha {
		res.Skipped = true
		_ = db.QueryRow(ctx, `select rows from imports where file = $1`, rel).Scan(&res.Rows)
		return res, nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return res, err
	}
	rd := csv.NewReader(strings.NewReader(string(b)))
	rd.FieldsPerRecord = -1
	head, err := rd.Read()
	if err != nil {
		return res, fmt.Errorf("header: %w", err)
	}
	cols := make([]string, len(head))
	for i, h := range head {
		if !ident.MatchString(h) {
			return res, fmt.Errorf("column %q is not a column name", h)
		}
		cols[i] = h
	}
	var rows [][]any
	for {
		rec, err := rd.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return res, err
		}
		if len(rec) != len(cols) {
			return res, fmt.Errorf("row %d has %d fields, want %d", len(rows)+2, len(rec), len(cols))
		}
		row := make([]any, len(rec))
		for i, v := range rec {
			row[i] = v
		}
		rows = append(rows, row)
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer tx.Rollback(ctx)
	defs := make([]string, len(cols))
	for i, c := range cols {
		defs[i] = c + " text"
	}
	if _, err := tx.Exec(ctx, `drop table if exists harness_import.`+name); err != nil {
		return res, err
	}
	if _, err := tx.Exec(ctx, `create table harness_import.`+name+` (`+strings.Join(defs, ", ")+`)`); err != nil {
		return res, err
	}
	if _, err := tx.Exec(ctx, `comment on table harness_import.`+name+` is '`+strings.ReplaceAll(Label, "'", "''")+`'`); err != nil {
		return res, err
	}
	n, err := tx.CopyFrom(ctx, pgx.Identifier{"harness_import", name}, cols, pgx.CopyFromRows(rows))
	if err != nil {
		return res, err
	}
	if _, err := tx.Exec(ctx, `insert into imports (file, sha256, rows, tbl, private, label) values ($1, $2, $3, $4, $5, $6)
		on conflict (file) do update set sha256 = excluded.sha256, rows = excluded.rows, tbl = excluded.tbl, private = excluded.private,
			label = excluded.label, imported_at = now()`, rel, sha, n, res.Table, private, Label); err != nil {
		return res, err
	}
	res.Rows = int(n)
	return res, tx.Commit(ctx)
}
