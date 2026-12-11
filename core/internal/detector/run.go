package detector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/reckoner/core/internal/app"
	"github.com/mide-clp/reckoner/core/internal/daybook"
)

// Kind of the daily record of narratives.
const Kind = "narratives"

// Coin ids the inputs keep Bitcoin and the whole market under (collect).
const (
	bitcoin = "bitcoin"
	global  = "_global"
)

// LateHour is the UTC hour after which the detector runs on whatever
// inputs it has, saying so in the run's note.
const LateHour = 20

// ErrNotReady is returned while the day's inputs are still being read.
var ErrNotReady = errors.New("the day's members or histories are still being read")

// Run is the detector run for one UTC day. It:
//   - places every screened category;
//   - checks the conditions of every open call;
//   - moves stages;
//   - makes a call for each placed category without an open call, with its members frozen as read that day.
//
// It returns ErrNotReady until all the day's inputs are in, or until LateHour.
// The inputs are the day's members, Bitcoin's day and every member's history.
func Run(ctx context.Context, db *pgxpool.Pool, now time.Time, t Thresholds) error {
	day := Day(now)
	var done int
	if err := db.QueryRow(ctx, `select count(*) from narrative_runs where day = $1`, day).Scan(&done); err != nil || done > 0 {
		return err
	}
	var screen, frozen, btc, pending, out int
	if err := db.QueryRow(ctx, `select (select count(*) from narrative_screen),
		(select count(distinct m.category_id) from category_members m join narrative_screen s using (category_id) where m.day = $1),
		(select count(*) from coin_days where coin_id = $2 and day = $1),
		(select count(*) from (select distinct m.coin_id from category_members m join narrative_screen s using (category_id) where m.day = $1
			and m.coin_id not in (select o.coin_id from coins_left_out o where o.day = m.day)
			union select $2 union select $3) w where not exists (select 1 from coin_history_reads h where h.coin_id = w.coin_id)),
		(select count(*) from coins_left_out_days where day = $1)`,
		day, bitcoin, global).Scan(&screen, &frozen, &btc, &pending, &out); err != nil {
		return err
	}
	note := ""
	// the coins no narrative counts must be known first
	if out == 0 {
		return ErrNotReady
	}
	if screen == 0 || frozen < screen || btc == 0 || pending > 0 {
		if now.UTC().Hour() < LateHour || screen == 0 || frozen == 0 || btc == 0 {
			return ErrNotReady
		}
		note = fmt.Sprintf("Checked late, at %02d:00 UTC, with %d of %d groups in.", LateHour, frozen, screen)
		if pending == 1 {
			note += " 1 coin had no price history yet."
		} else if pending > 1 {
			note += fmt.Sprintf(" %d coins had no price history yet.", pending)
		}
	}
	// the day's members, largest first
	type cat struct {
		id, name string
		coins    []string
	}
	rows, err := db.Query(ctx, `select s.category_id, s.name, m.coin_id from narrative_screen s join category_members m on m.category_id = s.category_id and m.day = $1 and m.coin_id not in (select o.coin_id from coins_left_out o where o.day = m.day)
		order by s.rank, m.rank`, day)
	if err != nil {
		return err
	}
	var cats []*cat
	by := map[string]*cat{}
	ids := map[string]bool{bitcoin: true, global: true}
	for rows.Next() {
		var id, name, coin string
		if err := rows.Scan(&id, &name, &coin); err != nil {
			rows.Close()
			return err
		}
		c := by[id]
		if c == nil {
			c = &cat{id: id, name: name}
			by[id] = c
			cats = append(cats, c)
		}
		c.coins = append(c.coins, coin)
		ids[coin] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	// an open call's top coin may have left today's members
	lrows, err := db.Query(ctx, `select distinct leader from narrative_calls where current <> $1 and leader is not null`, Ended)
	if err != nil {
		return err
	}
	for lrows.Next() {
		var id string
		if err := lrows.Scan(&id); err != nil {
			lrows.Close()
			return err
		}
		ids[id] = true
	}
	lrows.Close()
	if err := lrows.Err(); err != nil {
		return err
	}
	series, err := loadSeries(ctx, db, ids, day)
	if err != nil {
		return err
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	placed, calls := 0, 0
	for _, c := range cats {
		m := Category(c.coins, series, series[bitcoin], series[global], day, t)
		stage := Stage(m, t)
		js, err := json.Marshal(m)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into narrative_measures (day, category_id, stage, measures) values ($1, $2, nullif($3, ''), $4)`,
			day, c.id, stage, js); err != nil {
			return err
		}
		if stage != "" {
			placed++
		}
		// an open call: check its conditions, move its stage
		var callID int64
		var current, leader string
		err = tx.QueryRow(ctx, `select id, current, coalesce(leader, '') from narrative_calls where category_id = $1 and current <> $2 and day < $3 order by day desc limit 1`,
			c.id, Ended, day).Scan(&callID, &current, &leader)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil {
			// the signs are read on the top coin the call was made with
			if err := checkCall(ctx, tx, callID, current, stage, day, m.WithLeader(leader, series[leader], day)); err != nil {
				return err
			}
			continue
		}
		if stage == "" || stage == Ended {
			continue
		}
		if err := makeCall(ctx, tx, c.id, c.name, day, now, stage, m, js); err != nil {
			return err
		}
		calls++
	}
	if _, err := tx.Exec(ctx, `insert into narrative_runs (day, ran_at, categories, placed, calls, note) values ($1, $2, $3, $4, $5, nullif($6, ''))`,
		day, now, len(cats), placed, calls, note); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func loadSeries(ctx context.Context, db *pgxpool.Pool, ids map[string]bool, day time.Time) (map[string]Series, error) {
	var list []string
	for id := range ids {
		list = append(list, id)
	}
	rows, err := db.Query(ctx, `select coin_id, day, coalesce(price_usd, 0)::float8, coalesce(market_cap, 0)::float8, coalesce(volume, 0)::float8
		from coin_days where coin_id = any($1) and day between $2 and $3 order by coin_id, day`, list, day.AddDate(0, 0, -95), day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Series{}
	for rows.Next() {
		var id string
		var p Point
		if err := rows.Scan(&id, &p.Day, &p.Price, &p.MarketCap, &p.Volume); err != nil {
			return nil, err
		}
		p.Day = Day(p.Day)
		out[id] = append(out[id], p)
	}
	return out, rows.Err()
}

func makeCall(ctx context.Context, tx pgx.Tx, cat, name string, day, now time.Time, stage string, m Measures, js []byte) error {
	var id int64
	if err := tx.QueryRow(ctx, `insert into narrative_calls (category_id, name, day, made_at, stage, current, leader, measures)
		values ($1, $2, $3, $4, $5, $5, nullif($6, ''), $7) returning id`, cat, name, day, now, stage, m.Leader, js).Scan(&id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `insert into narrative_call_members (call_id, rank, coin_id, price_usd, market_cap)
		select $1, m.rank, m.coin_id, m.price_usd, m.market_cap from category_members m where m.day = $2 and m.category_id = $3 and m.coin_id not in (select o.coin_id from coins_left_out o where o.day = m.day)`, id, day, cat); err != nil {
		return err
	}
	for _, c := range Conditions(stage, m) {
		if _, err := tx.Exec(ctx, `insert into narrative_call_conditions (call_id, key, op, threshold, at_call) values ($1, $2, $3, $4, $5)`,
			id, c.Key, c.Op, c.Threshold, c.AtCall); err != nil {
			return err
		}
	}
	return nil
}

// checkCall reads an open call's conditions on today's numbers and moves
// its stage: two or more broken by Next, or emerging to building when the
// detector places it building today.
func checkCall(ctx context.Context, tx pgx.Tx, id int64, current, today string, day time.Time, m Measures) error {
	rows, err := tx.Query(ctx, `select key, op, threshold::float8, at_call::float8 from narrative_call_conditions where call_id = $1 order by key`, id)
	if err != nil {
		return err
	}
	var cs []Condition
	for rows.Next() {
		var c Condition
		if err := rows.Scan(&c.Key, &c.Op, &c.Threshold, &c.AtCall); err != nil {
			rows.Close()
			return err
		}
		cs = append(cs, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	checks, broken := CheckAll(cs, m)
	for _, k := range checks {
		var v *float64
		if k.Read {
			v = &k.Value
		}
		if _, err := tx.Exec(ctx, `insert into narrative_checks (call_id, day, key, value, read, holds) values ($1, $2, $3, $4, $5, $6)`,
			id, day, k.Key, v, k.Read, k.Holds); err != nil {
			return err
		}
	}
	next := Next(current, broken)
	if next == current && current == Emerging && today == Building {
		next = Building
	}
	if next == current {
		return nil
	}
	if _, err := tx.Exec(ctx, `update narrative_calls set current = $2 where id = $1`, id, next); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `insert into narrative_stages (call_id, day, from_stage, to_stage, broken) values ($1, $2, $3, $4, $5)`, id, day, current, next, broken)
	return err
}

// RecordKind is the daily record of narratives: every finished day the
// detector ran.
var RecordKind = daybook.Kind{Name: Kind, Lines: Lines, Days: func(ctx context.Context, db *pgxpool.Pool, today time.Time) ([]time.Time, error) {
	return daybook.DaysOf(ctx, db, `select day from narrative_runs where day < $1 and day not in (select day from day_records where kind = $2) order by 1`, today, Kind)
}}

// Lines is the record of one day's detector run. It holds a header, the
// run, each call made that day with its members and conditions, each check
// of an open call and each stage move. Fields are tab separated, in a fixed
// order. Numbers use the Postgres text form. Thus the file is the same,
// whoever makes it.
func Lines(ctx context.Context, db *pgxpool.Pool, day time.Time) ([]byte, int, error) {
	day = Day(day)
	var b bytes.Buffer
	fmt.Fprintf(&b, "%s narratives v1 %s\n", app.SlugOn(day), day.Format("2006-01-02"))
	n := 0
	q := func(sql string, cols int) error {
		rows, err := db.Query(ctx, sql, day)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			vals := make([]any, cols)
			ptrs := make([]any, cols)
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				return err
			}
			var line []string
			for _, v := range vals {
				if v == nil {
					line = append(line, "")
				} else {
					line = append(line, fmt.Sprint(v))
				}
			}
			b.WriteString(join(line))
			n++
		}
		return rows.Err()
	}
	parts := []struct {
		sql  string
		cols int
	}{
		{`select 'run', to_char(ran_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), categories::text, placed::text, calls::text, coalesce(note, '') from narrative_runs where day = $1`, 6},
		{`select 'left_out', o.coin_id, o.reason from coins_left_out o where o.day = $1
			and exists (select 1 from category_members m join narrative_screen s using (category_id) where m.day = o.day and m.coin_id = o.coin_id) order by o.coin_id`, 3},
		{`select 'call', category_id, stage, coalesce(leader, ''), name from narrative_calls where day = $1 order by category_id`, 5},
		{`select 'member', c.category_id, m.rank::text, m.coin_id, coalesce(m.price_usd::text, ''), coalesce(m.market_cap::text, '')
			from narrative_call_members m join narrative_calls c on c.id = m.call_id where c.day = $1 order by c.category_id, m.rank`, 6},
		{`select 'condition', c.category_id, k.key, k.op, k.threshold::text, k.at_call::text
			from narrative_call_conditions k join narrative_calls c on c.id = k.call_id where c.day = $1 order by c.category_id, k.key`, 6},
		{`select 'check', c.category_id, c.day::text, k.key, coalesce(k.value::text, ''), k.holds::text
			from narrative_checks k join narrative_calls c on c.id = k.call_id where k.day = $1 order by c.category_id, c.day, k.key`, 6},
		{`select 'stage', c.category_id, c.day::text, s.from_stage, s.to_stage, s.broken::text
			from narrative_stages s join narrative_calls c on c.id = s.call_id where s.day = $1 order by c.category_id, c.day`, 6},
	}
	for _, p := range parts {
		if err := q(p.sql, p.cols); err != nil {
			return nil, 0, err
		}
	}
	return b.Bytes(), n, nil
}

func join(xs []string) string {
	var b bytes.Buffer
	for i, x := range xs {
		if i > 0 {
			b.WriteByte('\t')
		}
		b.WriteString(x)
	}
	b.WriteByte('\n')
	return b.String()
}

// Horizons a named narrative is judged at, in days.
var Horizons = []int{7, 30}

// Outcomes works out each named narrative's result once its horizon has
// passed and its end day's prices are in: its coins as frozen on the day it
// was named, counted equally, against Bitcoin. Each is stored once.
func Outcomes(ctx context.Context, db *pgxpool.Pool, now time.Time) (int, error) {
	today := Day(now)
	type due struct {
		id    int64
		day   time.Time
		days  int
		coins []string
	}
	var dues []*due
	for _, h := range Horizons {
		rows, err := db.Query(ctx, `select c.id, c.day, array_agg(m.coin_id order by m.rank) from narrative_calls c join narrative_call_members m on m.call_id = c.id
			where c.day + $1::int <= $2::date and not exists (select 1 from narrative_outcomes o where o.call_id = c.id and o.days = $1)
			group by c.id, c.day`, h, today)
		if err != nil {
			return 0, err
		}
		for rows.Next() {
			x := &due{days: h}
			if err := rows.Scan(&x.id, &x.day, &x.coins); err != nil {
				rows.Close()
				return 0, err
			}
			x.day = Day(x.day)
			dues = append(dues, x)
		}
		rows.Close()
	}
	n := 0
	for _, x := range dues {
		ids := map[string]bool{bitcoin: true}
		for _, c := range x.coins {
			ids[c] = true
		}
		end := x.day.AddDate(0, 0, x.days)
		series, err := loadSeries(ctx, db, ids, end)
		if err != nil {
			return n, err
		}
		if _, ok := series[bitcoin].At(end); !ok {
			continue // the end day's prices are not in yet
		}
		o, ok := Record(x.coins, series, series[bitcoin], x.day, x.days)
		if !ok {
			continue
		}
		js, err := json.Marshal(o)
		if err != nil {
			return n, err
		}
		if _, err := db.Exec(ctx, `insert into narrative_outcomes (call_id, days, computed_at, outcome) values ($1, $2, $3, $4) on conflict do nothing`,
			x.id, x.days, now, js); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
