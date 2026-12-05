package editions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/half-life/core/internal/app"
	"github.com/mide-clp/half-life/core/internal/lifetable"
	"github.com/mide-clp/half-life/core/internal/model"
	"github.com/mide-clp/half-life/core/internal/note"
	"github.com/mide-clp/half-life/core/internal/publish"
)

// ErrExists is returned when the week already has an edition; an edition
// is never rebuilt over.
var ErrExists = errors.New("this week already has an edition")

// ErrEmpty is returned for a week with no sampled launches (the service was
// down all week); Backlog passes over it.
var ErrEmpty = errors.New("no tokens were followed in this week")

// Freeze builds, exports and stores the edition frozen at asOf. It reads
// only what was stored at or before asOf.
func Freeze(ctx context.Context, db *pgxpool.Pool, asOf time.Time, kind, dir string) (int, error) {
	asOf = asOf.UTC()
	week := WeekFor(asOf)
	var existing int
	if err := db.QueryRow(ctx, `select id from editions where week_of = $1`, week).Scan(&existing); err == nil {
		return existing, ErrExists
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	var id int
	if err := db.QueryRow(ctx, `select coalesce(max(id), 0) + 1 from editions`).Scan(&id); err != nil {
		return 0, err
	}
	d, err := model.Load(ctx, db, asOf)
	if err != nil {
		return 0, err
	}
	mc, err := model.LoadContext(ctx, db, asOf)
	if err != nil {
		return 0, err
	}
	ds, r := Build(id, d, mc, kind)
	if r.Cohort.N == 0 {
		return 0, fmt.Errorf("%w (week of %s)", ErrEmpty, week.Format("2 January 2006"))
	}
	if ds.Lists, err = LoadLists(ctx, db, week, week.AddDate(0, 0, 7)); err != nil {
		return 0, err
	}
	if ds.Narratives, err = LoadNarratives(ctx, db, week, week.AddDate(0, 0, 7)); err != nil {
		return 0, err
	}
	return save(ctx, db, id, week, nil, asOf, ds, r, dir)
}

// FreezeRange builds, exports and stores an edition of Lists and Narratives
// over the days from..to (both included), read as of asOf. Launchpads stay
// in the weekly editions: their week-later numbers need every token to be a
// week old. to must be a day that has ended.
func FreezeRange(ctx context.Context, db *pgxpool.Pool, from, to, asOf time.Time, dir string) (int, error) {
	from, to, asOf = from.UTC().Truncate(24*time.Hour), to.UTC().Truncate(24*time.Hour), asOf.UTC()
	end := to.AddDate(0, 0, 1)
	if to.Before(from) || end.After(asOf) || end.Sub(from) > 14*24*time.Hour {
		return 0, fmt.Errorf("a range edition covers 1 to 14 whole days that have ended")
	}
	var existing int
	if err := db.QueryRow(ctx, `select id from editions where week_of = $1`, from).Scan(&existing); err == nil {
		return existing, ErrExists
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	var id int
	if err := db.QueryRow(ctx, `select coalesce(max(id), 0) + 1 from editions`).Scan(&id); err != nil {
		return 0, err
	}
	ds := &Dataset{App: app.Name, Edition: id, MethodVersion: app.MethodVersion, WeekOf: from.Format("2006-01-02"),
		CohortFrom: from.Format("2006-01-02"), CohortTo: to.Format("2006-01-02"), AsOf: asOf, DataKind: "live",
		Attribution: app.Attribution, Funnels: map[string]lifetable.Funnel{}, Runners: map[string]lifetable.Share{}, Figures: map[string]FigureValue{}}
	var err error
	if ds.Lists, err = LoadLists(ctx, db, from, end); err != nil {
		return 0, err
	}
	if ds.Narratives, err = LoadNarratives(ctx, db, from, end); err != nil {
		return 0, err
	}
	if ds.Lists == nil && ds.Narratives == nil {
		return 0, fmt.Errorf("%w (%s)", ErrEmpty, RangeLabel(from, to))
	}
	ds.Note = rangeNote(from, to)
	return save(ctx, db, id, from, &to, asOf, ds, nil, dir)
}

// save exports, verifies, writes and records an edition.
func save(ctx context.Context, db *pgxpool.Pool, id int, week time.Time, weekTo *time.Time, asOf time.Time, ds *Dataset, r *publish.Result, dir string) (int, error) {
	files, m, err := Files(ds, r)
	if err != nil {
		return 0, err
	}
	if err := Verify(files, m); err != nil {
		return 0, fmt.Errorf("verify: %w", err)
	}
	if err := Write(dir, id, files); err != nil {
		return 0, err
	}
	data := files[m.Dataset]
	sum := Sum(data)
	figIDs := make([]string, 0, len(ds.Figures))
	for k := range ds.Figures {
		figIDs = append(figIDs, k)
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `insert into editions (id, week_of, week_to, frozen_at, as_of, method_version, dataset_path, dataset_sha256, note, figure_ids, memo_status)
		values ($1, $2, $9, $3, $3, $4, $5, $6, $7, $8, 'unsigned')`,
		id, week, asOf, app.MethodVersion, fmt.Sprintf("%d/%s", id, m.Dataset), sum, joinNote(ds.Note), figIDs, weekTo); err != nil {
		return 0, err
	}
	for name, b := range files {
		var rows *int
		for _, f := range m.Files {
			if f.Name == name {
				rows = f.Rows
			}
		}
		if _, err := tx.Exec(ctx, `insert into edition_files (edition_id, name, rows, bytes, sha256) values ($1, $2, $3, $4, $5)`,
			id, name, rows, len(b), Sum(b)); err != nil {
			return 0, err
		}
	}
	if _, err := tx.Exec(ctx, `select setval(pg_get_serial_sequence('editions', 'id'), $1)`, id); err != nil {
		return 0, err
	}
	return id, tx.Commit(ctx)
}

func joinNote(lines []string) string {
	out := ""
	for i, l := range lines {
		if i > 0 {
			out += "\n"
		}
		out += l
	}
	return out
}

// Backlog freezes every edition whose freeze time has passed by asOf and
// whose cohort week has launches, oldest first. The live loop runs it daily,
// so a missed Monday is frozen the next day.
func Backlog(ctx context.Context, db *pgxpool.Pool, asOf time.Time, kind, dir string) ([]int, error) {
	var first *time.Time
	if err := db.QueryRow(ctx, `select min(born_at) from launches where born_at <= $1`, asOf).Scan(&first); err != nil || first == nil {
		return nil, err
	}
	// from the week sampling began in, even if it began mid-week (review
	// finding 5: the first live week is the only one complete before
	// submission); the edition says which days it covers
	wk := WeekFor(AsOfFor(*first))
	var ids []int
	for ; !AsOfFor(wk).After(asOf); wk = wk.AddDate(0, 0, 7) {
		id, err := Freeze(ctx, db, AsOfFor(wk), kind, dir)
		if errors.Is(err, ErrExists) || errors.Is(err, ErrEmpty) {
			continue
		}
		if err != nil {
			return ids, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// RangeLabel names a range edition: "4 to 10 December 2026".
func RangeLabel(from, to time.Time) string {
	if from.Month() == to.Month() && from.Year() == to.Year() {
		return fmt.Sprintf("%d to %s", from.Day(), note.Date(to))
	}
	return note.DayMonth(from) + " to " + note.Date(to)
}

// rangeNote is a range edition's note: what it holds, and where Launchpads are.
func rangeNote(from, to time.Time) []string {
	return note.Note(
		fmt.Sprintf("This edition holds Lists and Narratives from %s.", RangeLabel(from, to)),
		"Launchpads are in the weekly editions, once every token of a week is a week old.")
}
