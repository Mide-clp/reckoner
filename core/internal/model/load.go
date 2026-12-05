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
	// ReadAt is when the check was read: when the launch was sampled, from
	// ten minutes to two hours after its birth (review finding 18)
	ReadAt time.Time `json:"read_at"`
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
	// EventsRead is when each pool's liquidity events were last read by
	// AsOf (from event_reads; for pools read before that log, the newest
	// event seen)
	EventsRead map[string]time.Time
	Hashes     map[int64]map[string]string
	Buys       []Buy
	// Slots are the sampler's slots read by AsOf, oldest first.
	Slots []Slot
}

// Slot is one launchpad's sampler slot: what was taken and how much of the
// slot's births it covers.
type Slot struct {
	Pad       string
	Start     time.Time
	Minutes   int
	Taken     int
	Estimated *int // the slot's births on the venue's share for the pad; nil before 3 Dec 2026
	ReadToEnd bool
	Oldest    *time.Time
}

// Coverage is the part of the slot's births the sample holds: all of it
// when read to its end; taken over estimated when estimated; else the
// minutes from the oldest pool taken to the slot's end.
func (s Slot) Coverage() float64 {
	switch {
	case s.ReadToEnd:
		return 1
	case s.Estimated != nil && *s.Estimated > 0:
		return min(1, float64(s.Taken)/float64(*s.Estimated))
	case s.Oldest == nil:
		return 0
	}
	end := s.Start.Add(time.Duration(s.Minutes) * time.Minute)
	return max(0, min(1, end.Sub(*s.Oldest).Minutes()/float64(s.Minutes)))
}

// Births is the slot's estimated births for the pad.
func (s Slot) Births() float64 {
	switch {
	case s.ReadToEnd:
		return float64(s.Taken)
	case s.Estimated != nil && *s.Estimated > 0:
		return float64(*s.Estimated)
	}
	if c := s.Coverage(); c > 0 {
		return float64(s.Taken) / c
	}
	return 0
}

// Load reads the database as of asOf.
func Load(ctx context.Context, q Querier, asOf time.Time) (*Data, error) {
	asOf = asOf.UTC()
	d := &Data{AsOf: asOf, ByID: map[int64]int{}, Checks: map[int64][]Check{}, Sectors: map[int64][]string{},
		Pools: map[int64][]PoolRef{}, Events: map[string][]Event{}, EventsRead: map[string]time.Time{}, Hashes: map[int64]map[string]string{}}

	// a launchpad found on CoinGecko's list or on Solana counts once a
	// token of it was read; How it works lists the rest
	rows, err := q.Query(ctx, `select id, name, dex_ids, category_ids, separable, note, read_at
		from launchpads p where coalesce(p.origin, 'configured') = 'configured'
			or exists (select 1 from launches l where l.launchpad_id = p.id and l.first_seen_at <= $1)
		order by id`, asOf)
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
			coingecko_coin_id is not null and coalesce(listed_at, info_read_at, first_seen_at) <= $1,
			base_mint, first_pool
		from launches where first_seen_at <= $1 and born_at <= $1 order by id`, asOf)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var l lifetable.Launch
		if err := rows.Scan(&l.ID, &l.Launchpad, &l.BornAt, &l.Source, &l.GraduatedAt, &l.Listed, &l.BaseMint, &l.FirstPool); err != nil {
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

	rows, err = q.Query(ctx, `select launch_id, check_id, outcome, coalesce(reason, ''), value::float8, threshold::float8, claim, source, read_at
		from birth_checks where read_at <= $1 order by launch_id, check_id`, asOf)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var c Check
		if err := rows.Scan(&id, &c.CheckID, &c.Outcome, &c.Reason, &c.Value, &c.Threshold, &c.Claim, &c.Source, &c.ReadAt); err != nil {
			return nil, err
		}
		d.Checks[id] = append(d.Checks[id], c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = q.Query(ctx, `select s.launch_id, s.sector_id from launch_sectors s join launches l on l.id = s.launch_id
		where l.first_seen_at <= $1 and coalesce(s.read_at, l.first_seen_at) <= $1
			-- only sectors read when sampled: the 7-day re-read reaches survivors
			-- only, and would lift a sector's survival (it serves listing)
			and coalesce(s.read_at, l.first_seen_at) < l.born_at + interval '7 days'
		order by 1, 2`, asOf)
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

	rows, err = q.Query(ctx, `select pool_address, tx_signature, kind, usd::float8, at, coalesce(read_at, at) from liquidity_events
		where coalesce(read_at, at) <= $1 order by pool_address, at`, asOf)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var e Event
		var read time.Time
		if err := rows.Scan(&e.Pool, &e.Tx, &e.Kind, &e.USD, &e.At, &read); err != nil {
			return nil, err
		}
		d.Events[e.Pool] = append(d.Events[e.Pool], e)
		if read.After(d.EventsRead[e.Pool]) {
			d.EventsRead[e.Pool] = read.UTC()
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = q.Query(ctx, `select pool_address, max(read_at) from event_reads where read_at <= $1 group by 1`, asOf)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p string
		var at time.Time
		if err := rows.Scan(&p, &at); err != nil {
			return nil, err
		}
		if at.After(d.EventsRead[p]) {
			d.EventsRead[p] = at.UTC()
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = q.Query(ctx, `select launch_id, wallet, at from early_buys where coalesce(read_at, at) <= $1 order by launch_id, at`, asOf)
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

	// The sampler's slots read by as_of; shares and births are counted per
	// cohort in publish.
	rows, err = q.Query(ctx, `select launchpad_id, slot_start, coalesce(slot_minutes, 60), pools_taken, pools_estimated, read_to_end, oldest_taken_at
		from read_slots where read_at <= $1 order by slot_start, launchpad_id`, asOf)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var s Slot
		if err := rows.Scan(&s.Pad, &s.Start, &s.Minutes, &s.Taken, &s.Estimated, &s.ReadToEnd, &s.Oldest); err != nil {
			return nil, err
		}
		s.Start = s.Start.UTC()
		d.Slots = append(d.Slots, s)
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
