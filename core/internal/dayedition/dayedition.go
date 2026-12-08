// Package dayedition is the daily edition. After a UTC day ends, the day's
// records for Lists, Launchpads and Narratives go to one file. The file's
// SHA-256 goes to Solana as one memo. The file holds only what was recorded
// by 00:20 UTC. The edition names each gap in the day and never fills it.
package dayedition

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/reckoner/core/internal/app"
	"github.com/mide-clp/reckoner/core/internal/daybook"
	"github.com/mide-clp/reckoner/core/internal/lifetable"
	"github.com/mide-clp/reckoner/core/internal/model"
	"github.com/mide-clp/reckoner/core/internal/reportcard"
)

// Name is the record's kind.
const Name = "edition"

// SealAfter is how long after midnight UTC a day is sealed: the day's last
// half hour of launches is read ten minutes after it ends, so the seal
// waits for it.
const SealAfter = 20 * time.Minute

// gapOver is the longest stretch between two saves of the lists (saved
// every 15 minutes) that is not called a gap.
const gapOver = 50 * time.Minute

// Edition is one day's file.
type Edition struct {
	App     string    `json:"app"`
	Edition string    `json:"edition"`
	Version int       `json:"version"`
	Day     string    `json:"day"`
	AsOf    time.Time `json:"sealed_as_of"`
	// Gaps are the parts of the day not recorded, in plain words
	Gaps       []Gap      `json:"gaps"`
	Lists      Lists      `json:"lists"`
	Launchpads Launchpads `json:"launchpads"`
	Narratives Narratives `json:"narratives"`
}

// Gap is a part of the day that was not recorded.
type Gap struct {
	Part string `json:"part"`
	From string `json:"from,omitempty"` // UTC clock times
	To   string `json:"to,omitempty"`
	What string `json:"what"`
}

// Record names another of the day's files and its fingerprint.
type Record struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Items  int    `json:"items"`
}

// After is an average price change over tokens.
type After struct {
	N    int      `json:"n"`
	Mean *float64 `json:"mean"` // nil under the fewest tokens an average is given for
	// the likely range of the average a day later, when there is one
	Lo *float64 `json:"lo,omitempty"`
	Hi *float64 `json:"hi,omitempty"`
	// the middle token's change a day later; Middle is set when the range
	// is so wide that the middle token, not the average, is what is said
	Median *float64 `json:"median,omitempty"`
	Middle bool     `json:"middle_token,omitempty"`
	// of the N tokens, those whose market was still there: how many, how
	// many went up and down, their middle change and their typical move
	// (the middle of the changes' sizes). Stale tokens, whose price did not
	// move because nobody traded, are not in N.
	Trading       *int     `json:"still_trading,omitempty"`
	Up            *int     `json:"went_up,omitempty"`
	Down          *int     `json:"went_down,omitempty"`
	MedianTrading *float64 `json:"middle_still_trading,omitempty"`
	Typical       *float64 `json:"typical_move,omitempty"`
	Stale         int      `json:"stale,omitempty"`
}

// ListRow is one list's day.
type ListRow struct {
	List    string `json:"list"`
	Tokens  int    `json:"tokens"`
	After1h *After `json:"after_1h,omitempty"`
	After6h *After `json:"after_6h,omitempty"`
	// for the day before: a day later, and how many were gone by then
	After24h *After `json:"after_24h,omitempty"`
	Gone     *int   `json:"gone,omitempty"`
	GoneOf   *int   `json:"gone_of,omitempty"`
}

// Lists is the day on CoinGecko's lists.
type Lists struct {
	Record    *Record   `json:"record"`
	Rows      []ListRow `json:"rows"`
	DayBefore string    `json:"day_before"`
	Before    []ListRow `json:"day_before_rows"`
}

// Trading is how one day's launches stood at one age.
type Trading struct {
	Launched string `json:"launched"`
	Age      string `json:"age"`
	Alive    int    `json:"still_trading"`
	Of       int    `json:"of"`
	Unread   int    `json:"not_checked"`
}

// Pad is one launchpad's day.
type Pad struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Launches  int       `json:"launches"`
	ReadWhole bool      `json:"every_launch_read"`
	Trading   []Trading `json:"trading"`
}

