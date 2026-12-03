package editions_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/mide-clp/half-life/core/internal/editions"
	"github.com/mide-clp/half-life/core/internal/model"
	"github.com/mide-clp/half-life/core/internal/note"
	"github.com/mide-clp/half-life/core/internal/replay"
	"github.com/mide-clp/half-life/core/internal/testdb"
)

// TestEveryNoteNumberHasAFigure is F12 check 4 (review finding 15): a
// number in an edition's note that no frozen figure prints fails. Small
// whole numbers (ages, days of the month) and the floors are words of the
// definitions, not figures.
func TestEveryNoteNumberHasAFigure(t *testing.T) {
	ctx := context.Background()
	db := testdb.Open(t)
	set, err := replay.Find("../../../fixtures")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := replay.Ensure(ctx, db, set); err != nil {
		t.Fatal(err)
	}
	asOf := editions.AsOfFor(editions.WeekFor(set.Manifest.AsOf))
	if asOf.After(set.Manifest.AsOf) {
		asOf = asOf.AddDate(0, 0, -7)
	}
	d, err := model.Load(ctx, db, asOf)
	if err != nil {
		t.Fatal(err)
	}
	mc, err := model.LoadContext(ctx, db, asOf)
	if err != nil {
		t.Fatal(err)
	}
	ds, _ := editions.Build(1, d, mc, set.Manifest.Kind)
	if len(ds.Note) == 0 {
		t.Fatal("the edition has no note")
	}
	printed := map[string]bool{"$1,000": true, "$5,000": true, "$25,000": true, "90%": true}
	for _, f := range ds.Figures {
		for _, v := range []*float64{f.Value, f.Lo, f.Hi} {
			if v != nil {
				printed[note.Pct(*v)] = true
			}
		}
		if f.N != nil {
			printed[note.Thousands(int64(*f.N))] = true
		}
	}
	printed[note.Thousands(int64(ds.Launches))] = true
	num := regexp.MustCompile(`\$?\d[\d,.]*%?`)
	for _, line := range ds.Note {
		for _, tok := range num.FindAllString(line, -1) {
			tok = strings.TrimRight(tok, ".,")
			if n, err := strconv.Atoi(tok); err == nil && n <= 31 {
				continue
			}
			if !printed[tok] {
				t.Errorf("%q in the note %q has no figure behind it", tok, line)
			}
		}
	}
}

// TestSourcesFile: sources.txt hashes to the dataset's list_sha256, and
// launches.csv.gz names each launch's mint and pool (review finding 15).
func TestSourcesFile(t *testing.T) {
	ctx := context.Background()
	db := testdb.Open(t)
	set, err := replay.Find("../../../fixtures")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := replay.Ensure(ctx, db, set); err != nil {
		t.Fatal(err)
	}
	asOf := editions.AsOfFor(editions.WeekFor(set.Manifest.AsOf))
	if asOf.After(set.Manifest.AsOf) {
		asOf = asOf.AddDate(0, 0, -7)
	}
	d, _ := model.Load(ctx, db, asOf)
	mc, _ := model.LoadContext(ctx, db, asOf)
	ds, r := editions.Build(1, d, mc, set.Manifest.Kind)
	files, m, err := editions.Files(ds, r)
	if err != nil {
		t.Fatal(err)
	}
	if err := editions.Verify(files, m); err != nil {
		t.Fatal(err)
	}
	if editions.Sum(files["sources.txt"]) != ds.Sources.ListSHA256 || ds.Sources.Answers == 0 {
		t.Errorf("sources.txt does not hash to list_sha256 (%d answers)", ds.Sources.Answers)
	}
	zr, err := gzip.NewReader(bytes.NewReader(files["launches.csv.gz"]))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(zr)
	lines := strings.Split(string(raw), "\n")
	if !strings.HasPrefix(lines[1], "launch_id,launchpad,base_mint,first_pool,") || !strings.Contains(lines[1], "reserve_usd_7d") {
		t.Errorf("launches.csv head: %s", lines[1])
	}
	if f := strings.Split(lines[2], ","); len(f) < 4 || f[2] == "" || f[3] == "" {
		t.Errorf("first launch row has no mint or pool: %s", lines[2])
	}
}
