package editions

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/mide-clp/half-life/core/internal/testdb"
)

// The Narratives section of the edition for the week of 30 Nov 2026 stands
// as of Sun 6 Dec, worked by hand:
//   - "AI", named Sat 5 Dec as building with coins a and b. Bitcoin halves
//     from 100 to 50 by 6 Dec; a holds at 10 (2 times Bitcoin's move) and
//     b falls from 20 to 5 (half of it), so its coins are (2 + 0.5)/2 - 1 =
//     +25% against Bitcoin. On 6 Dec two of its three signs are hit and it
//     moves to fading. On 7 Dec it ends with three hit: after the week, so
//     not in the edition.
//   - "Old", named 1 Nov, still in the record, not named this week.
//   - "Late", named 7 Dec: after the week, left out.
func TestNarrativesSection(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	x := func(q string, a ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, a...); err != nil {
			t.Fatal(q, err)
		}
	}
	x(`insert into narrative_calls (id, category_id, name, day, made_at, stage, current, measures) values
		(1, 'ai', 'AI', '2026-12-05', now(), 'building', 'ended', '{}'),
		(2, 'old', 'Old', '2026-11-01', now(), 'emerging', 'emerging', '{}'),
		(3, 'late', 'Late', '2026-12-07', now(), 'emerging', 'emerging', '{}')`)
	x(`insert into narrative_call_members (call_id, rank, coin_id) values (1, 1, 'a'), (1, 2, 'b'), (2, 1, 'c'), (3, 1, 'd')`)
	x(`insert into narrative_call_conditions (call_id, key, op, threshold, at_call) values
		(1, 'k1', '>', 1, 2), (1, 'k2', '>', 1, 2), (1, 'k3', '>', 1, 2), (2, 'k1', '>', 1, 2)`)
	x(`insert into narrative_checks (call_id, day, key, value, read, holds) values
		(1, '2026-12-06', 'k1', 0, true, false), (1, '2026-12-06', 'k2', 2, true, true), (1, '2026-12-06', 'k3', 0, true, false),
		(1, '2026-12-07', 'k1', 0, true, false), (1, '2026-12-07', 'k2', 0, true, false), (1, '2026-12-07', 'k3', 0, true, false)`)
	x(`insert into narrative_stages (call_id, day, from_stage, to_stage, broken) values
		(1, '2026-12-06', 'building', 'fading', 2), (1, '2026-12-07', 'fading', 'ended', 3)`)
	x(`insert into coin_days (coin_id, day, price_usd, source) values
		('bitcoin', '2026-12-05', 100, 'history'), ('bitcoin', '2026-12-06', 50, 'history'), ('bitcoin', '2026-12-07', 10, 'history'),
		('a', '2026-12-05', 10, 'history'), ('a', '2026-12-06', 10, 'history'), ('a', '2026-12-07', 1, 'history'),
		('b', '2026-12-05', 20, 'history'), ('b', '2026-12-06', 5, 'history')`)
	x(`insert into day_records (kind, day, sha256, items, file, made_at) values
		('narratives', '2026-12-05', 'abc', 7, 'narratives-2026-12-05.tsv', now()), ('narratives', '2026-12-07', 'def', 1, 'x', now()),
		('lists', '2026-12-05', 'ghi', 9, 'lists-2026-12-05.tsv', now())`)

	s, err := LoadNarratives(ctx, db, time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if s == nil || s.Day != "2026-12-06" || s.Named != 1 || len(s.Calls) != 2 {
		t.Fatalf("section: %+v", s)
	}
	old, ai := s.Calls[0], s.Calls[1]
	if old.Name != "Old" || old.Stage != "emerging" || old.VsBitcoin != nil {
		t.Errorf("old: %+v", old)
	}
	if ai.Name != "AI" || ai.StageNamed != "building" || ai.Stage != "fading" || ai.Coins != 2 || ai.Signs != 3 || ai.SignsHit != 2 {
		t.Errorf("ai: %+v", ai)
	}
	if ai.VsBitcoin == nil || math.Abs(*ai.VsBitcoin-0.25) > 1e-9 {
		t.Errorf("ai against Bitcoin: %v, want +25%%", ai.VsBitcoin)
	}
	if len(s.Days) != 1 || s.Days[0].SHA256 != "abc" {
		t.Errorf("days: %+v", s.Days)
	}
	// no list appearances that week: no Lists section
	if l, err := LoadLists(ctx, db, time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)); err != nil || l != nil {
		t.Errorf("lists: %+v %v", l, err)
	}

	// a range edition: Lists and Narratives for chosen days, with its last day
	// recorded and no Launchpads files
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	dir := t.TempDir()
	if _, err := FreezeRange(ctx, db, day(5), day(7), day(7).Add(time.Hour), dir); err == nil {
		t.Error("a range whose last day has not ended was frozen")
	}
	id, err := FreezeRange(ctx, db, day(5), day(6), day(8), dir)
	if err != nil {
		t.Fatal(err)
	}
	var to time.Time
	var n int
	if err := db.QueryRow(ctx, `select week_to from editions where id = $1`, id).Scan(&to); err != nil || !to.Equal(day(6)) {
		t.Errorf("week_to %v %v", to, err)
	}
	_ = db.QueryRow(ctx, `select count(*) from edition_files where edition_id = $1 and name in ('narratives.csv', 'manifest.json') `, id).Scan(&n)
	var lp int
	_ = db.QueryRow(ctx, `select count(*) from edition_files where edition_id = $1 and name in ('life-tables.csv', 'launches.csv.gz')`, id).Scan(&lp)
	if n != 2 || lp != 0 {
		t.Errorf("files: narratives and manifest %d, launchpads %d", n, lp)
	}
	if again, err := FreezeRange(ctx, db, day(5), day(6), day(8), dir); !errors.Is(err, ErrExists) || again != id {
		t.Errorf("a second freeze of the same range: %d %v", again, err)
	}
	if l := RangeLabel(day(4), day(10)); l != "4 to 10 December 2026" {
		t.Errorf("label %q", l)
	}
}