// Launchpads is the day on the launchpads.
type Launchpads struct {
	Line       string `json:"still_trading_means"`
	EveryRead  bool   `json:"every_launch_read"`
	All        Pad    `json:"all"`
	Launchpads []Pad  `json:"launchpads"`
}

// Narrative is one named narrative's day.
type Narrative struct {
	Name     string          `json:"name"`
	Named    string          `json:"named"`
	Stage    string          `json:"stage"`
	Changed  string          `json:"changed_from,omitempty"`
	Warnings []string        `json:"warning_signs"`
	Outcome  json.RawMessage `json:"result,omitempty"`
	Days     int             `json:"result_days,omitempty"`
}

// Narratives is the day's narratives.
type Narratives struct {
	Record  *Record     `json:"record"`
	Checked bool        `json:"checked"`
	Note    string      `json:"note,omitempty"`
	Named   []string    `json:"named_today"`
	All     []Narrative `json:"narratives"`
}

var listRows = []string{"trending_pools", "trending_search_pools", "search_trending", "gainers", "losers", "new_pools"}

func after(c reportcard.Card, h string) *After {
	x := c.At[h]
	a := &After{N: x.N, Stale: x.Stale}
	if !x.TooFew && x.N > 0 {
		m := x.Mean
		a.Mean = &m
		tr, up, down := x.Trading, x.Up, x.Down
		a.Trading, a.Up, a.Down = &tr, &up, &down
		if x.Trading > 0 {
			mt, ty := x.MedianTrading, x.Typical
			a.MedianTrading, a.Typical = &mt, &ty
		}
		if h == "24h" && c.HasRange {
			lo, hi := c.Lo24, c.Hi24
			a.Lo, a.Hi = &lo, &hi
		}
		if h == "24h" {
			md := x.Median
			a.Median, a.Middle = &md, c.Wide()
		}
	}
	return a
}

func record(ctx context.Context, db *pgxpool.Pool, kind string, day time.Time) *Record {
	var r Record
	if err := db.QueryRow(ctx, `select file, sha256, items from day_records where kind = $1 and day = $2`, kind, day).Scan(&r.File, &r.SHA256, &r.Items); err != nil {
		return nil
	}
	return &r
}

