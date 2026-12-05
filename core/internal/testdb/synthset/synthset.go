// Package synthset gives tests a made-up data set: synth's fixed-seed
// launches, readings and answers, written once per test process to a
// temporary folder and loaded into a test database. Only tests import it;
// the app has no sample mode.
package synthset

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/half-life/core/internal/testdb/synth"
	"github.com/mide-clp/half-life/core/internal/testdb/tableset"
)

// Set is the generated set: its folder and manifest.
type Set struct {
	Dir      string
	Manifest tableset.Manifest
}

var (
	once sync.Once
	set  Set
	err  error
)

// Find writes the set once per process and returns it.
func Find() (Set, error) {
	once.Do(func() {
		dir, e := os.MkdirTemp("", "synthset-")
		if e != nil {
			err = e
			return
		}
		files, m := synth.Make(synth.Default)
		m.Files = map[string]string{}
		for name, rows := range files {
			sum, e := tableset.WriteRows(dir, name, rows)
			if e != nil {
				err = e
				return
			}
			m.Files[name+".json.gz"] = sum
		}
		b, _ := json.MarshalIndent(m, "", "  ")
		if e := os.WriteFile(filepath.Join(dir, "set.json"), append(b, '\n'), 0o644); e != nil {
			err = e
			return
		}
		set = Set{Dir: dir, Manifest: m}
	})
	return set, err
}

// Ensure loads the set unless the test database already holds it.
func Ensure(ctx context.Context, db *pgxpool.Pool, s Set) (loaded bool, err error) {
	if _, hash, ok := tableset.LoadedSet(ctx, db); ok && hash == s.Manifest.SetHash() {
		return false, nil
	}
	if _, err := tableset.Load(ctx, db, s.Dir); err != nil {
		return false, err
	}
	return true, nil
}
