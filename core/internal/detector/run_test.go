package detector_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/half-life/core/internal/daybook"
	"github.com/mide-clp/half-life/core/internal/detector"
	"github.com/mide-clp/half-life/core/internal/testdb"
)

func exec(t *testing.T, db *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := db.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// One category of four members that ran 40%, 30%, 25% and -10% against a
// flat Bitcoin over 30 days, the largest above $1bn on three times its
// volume: leader and breadth fire, it is called building with its members
// and conditions; the run waits while a history is missing; the next day
// its conditions are checked; the day's record file lists the call.
func TestRunAndRecord(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	d0 := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	exec(t, db, `insert into narrative_screen (category_id, name, rank, market_cap, members, picked_on) values ('ai', 'AI', 1, 1e10, 4, $1)`, d0)
	moves := map[string]float64{"a": 14, "b": 13, "c": 12.5, "d": 9}
	for i, id := range []string{"a", "b", "c", "d"} {
		exec(t, db, `insert into category_members (day, category_id, rank, coin_id, price_usd, market_cap, fetched_at) values ($1, 'ai', $2, $3, $4, 1, now())`,
			d0, i+1, id, moves[id])
	}
	// a dollar token among the members: left out of the call, and named in the record
	exec(t, db, `insert into category_members (day, category_id, rank, coin_id, price_usd, market_cap, fetched_at) values ($1, 'ai', 5, 'e', 1, 1, now())`, d0)
	exec(t, db, `insert into coins_left_out (day, coin_id, reason) values ($1, 'e', 'in CoinGecko''s stablecoins group'), ($1, 'zz', 'not a member')`, d0)
	point := func(id string, k int, price, mcap, vol float64) {
		exec(t, db, `insert into coin_days (coin_id, day, price_usd, market_cap, volume, source) values ($1, $2, $3, $4, $5, 'history')`,
			id, d0.AddDate(0, 0, -k), price, mcap, vol)
	}
	for k := 0; k <= 90; k++ {
		point("bitcoin", k, 100, 1, 1)
		point("_global", k+1, 1, 1e13, 1) // the market's history ends a day early
		for id, to := range moves {
			p, v, cap := 10.0, 1.0, 10000.0
			if k == 0 {
				p = to
			}
			if id == "a" {
				cap = 2e9
				if k < 7 {
					v = 3
				}
			}
			point(id, k, p, cap, v)
		}
	}
	for _, id := range []string{"bitcoin", "_global", "a", "b", "c"} {
		exec(t, db, `insert into coin_history_reads (coin_id, fetched_at, status) values ($1, now(), 200)`, id)
	}
	now := d0.Add(2 * time.Hour)
	exec(t, db, `insert into coin_history_reads (coin_id, fetched_at, status) values ('d', now(), 404)`)
	if err := detector.Run(ctx, db, now, detector.Defaults); err != detector.ErrNotReady {
		t.Fatalf("before the day's left-out coins are known: %v", err)
	}
	exec(t, db, `insert into coins_left_out_days (day, groups, at) values ($1, 11, now()), ($2, 11, now())`, d0, d0.AddDate(0, 0, 1))
	exec(t, db, `delete from coin_history_reads where coin_id = 'd'`)
	if err := detector.Run(ctx, db, now, detector.Defaults); err != detector.ErrNotReady {
		t.Fatalf("with d's history unread: %v", err)
	}
	exec(t, db, `insert into coin_history_reads (coin_id, fetched_at, status) values ('d', now(), 404)`)
	if err := detector.Run(ctx, db, now, detector.Defaults); err != nil {
		t.Fatal(err)
	}
	var stage, leader string
	var members, conds int
	if err := db.QueryRow(ctx, `select c.stage, c.leader, (select count(*) from narrative_call_members m where m.call_id = c.id),
		(select count(*) from narrative_call_conditions k where k.call_id = c.id) from narrative_calls c where category_id = 'ai' and day = $1`, d0).
		Scan(&stage, &leader, &members, &conds); err != nil {
		t.Fatal(err)
	}
	if stage != detector.Building || leader != "a" || members != 4 || conds < 3 || conds > 5 {
		t.Errorf("call %s %s %d members %d conditions", stage, leader, members, conds)
	}
	// run once a day
	if err := detector.Run(ctx, db, now.Add(time.Hour), detector.Defaults); err != nil {
		t.Fatal(err)
	}
	// the next day: same numbers, so conditions are checked and no new call is made
	d1 := d0.AddDate(0, 0, 1)
	exec(t, db, `insert into category_members (day, category_id, rank, coin_id, fetched_at) select $1, category_id, rank, coin_id, now() from category_members where day = $2`, d1, d0)
	exec(t, db, `insert into coins_left_out (day, coin_id, reason) select $1, coin_id, reason from coins_left_out where day = $2`, d1, d0)
	exec(t, db, `insert into coin_days (coin_id, day, price_usd, market_cap, volume, source) select coin_id, $1, price_usd, market_cap, volume, 'markets' from coin_days where day = $2`, d1, d0)
	if err := detector.Run(ctx, db, d1.Add(time.Hour), detector.Defaults); err != nil {
		t.Fatal(err)
	}
	var calls, checks int
	if err := db.QueryRow(ctx, `select (select count(*) from narrative_calls), (select count(*) from narrative_checks where day = $1)`, d1).Scan(&calls, &checks); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || checks != conds {
		t.Errorf("%d calls, %d checks", calls, checks)
	}
	dir := t.TempDir()
	made, err := daybook.Make(ctx, db, dir, d1.Add(30*time.Minute), detector.RecordKind)
	if err != nil || len(made) != 1 || made[0].Kind != "narratives" {
		t.Fatalf("made %+v %v", made, err)
	}
	body, err := os.ReadFile(filepath.Join(dir, "narratives-2026-12-05.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(body)
	if !strings.HasPrefix(s, "half-life narratives v1 2026-12-05\nrun\t2026-12-05T02:00:00Z\t1\t1\t1\t\nleft_out\te\tin CoinGecko's stablecoins group\ncall\tai\tbuilding\ta\tAI\nmember\tai\t1\ta\t14\t1\n") ||
		!strings.Contains(s, "condition\tai\tbreadth_share\t>=\t35\t75\n") {
		t.Errorf("record:\n%s", s)
	}
	again, _, _ := detector.Lines(ctx, db, d0)
	if string(again) != s {
		t.Error("the record is not the same when made again")
	}
}

// A narrative named on 5 Dec gets its 7-day result once 12 Dec's prices are
// in, from its frozen coins, once: a 10 → 12 (+20%), b 10 → 8 (−20%), basket
// 0%, Bitcoin 100 → 125 (+25%), against Bitcoin 1/1.25 − 1 = −20%.
func TestOutcomes(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	d0 := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	exec(t, db, `insert into narrative_calls (id, category_id, name, day, made_at, stage, current, measures) values (1, 'ai', 'AI', $1, $2, 'building', 'building', '{}')`, d0, d0)
	exec(t, db, `insert into narrative_call_members (call_id, rank, coin_id) values (1, 1, 'a'), (1, 2, 'b')`)
	pt := func(id string, k int, p float64) {
		exec(t, db, `insert into coin_days (coin_id, day, price_usd, source) values ($1, $2, $3, 'markets')`, id, d0.AddDate(0, 0, k), p)
	}
	pt("a", 0, 10)
	pt("b", 0, 10)
	pt("bitcoin", 0, 100)
	now := d0.AddDate(0, 0, 7).Add(time.Hour)
	if n, err := detector.Outcomes(ctx, db, now); err != nil || n != 0 {
		t.Fatalf("before the end day's prices: %d %v", n, err)
	}
	pt("a", 7, 12)
	pt("b", 7, 8)
	pt("bitcoin", 7, 125)
	if n, err := detector.Outcomes(ctx, db, now); err != nil || n != 1 {
		t.Fatalf("outcomes %d %v", n, err)
	}
	var vs float64
	if err := db.QueryRow(ctx, `select (outcome->>'vs_btc')::float8 from narrative_outcomes where call_id = 1 and days = 7`).Scan(&vs); err != nil || vs < -0.2000001 || vs > -0.1999999 {
		t.Errorf("vs Bitcoin %v %v", vs, err)
	}
	if n, _ := detector.Outcomes(ctx, db, now.Add(time.Hour)); n != 0 {
		t.Error("stored twice")
	}
}
