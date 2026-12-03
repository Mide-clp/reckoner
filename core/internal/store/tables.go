package store

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RecordedTables are the tables a recording set holds, in load order
// (parents before children). They hold what Half-Life read and derived,
// with the fingerprint of every CoinGecko answer; no raw answer body.
var RecordedTables = []Table{
	{"launchpads", "id"},
	{"sectors", "id"},
	{"responses", "hash"},
	{"sample_slots", "launchpad_id, slot_start, source"},
	{"launches", "id"},
	{"launch_pools", "launch_id, pool_address"},
	{"observations", "launch_id, age"},
	{"pool_daily", "pool_address, day"},
	{"sol_price_daily", "day"},
	{"birth_checks", "launch_id, check_id"},
	{"launch_sectors", "launch_id, sector_id"},
	{"early_buys", "launch_id, tx_signature"},
	{"liquidity_events", "pool_address, tx_signature, kind"},
	{"category_snapshots", "day, category_id"},
	{"market_mood", "day"},
	{"event_reads", "pool_address, read_at"},
}

// optional are tables added after recordings were first made: a set
// without the file loads with the table empty.
var optional = map[string]bool{"event_reads": true}

// Table names a table and the columns its rows are ordered by.
type Table struct {
	Name  string
	Order string
}

// Manifest is a recording set's set.json.
type Manifest struct {
	Kind       string            `json:"kind"` // synthetic or recorded
	RecordedOn string            `json:"recorded_on"`
	AsOf       time.Time         `json:"as_of"`
	Note       string            `json:"note"`
	Files      map[string]string `json:"files"` // file name -> sha256
	Rows       map[string]int    `json:"rows"`
}

// SetHash is one fingerprint over the files' fingerprints.
func (m Manifest) SetHash() string {
	names := make([]string, 0, len(m.Files))
	for k := range m.Files {
		names = append(names, k)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, k := range names {
		fmt.Fprintf(h, "%s=%s\n", k, m.Files[k])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ReadManifest reads dir/set.json.
func ReadManifest(dir string) (Manifest, error) {
	var m Manifest
	b, err := os.ReadFile(filepath.Join(dir, "set.json"))
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(b, &m)
}

// WriteRows writes rows (a JSON array) gzipped to dir/<name>.json.gz with
// a fixed gzip header, so the same rows give the same bytes.
func WriteRows(dir, name string, rows []byte) (string, error) {
	path := filepath.Join(dir, name+".json.gz")
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	zw, _ := gzip.NewWriterLevel(io.MultiWriter(f, h), gzip.BestCompression)
	zw.ModTime = time.Time{}
	if _, err := zw.Write(rows); err != nil {
		return "", err
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ReadRows reads dir/<name>.json.gz.
func ReadRows(dir, name string) ([]byte, error) {
	f, err := os.Open(filepath.Join(dir, name+".json.gz"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(zr)
}

// WalletColumns are the columns that hold a wallet address or a
// transaction that names one. A recording replaces each with a salted
// pseudonym: the same value reads the same within one set, so the buyer
// tables still count, but no address ships.
var WalletColumns = map[string][]string{"early_buys": {"wallet", "tx_signature"}}

// Dump writes every recorded table from the database to dir, with set.json.
// salt keys the wallet pseudonyms; pass a fresh random value per set.
func Dump(ctx context.Context, db *pgxpool.Pool, dir string, m Manifest, salt string) (Manifest, error) {
	if salt == "" {
		return m, fmt.Errorf("dump: a salt for the wallet pseudonyms is required")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return m, err
	}
	m.Files, m.Rows = map[string]string{}, map[string]int{}
	for _, t := range RecordedTables {
		var rows []byte
		var n int
		row := "to_jsonb(x)"
		for _, col := range WalletColumns[t.Name] {
			row += fmt.Sprintf(` || jsonb_build_object('%s', 'masked-' || left(encode(sha256(convert_to($1 || x.%s, 'UTF8')), 'hex'), 16))`, col, col)
		}
		q := fmt.Sprintf(`select coalesce(jsonb_agg(%s order by %s), '[]'::jsonb)::text, count(*) from %s x`, row, t.Order, t.Name)
		var s string
		var args []any
		if strings.Contains(q, "$1") {
			args = append(args, salt)
		}
		if err := db.QueryRow(ctx, q, args...).Scan(&s, &n); err != nil {
			return m, fmt.Errorf("dump %s: %w", t.Name, err)
		}
		rows = []byte(s)
		sum, err := WriteRows(dir, t.Name, rows)
		if err != nil {
			return m, err
		}
		m.Files[t.Name+".json.gz"], m.Rows[t.Name] = sum, n
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	return m, os.WriteFile(filepath.Join(dir, "set.json"), append(b, '\n'), 0o644)
}

const truncateAll = `truncate editions, edition_files, life_tables, funnels, figures, buyers, deaths, recording,
		launchpads, sectors, responses, sample_slots, launches, launch_pools, observations, pool_daily, sol_price_daily,
		birth_checks, launch_sectors, early_buys, liquidity_events, category_snapshots, market_mood, event_reads restart identity cascade`

// ClearRecording empties a database that holds a loaded recording, so live
// collection starts clean when a key appears. A database with no recording
// loaded (live data) is never touched: it answers false.
func ClearRecording(ctx context.Context, db *pgxpool.Pool) (bool, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var loaded int
	if err := tx.QueryRow(ctx, `select count(*) from recording`).Scan(&loaded); err != nil {
		return false, err
	}
	if loaded == 0 {
		return false, nil
	}
	if _, err := tx.Exec(ctx, truncateAll); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// Load empties the recorded tables and the published ones, then loads the
// set in dir. It records which set the database holds.
func Load(ctx context.Context, db *pgxpool.Pool, dir string) (Manifest, error) {
	m, err := ReadManifest(dir)
	if err != nil {
		return m, err
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return m, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, truncateAll); err != nil {
		return m, fmt.Errorf("truncate: %w", err)
	}
	for _, t := range RecordedTables {
		rows, err := ReadRows(dir, t.Name)
		if err != nil && optional[t.Name] && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return m, fmt.Errorf("read %s: %w", t.Name, err)
		}
		q := fmt.Sprintf(`insert into %s select * from jsonb_populate_recordset(null::%s, $1::jsonb)`, t.Name, t.Name)
		if _, err := tx.Exec(ctx, q, string(rows)); err != nil {
			return m, fmt.Errorf("load %s: %w", t.Name, err)
		}
	}
	if _, err := tx.Exec(ctx, `select setval(pg_get_serial_sequence('launches', 'id'), greatest((select max(id) from launches), 1))`); err != nil {
		return m, err
	}
	if _, err := tx.Exec(ctx, `insert into recording (id, kind, recorded_on, set_hash) values (true, $1, $2, $3)`,
		m.Kind, m.RecordedOn, m.SetHash()); err != nil {
		return m, err
	}
	return m, tx.Commit(ctx)
}

// LoadedSet answers which set the database holds, if any.
func LoadedSet(ctx context.Context, db *pgxpool.Pool) (kind, hash string, ok bool) {
	err := db.QueryRow(ctx, `select kind, set_hash from recording`).Scan(&kind, &hash)
	if err == pgx.ErrNoRows || err != nil {
		return "", "", false
	}
	return kind, hash, true
}
