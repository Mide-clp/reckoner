package editions

import (
	"bytes"
	"compress/gzip"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/half-life/core/internal/app"
	"github.com/mide-clp/half-life/core/internal/lifetable"
	"github.com/mide-clp/half-life/core/internal/note"
	"github.com/mide-clp/half-life/core/internal/publish"
)

// FileInfo is one file in the manifest (the harness archive's FileInfo,
// cut to what a public download needs).
type FileInfo struct {
	Name   string `json:"name"`
	Rows   *int   `json:"rows"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// Manifest is manifest.json: the files with their row counts and
// fingerprints. It holds no CoinGecko answer, only values Half-Life
// derived and the fingerprints of the answers.
type Manifest struct {
	App         string     `json:"app"`
	Edition     int        `json:"edition"`
	WeekOf      string     `json:"week_of"`
	AsOf        time.Time  `json:"as_of"`
	Attribution string     `json:"attribution"`
	Dataset     string     `json:"dataset"`
	Files       []FileInfo `json:"files"`
}

// header is the first line of every CSV file.
func header(ds *Dataset) string {
	return fmt.Sprintf("# %s edition %d, tokens born %s to %s, as of %s. %s.", app.Name, ds.Edition, ds.CohortFrom, ds.CohortTo,
		ds.AsOf.UTC().Format(time.RFC3339), app.Attribution)
}

// Files makes every file of an edition, in name order, and the manifest.
func Files(ds *Dataset, r *publish.Result) (map[string][]byte, Manifest, error) {
	out := map[string][]byte{}
	data, err := ds.Bytes()
	if err != nil {
		return nil, Manifest{}, err
	}
	dname := fmt.Sprintf("edition-%d.json", ds.Edition)
	out[dname] = data
	rows := map[string]int{}

	if r == nil {
		// a range edition: Lists and Narratives only
		return finish(ds, out, rows, dname)
	}
	// life-tables.csv
	var lt bytes.Buffer
	lt.WriteString(header(ds) + "\n")
	cw := csv.NewWriter(&lt)
	_ = cw.Write([]string{"launchpad", "definition", "cohort_from", "cohort_to", "age", "at_risk", "deaths", "deaths_missing", "dead", "revived", "alive", "not_yet", "unread", "survival", "range_lo", "range_hi", "reason"})
	n := 0
	for _, t := range ds.Tables {
		for _, row := range t.Rows {
			_ = cw.Write([]string{t.Launchpad, t.Definition, ds.CohortFrom, ds.CohortTo, row.Age, itoa(row.AtRisk), itoa(row.Deaths), itoa(row.DeathsMissing), itoa(row.Dead), itoa(row.Revived),
				itoa(row.Alive), itoa(row.NotYet), itoa(row.Unread), fl(row.Survival), fl(row.Lo), fl(row.Hi), row.Reason})
			n++
		}
	}
	cw.Flush()
	out["life-tables.csv"], rows["life-tables.csv"] = lt.Bytes(), n

	// launches.csv.gz: one row per launch in the cohort, with its mint and
	// first pool (to look it up on CoinGecko or Solana), its state at each
	// age at the $5,000 floor and the reserve read at each age.
	var lb bytes.Buffer
	lb.WriteString(header(ds) + "\n")
	cw = csv.NewWriter(&lb)
	head := []string{"launch_id", "launchpad", "base_mint", "first_pool", "born_at", "graduated", "listed"}
	for _, a := range lifetable.Ages {
		head = append(head, "state_"+a.Key)
	}
	for _, a := range lifetable.Ages {
		head = append(head, "reserve_usd_"+a.Key)
	}
	_ = cw.Write(head)
	d, _ := lifetable.DefinitionByKey(lifetable.DefaultDefinition)
	var ls []lifetable.Launch
	for _, l := range r.Data.Launches {
		if !l.BornAt.Before(r.Cohort.From) && l.BornAt.Before(r.Cohort.End()) {
			ls = append(ls, l)
		}
	}
	sort.Slice(ls, func(i, j int) bool { return ls[i].ID < ls[j].ID })
	for _, l := range ls {
		rec := []string{strconv.FormatInt(l.ID, 10), l.Launchpad, l.BaseMint, l.FirstPool, l.BornAt.UTC().Format(time.RFC3339),
			strconv.FormatBool(l.GraduatedAt != nil), strconv.FormatBool(l.Listed)}
		for _, st := range lifetable.States(l, d, r.AsOf) {
			rec = append(rec, st.String())
		}
		for _, a := range lifetable.Ages {
			v := ""
			if rd, ok := l.Readings[a.Key]; ok && rd.ReserveUSD != nil && (rd.ObservedAt == nil || !rd.ObservedAt.After(r.AsOf)) {
				v = strconv.FormatFloat(*rd.ReserveUSD, 'f', 2, 64)
			}
			rec = append(rec, v)
		}
		_ = cw.Write(rec)
	}
	cw.Flush()
	var gz bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&gz, gzip.BestCompression)
	zw.ModTime = time.Time{}
	zw.Name = "launches.csv"
	_, _ = zw.Write(lb.Bytes())
	_ = zw.Close()
	out["launches.csv.gz"], rows["launches.csv.gz"] = gz.Bytes(), len(ls)

	return finish(ds, out, rows, dname)
}

// finish adds the sections' files, sources.txt and the manifest.
func finish(ds *Dataset, out map[string][]byte, rows map[string]int, dname string) (map[string][]byte, Manifest, error) {
	sectionFiles(ds, out, rows)

	// sources.txt: the fingerprints of the CoinGecko answers every figure
	// was counted from, one per line; its SHA-256 is sources.list_sha256
	src := []byte(strings.Join(ds.Sources.list, "\n"))
	out["sources.txt"], rows["sources.txt"] = src, len(ds.Sources.list)

	m := Manifest{App: app.Name, Edition: ds.Edition, WeekOf: ds.WeekOf, AsOf: ds.AsOf, Attribution: app.Attribution, Dataset: dname}
	names := make([]string, 0, len(out))
	for k := range out {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		fi := FileInfo{Name: k, Bytes: len(out[k]), SHA256: Sum(out[k])}
		if v, ok := rows[k]; ok {
			v := v
			fi.Rows = &v
		}
		m.Files = append(m.Files, fi)
	}
	mb, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, m, err
	}
	out["manifest.json"] = append(mb, '\n')
	return out, m, nil
}

// Write puts the files in dir/<edition>/.
func Write(dir string, id int, files map[string][]byte) error {
	d := filepath.Join(dir, strconv.Itoa(id))
	if err := os.MkdirAll(d, 0o755); err != nil {
		return err
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(d, name), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// Verify re-counts and re-hashes the files against the manifest (the
// harness archive's verify step).
func Verify(files map[string][]byte, m Manifest) error {
	for _, f := range m.Files {
		b, ok := files[f.Name]
		if !ok {
			return fmt.Errorf("%s: missing", f.Name)
		}
		if Sum(b) != f.SHA256 || len(b) != f.Bytes {
			return fmt.Errorf("%s: fingerprint or size does not match the manifest", f.Name)
		}
		if f.Rows != nil {
			raw := b
			if filepath.Ext(f.Name) == ".gz" {
				zr, err := gzip.NewReader(bytes.NewReader(b))
				if err != nil {
					return err
				}
				var buf bytes.Buffer
				if _, err := buf.ReadFrom(zr); err != nil {
					return err
				}
				raw = buf.Bytes()
			}
			// CSV: lines minus the comment line and the column head;
			// sources.txt: one fingerprint a line, no newline after the last
			n := bytes.Count(raw, []byte("\n")) - 2
			if f.Name == "sources.txt" {
				n = 0
				if len(raw) > 0 {
					n = bytes.Count(raw, []byte("\n")) + 1
				}
			}
			if n != *f.Rows {
				return fmt.Errorf("%s: %d rows, manifest says %d", f.Name, n, *f.Rows)
			}
		}
	}
	return nil
}

func itoa(n int) string { return strconv.Itoa(n) }

func fl(p *float64) string {
	if p == nil {
		return ""
	}
	return strconv.FormatFloat(*p, 'f', 6, 64)
}

// Label is "Week of 23 November 2026".
func Label(weekOf time.Time) string { return "Week of " + note.Date(weekOf) }
