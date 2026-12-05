// Package tableset moves whole tables into a test database from gzipped
// JSON files, for the made-up set tests build (synthset). Only tests use it.
package tableset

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
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Tables are the tables a test set holds, in load order (parents before
// children).
var Tables = []Table{
	{Name: "launchpads", Order: "id"},
	{Name: "sectors", Order: "id"},
	{Name: "responses", Order: "hash"},
	{Name: "read_slots", Order: "launchpad_id, slot_start, source"},
	{Name: "launches", Order: "id"},
	{Name: "launch_pools", Order: "launch_id, pool_address"},
	{Name: "observations", Order: "launch_id, age"},
	{Name: "pool_daily", Order: "pool_address, day"},
	{Name: "sol_price_daily", Order: "day"},
	{Name: "birth_checks", Order: "launch_id, check_id"},
	{Name: "launch_sectors", Order: "launch_id, sector_id"},
	{Name: "early_buys", Order: "launch_id, tx_signature"},
	{Name: "liquidity_events", Order: "pool_address, tx_signature, kind"},
	{Name: "category_snapshots", Order: "day, category_id"},
	{Name: "market_mood", Order: "day"},
	{Name: "event_reads", Order: "pool_address, read_at"},
	// Lists (A1 to A4): the lists as read, without CoinGecko's raw answer
	{Name: "list_snapshots", Order: "id", Drop: []string{"body"}},
	{Name: "list_members", Order: "snapshot_id, side, rank"},
	{Name: "list_appearances", Order: "id"},
	{Name: "followups", Order: "appearance_id, horizon"},
	{Name: "controls", Order: "appearance_id"},
	{Name: "control_followups", Order: "appearance_id, horizon"},
	{Name: "coin_platform_reads", Order: "day"},
	// only the coins that were on a list: the whole Solana map is 14,000 rows a day
	{Name: "coin_platforms", Order: "day, coin_id", Where: "coin_id in (select member from list_appearances where kind = 'coin')"},
	// the publisher's address and its signatures stay out: no address of ours ships in a set
	{Name: "day_records", Order: "kind, day", Drop: []string{"publisher", "memo_signature"}},
	// Narratives (A6 to A9)
	{Name: "narrative_runs", Order: "day"},
	{Name: "narrative_measures", Order: "day, category_id"},
	{Name: "narrative_calls", Order: "id"},
	{Name: "narrative_call_members", Order: "call_id, rank"},
	{Name: "narrative_call_conditions", Order: "call_id, key"},
	{Name: "narrative_checks", Order: "call_id, day, key"},
	{Name: "narrative_stages", Order: "call_id, day"},
	// the members' names on the days narratives were named
	{Name: "category_members", Order: "day, category_id, rank", Where: "(day, category_id) in (select day, category_id from narrative_calls)"},
	// prices of the named narratives' coins and Bitcoin, from 100 days before the
	// first naming (the looking-back line needs 90): the whole history is 1.2 million rows
	{Name: "coin_days", Order: "coin_id, day", Where: "(coin_id = 'bitcoin' or coin_id in (select coin_id from narrative_call_members)) and day >= (select coalesce(min(day), current_date) - 100 from narrative_calls)"},
	{Name: "onchain_categories", Order: "day, category_id"},
	{Name: "onchain_category_pools", Order: "day, category_id, pool"},
}

// optional tables load empty when a set has no file for them.
var optional = map[string]bool{"event_reads": true,
	"list_snapshots": true, "list_members": true, "list_appearances": true, "followups": true, "controls": true, "control_followups": true,
	"coin_platform_reads": true, "coin_platforms": true, "day_records": true, "narrative_runs": true, "narrative_measures": true,
	"narrative_calls": true, "narrative_call_members": true, "narrative_call_conditions": true, "narrative_checks": true,
	"narrative_stages": true, "category_members": true, "coin_days": true, "onchain_categories": true, "onchain_category_pools": true}

// Table names a table and the columns its rows are ordered by.
type Table struct {
	Name  string
	Order string
	// Where keeps only some rows; Drop leaves columns out (they load empty)
	Where string
	Drop  []string
}

// Manifest is a test set's set.json.
type Manifest struct {
	Kind  string            `json:"kind"`
	AsOf  time.Time         `json:"as_of"`
	Note  string            `json:"note"`
	Files map[string]string `json:"files"` // file name -> sha256
	Rows  map[string]int    `json:"rows"`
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

const truncateAll = `truncate editions, edition_files, life_tables, funnels, figures, buyers, deaths, testdb_set,
		launchpads, sectors, responses, read_slots, launches, launch_pools, observations, pool_daily, sol_price_daily,
		birth_checks, launch_sectors, early_buys, liquidity_events, category_snapshots, market_mood, event_reads,
		list_snapshots, list_members, list_appearances, followups, controls, control_followups, coin_platform_reads, coin_platforms,
		day_records, narrative_runs, narrative_measures, narrative_calls, narrative_call_members, narrative_call_conditions,
		narrative_checks, narrative_stages, category_members, coin_days, onchain_categories, onchain_category_pools restart identity cascade`

// Load empties the set's tables and the published ones, then loads the
// set in dir. It notes which set the test database holds.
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
	if _, err := tx.Exec(ctx, `create table if not exists testdb_set (id boolean primary key default true check (id), kind text not null, set_hash text not null)`); err != nil {
		return m, err
	}
	if _, err := tx.Exec(ctx, truncateAll); err != nil {
		return m, fmt.Errorf("truncate: %w", err)
	}
	for _, t := range Tables {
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
	if _, err := tx.Exec(ctx, `insert into testdb_set (id, kind, set_hash) values (true, $1, $2)`,
		m.Kind, m.SetHash()); err != nil {
		return m, err
	}
	return m, tx.Commit(ctx)
}

// LoadedSet answers which set the database holds, if any.
func LoadedSet(ctx context.Context, db *pgxpool.Pool) (kind, hash string, ok bool) {
	err := db.QueryRow(ctx, `select kind, set_hash from testdb_set`).Scan(&kind, &hash)
	if err == pgx.ErrNoRows || err != nil {
		return "", "", false
	}
	return kind, hash, true
}