// Build makes day's edition from what was recorded by SealAfter past the
// day's end.
func Build(ctx context.Context, db *pgxpool.Pool, day time.Time) (*Edition, error) {
	day = day.UTC().Truncate(24 * time.Hour)
	end := day.Add(24 * time.Hour)
	cut := end.Add(SealAfter)
	ds := day.Format("2006-01-02")
	e := &Edition{App: app.SlugOn(day), Edition: "daily", Version: 1, Day: ds, AsOf: cut, Gaps: []Gap{}}

	// Lists: the day's tokens after 1 and 6 hours, the day before's after a day
	e.Lists.Record = record(ctx, db, daybook.Lists, day)
	today, err := reportcard.LoadAsOf(ctx, db, day, end, cut)
	if err != nil {
		return nil, err
	}
	before, err := reportcard.LoadAsOf(ctx, db, day.Add(-24*time.Hour), day, cut)
	if err != nil {
		return nil, err
	}
	// every token first listed on the day, checked yet or not
	listed := map[string]int{}
	trows, err := db.Query(ctx, `select case when a.list = 'top_gainers_losers' then a.side else a.list end, count(*) from list_appearances a
		where a.first_seen_at >= $1 and a.first_seen_at < $2 and a.followed
			and (a.kind = 'pool' or exists (select 1 from coin_platforms p where p.coin_id = a.member)) group by 1`, day, end)
	if err != nil {
		return nil, err
	}
	for trows.Next() {
		var id string
		var n int
		if err := trows.Scan(&id, &n); err != nil {
			trows.Close()
			return nil, err
		}
		listed[id] = n
	}
	trows.Close()
	e.Lists.DayBefore = day.Add(-24 * time.Hour).Format("2006-01-02")
	e.Lists.Rows, e.Lists.Before = []ListRow{}, []ListRow{}
	for _, id := range listRows {
		if n := listed[id]; n > 0 {
			var ts []reportcard.Token
			if in := today[id]; in != nil {
				ts = in.Tokens
			}
			c := reportcard.Compute(ts, 1)
			e.Lists.Rows = append(e.Lists.Rows, ListRow{List: id, Tokens: n, After1h: after(c, "1h"), After6h: after(c, "6h")})
		}
		if in := before[id]; in != nil && len(in.Tokens) > 0 {
			c := reportcard.Compute(in.Tokens, 1)
			g, of := c.Gone, c.GoneOf
			e.Lists.Before = append(e.Lists.Before, ListRow{List: id, Tokens: c.Tokens, After24h: after(c, "24h"), Gone: &g, GoneOf: &of})
		}
	}
	// stretches of the day when the lists were not saved
	rows, err := db.Query(ctx, `select fetched_at from list_snapshots where list = 'trending_pools' and fetched_at >= $1 and fetched_at < $2 order by 1`, day, end)
	if err != nil {
		return nil, err
	}
	last, saves := day, 0
	gap := func(from, to time.Time) {
		if to.Sub(from) > gapOver {
			t := to.Format("15:04")
			if to.Equal(end) {
				t = "24:00"
			}
			e.Gaps = append(e.Gaps, Gap{Part: "lists", From: from.Format("15:04"), To: t,
				What: fmt.Sprintf("No lists were saved from %s to %s UTC. A token on a list only then is not in this edition.", from.Format("15:04"), t)})
		}
	}
	for rows.Next() {
		var at time.Time
		if err := rows.Scan(&at); err != nil {
			rows.Close()
			return nil, err
		}
		at = at.UTC()
		gap(last, at)
		last = at
		saves++
	}
	rows.Close()
	if saves == 0 {
		e.Gaps = append(e.Gaps, Gap{Part: "lists", What: "No lists were saved on this day."})
	} else {
		gap(last, end)
	}

	// Launchpads: the day's launches, and each age reached by the seal
	data, err := model.Load(ctx, db, cut)
	if err != nil {
		return nil, err
	}
	def, _ := lifetable.DefinitionByKey(lifetable.DefaultDefinition)
	e.Launchpads.Line = "the token's pool holds $5,000 or more"
	whole := map[string]bool{}
	wrows, err := db.Query(ctx, `select launchpad_id, coalesce(sum(slot_minutes) = 1440 and bool_and(read_to_end) and sum(pools_taken) >= sum(coalesce(pools_estimated, pools_taken)), false)
		from read_slots where slot_start >= $1 and slot_start < $2 and read_at < $3 group by 1`, day, end, cut)
	if err != nil {
		return nil, err
	}
	for wrows.Next() {
		var id string
		var ok bool
		if err := wrows.Scan(&id, &ok); err != nil {
			wrows.Close()
			return nil, err
		}
		whole[id] = ok
	}
	wrows.Close()
	names := map[string]string{}
	nrows, err := db.Query(ctx, `select id, name from launchpads`)
	if err != nil {
		return nil, err
	}
	for nrows.Next() {
		var id, name string
		if err := nrows.Scan(&id, &name); err != nil {
			nrows.Close()
			return nil, err
		}
		names[id] = name
	}
	nrows.Close()
	type cohort struct {
		back time.Duration
		age  string
	}
	cohorts := []cohort{{0, "1h"}, {0, "6h"}, {24 * time.Hour, "24h"}, {3 * 24 * time.Hour, "3d"}, {7 * 24 * time.Hour, "7d"}, {30 * 24 * time.Hour, "30d"}}
	pad := func(id, name string) Pad {
		p := Pad{ID: id, Name: name, Trading: []Trading{}}
		for _, c := range cohorts {
			from := day.Add(-c.back)
			var ls []lifetable.Launch
			for _, l := range data.Launches {
				if (id == "all" || l.Launchpad == id) && !l.BornAt.Before(from) && l.BornAt.Before(from.Add(24*time.Hour)) {
					ls = append(ls, l)
				}
			}
			if c.age == "1h" {
				p.Launches = len(ls)
			}
			if len(ls) == 0 {
				continue
			}
			if row, ok := lifetable.Compute(ls, def, cut).RowAt(c.age); ok && row.AtRisk+row.Unread > 0 {
				p.Trading = append(p.Trading, Trading{Launched: from.Format("2006-01-02"), Age: c.age, Alive: row.Alive, Of: row.AtRisk, Unread: row.Unread})
			}
		}
		return p
	}
	seen := map[string]bool{}
	for _, l := range data.Launches {
		seen[l.Launchpad] = true
	}
	var ids []string
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	e.Launchpads.Launchpads = []Pad{}
	e.Launchpads.EveryRead = true
	var part []string
	for _, id := range ids {
		p := pad(id, names[id])
		if p.Launches == 0 && len(p.Trading) == 0 {
			continue
		}
		p.ReadWhole = whole[id]
		if p.Launches > 0 && !p.ReadWhole {
			e.Launchpads.EveryRead = false
			part = append(part, p.Name)
		}
		e.Launchpads.Launchpads = append(e.Launchpads.Launchpads, p)
	}
	e.Launchpads.All = pad("all", "All launchpads")
	e.Launchpads.All.ReadWhole = e.Launchpads.EveryRead
	if len(part) > 0 {
		e.Gaps = append(e.Gaps, Gap{Part: "launchpads", What: "Not every launch of this day was read on " + strings.Join(part, ", ") +
			". Their counts are of the launches read."})
	}

	// Narratives: each named narrative's stage, warning signs and any result due
	e.Narratives.Record = record(ctx, db, "narratives", day)
	e.Narratives.Named, e.Narratives.All = []string{}, []Narrative{}
	var note *string
	if err := db.QueryRow(ctx, `select note from narrative_runs where day = $1 and ran_at < $2`, day, cut).Scan(&note); err == nil {
		e.Narratives.Checked = true
		if note != nil {
			e.Narratives.Note = *note
		}
	} else {
		var any bool
		_ = db.QueryRow(ctx, `select exists (select 1 from narrative_runs where day < $1)`, day).Scan(&any)
		if any {
			e.Gaps = append(e.Gaps, Gap{Part: "narratives", What: "The narratives were not checked on this day."})
		}
	}
	crows, err := db.Query(ctx, `select c.id, c.name, c.day::text, c.day = $1,
			coalesce((select s.to_stage from narrative_stages s where s.call_id = c.id and s.day <= $1 order by s.day desc limit 1), c.stage),
			coalesce((select s.from_stage from narrative_stages s where s.call_id = c.id and s.day = $1 limit 1), ''),
			coalesce((select array_agg(k.key order by k.key) from narrative_checks k where k.call_id = c.id and k.day = $1 and k.read and not k.holds), '{}'),
			(select o.outcome from narrative_outcomes o where o.call_id = c.id and c.day + o.days = $1 and o.computed_at < $2 order by o.days desc limit 1),
			coalesce((select o.days from narrative_outcomes o where o.call_id = c.id and c.day + o.days = $1 and o.computed_at < $2 order by o.days desc limit 1), 0)
		from narrative_calls c where c.day <= $1 and c.made_at < $2 order by c.day, c.name`, day, cut)
	if err != nil {
		return nil, err
	}
	defer crows.Close()
	for crows.Next() {
		var id int64
		var n Narrative
		var today bool
		var out []byte
		if err := crows.Scan(&id, &n.Name, &n.Named, &today, &n.Stage, &n.Changed, &n.Warnings, &out, &n.Days); err != nil {
			return nil, err
		}
		if out != nil {
			n.Outcome = json.RawMessage(out)
		}
		if today {
			e.Narratives.Named = append(e.Narratives.Named, n.Name)
		}
		e.Narratives.All = append(e.Narratives.All, n)
	}
	return e, crows.Err()
}

// Lines is the edition as written: indented JSON with a fixed field order.
func Lines(ctx context.Context, db *pgxpool.Pool, day time.Time) ([]byte, int, error) {
	e, err := Build(ctx, db, day)
	if err != nil {
		return nil, 0, err
	}
	b, err := json.MarshalIndent(e, "", " ")
	if err != nil {
		return nil, 0, err
	}
	items := len(e.Lists.Rows) + len(e.Launchpads.Launchpads) + len(e.Narratives.All)
	return append(b, '\n'), items, nil
}

// Kind makes an edition for every finished day from the first day the
// lists were saved that has none yet. It runs after the day's other
// records, whose fingerprints it holds.
var Kind = daybook.Kind{Name: Name, Ext: "json", Lines: Lines, Days: func(ctx context.Context, db *pgxpool.Pool, today time.Time) ([]time.Time, error) {
	return daybook.DaysOf(ctx, db, `select d::date from generate_series((select min((fetched_at at time zone 'UTC')::date) from list_members)::timestamp,
			($1::timestamptz at time zone 'UTC')::date - 1, interval '1 day') d
		where d::date not in (select day from day_records where kind = $2) order by 1`, today, Name)
}}
