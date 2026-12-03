// Package model reads what Half-Life stored, as of a time. Every query is
// bounded by the as_of parameter; none reads the clock (pick K4 Point-in-time
// reads, carried from meme/core/internal/digest). The same reader feeds the
// live tables and the frozen editions, so an edition rebuilt from the same
// database gives the same bytes.
package model

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/half-life/core/internal/lifetable"
)

// Querier is a pool, a connection or a transaction.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Pad is one launchpad from the launchpad map.
type Pad struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	DexIDs      []string   `json:"dex_ids"`
	CategoryIDs []string   `json:"category_ids"`
	Separable   bool       `json:"separable"`
	Note        string     `json:"note"`
	ReadAt      *time.Time `json:"read_at"`
}

// Check is one safety check at birth.
type Check struct {
	CheckID   string   `json:"check_id"`
	Outcome   string   `json:"outcome"`
	Reason    string   `json:"reason"`
	Value     *float64 `json:"value"`
	Threshold *float64 `json:"threshold"`
	Claim     string   `json:"claim"`
	Source    string   `json:"source"`
}

// PoolRef is one of a launch's pools.
type PoolRef struct {
	Address string    `json:"address"`
	DexID   string    `json:"dex_id"`
	Role    string    `json:"role"`
	At      time.Time `json:"created_at"`
}

// Event is one liquidity event.
type Event struct {
	Pool string    `json:"pool_address"`
	Tx   string    `json:"tx_signature"`
	Kind string    `json:"kind"`
	USD  float64   `json:"usd"`
	At   time.Time `json:"at"`
}

// Buy is one early buy.
type Buy struct {
	Launch int64
	Wallet string
	At     time.Time
}

// Data is everything the tables are counted from, as of AsOf.
type Data struct {
	AsOf     time.Time
	Pads     []Pad
	Launches []lifetable.Launch
	ByID     map[int64]int // launch id -> index in Launches
	Checks   map[int64][]Check
	Sectors  map[int64][]string
	Pools    map[int64][]PoolRef
	Events   map[string][]Event // by pool address
	Hashes   map[int64]map[string]string
	Buys     []Buy
	// SlotShare is the sampled share per launchpad over the last 24 hours
	// of slots before AsOf: the part of each hour the sample covered.
	SlotShare map[string]float64
}

// Load reads the database as of asOf.
func Load(ctx context.Context, q Querier, asOf time.Time) (*Data, error) {
	asOf = asOf.UTC()
	d := &Data{AsOf: asOf, ByID: map[int64]int{}, Checks: map[int64][]Check{}, Sectors: map[int64][]string{},
		Pools: map[int64][]PoolRef{}, Events: map[string][]Event{}, Hashes: map[int64]map[string]string{}, SlotShare: map[string]float64{}}

	rows, err := q.Query(ctx, `select id, name, dex_ids, category_ids, separable, note, read_at
		from launchpads order by id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p Pad
		if err := rows.Scan(&p.ID, &p.Name, &p.DexIDs, &p.CategoryIDs, &p.Separable, &p.Note, &p.ReadAt); err != nil {
			return nil, err
		}
		d.Pads = append(d.Pads, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = q.Query(ctx, `select id, launchpad_id, born_at, source,
			case when graduated_at <= $1 then graduated_at end,
			coingecko_coin_id is not null
		from launches where first_seen_at <= $1 and born_at <= $1 order by id`, asOf)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var l lifetable.Launch
		if err := rows.Scan(&l.ID, &l.Launchpad, &l.BornAt, &l.Source, &l.GraduatedAt, &l.Listed); err != nil {
			return nil, err
		}
		l.BornAt = l.BornAt.UTC()
		l.Readings = map[string]lifetable.Reading{}
		d.ByID[l.ID] = len(d.Launches)
		d.Launches = append(d.Launches, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = q.Query(ctx, `select launch_id, age, status, observed_at, reserve_usd::float8, swaps_24h, price_usd::float8, pool_address, coalesce(resp_hash, '')
		from observations where observed_at <= $1 order by launch_id, age`, asOf)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var r lifetable.Reading
		var h string
		if err := rows.Scan(&id, &r.Age, &r.Status, &r.ObservedAt, &r.ReserveUSD, &r.Swaps24h, &r.PriceUSD, &r.Pool, &h); err != nil {
			return nil, err
		}
		i, ok := d.ByID[id]
		if !ok {
			continue
		}
		d.Launches[i].Readings[r.Age] = r
		if h != "" {
			if d.Hashes[id] == nil {
				d.Hashes[id] = map[string]string{}
			}
			d.Hashes[id][r.Age] = h
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = q.Query(ctx, `select launch_id, check_id, outcome, coalesce(reason, ''), value::float8, threshold::float8, claim, source
		from birth_checks where read_at <= $1 order by launch_id, check_id`, asOf)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var c Check
		if err := rows.Scan(&id, &c.CheckID, &c.Outcome, &c.Reason, &c.Value, &c.Threshold, &c.Claim, &c.Source); err != nil {
			return nil, err
		}
		d.Checks[id] = append(d.Checks[id], c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = q.Query(ctx, `select s.launch_id, s.sector_id from launch_sectors s join launches l on l.id = s.launch_id
		where l.first_seen_at <= $1 order by 1, 2`, asOf)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var s string
		if err := rows.Scan(&id, &s); err != nil {
			return nil, err
		}
		d.Sectors[id] = append(d.Sectors[id], s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = q.Query(ctx, `select launch_id, pool_address, dex_id, role, created_at from launch_pools
		where created_at <= $1 order by launch_id, created_at`, asOf)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var p PoolRef
		if err := rows.Scan(&id, &p.Address, &p.DexID, &p.Role, &p.At); err != nil {
			return nil, err
		}
		d.Pools[id] = append(d.Pools[id], p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = q.Query(ctx, `select pool_address, tx_signature, kind, usd::float8, at from liquidity_events
		where at <= $1 order by pool_address, at`, asOf)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.Pool, &e.Tx, &e.Kind, &e.USD, &e.At); err != nil {
			return nil, err
		}
		d.Events[e.Pool] = append(d.Events[e.Pool], e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = q.Query(ctx, `select launch_id, wallet, at from early_buys where at <= $1 order by launch_id, at`, asOf)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var b Buy
		if err := rows.Scan(&b.Launch, &b.Wallet, &b.At); err != nil {
			return nil, err
		}
		d.Buys = append(d.Buys, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Sampled share over the day of slots before as_of: a slot read to its
	// end covers its hour; one read at spread pages, the pools taken over
	// the hour's estimated pools; else the minutes from the oldest pool
	// taken to the end of the hour.
	rows, err = q.Query(ctx, `select launchpad_id,
			avg(case when read_to_end then 1.0
			         when pools_estimated > 0 then least(1.0, pools_taken::float8 / pools_estimated)
			         when oldest_taken_at is null then 0.0
			         else extract(epoch from (slot_start + make_interval(mins => coalesce(slot_minutes, 60)) - oldest_taken_at)) / (60.0 * coalesce(slot_minutes, 60)) end)::float8
		from sample_slots where read_at <= $1 and slot_start > $1::timestamptz - interval '25 hours'
		group by launchpad_id order by 1`, asOf)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var s float64
		if err := rows.Scan(&id, &s); err != nil {
			return nil, err
		}
		d.SlotShare[id] = s
	}
	return d, rows.Err()
}

// Launch returns a launch by id.
func (d *Data) Launch(id int64) (lifetable.Launch, bool) {
	i, ok := d.ByID[id]
	if !ok {
		return lifetable.Launch{}, false
	}
	return d.Launches[i], true
}
