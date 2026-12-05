package editions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/half-life/core/internal/app"
	"github.com/mide-clp/half-life/core/internal/model"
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
	if ds.Lists, err = LoadLists(ctx, db, week); err != nil {
		return 0, err
	}
	if ds.Narratives, err = LoadNarratives(ctx, db, week); err != nil {
		return 0, err
	}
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
	if _, err := tx.Exec(ctx, `insert into editions (id, week_of, frozen_at, as_of, method_version, dataset_path, dataset_sha256, note, figure_ids, memo_status)
		values ($1, $2, $3, $3, $4, $5, $6, $7, $8, 'unsigned')`,
		id, week, asOf, app.MethodVersion, fmt.Sprintf("%d/%s", id, m.Dataset), sum, joinNote(ds.Note), figIDs); err != nil {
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
// whose cohort week has launches, oldest first. Replay uses it once after
// loading a recording; the live loop runs it daily, so a missed Monday is
// frozen the next day.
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
