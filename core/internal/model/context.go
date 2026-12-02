package model

import (
	"context"
	"time"
)

// SectorDef is one kept Solana sector.
type SectorDef struct {
	ID          string
	Name        string
	CategoryIDs []string
}

// CatSnap is one sector's daily market value.
type CatSnap struct {
	Day       time.Time
	Sector    string
	Name      string
	MarketCap float64
	Volume    float64
	Hash      string
}

// MoodDay is one day of market mood.
type MoodDay struct {
	Day       time.Time `json:"day"`
	FearGreed *int      `json:"fear_greed"`
	SolUSD    *float64  `json:"sol_usd"`
	SolChange *float64  `json:"sol_change_7d"`
	NewPools  *int      `json:"new_pools"`
	Hashes    []string  `json:"-"`
}

// Context is what the market looked like, as of a time.
type Context struct {
	Sectors []SectorDef
	Snaps   []CatSnap
	Mood    []MoodDay
}

// LoadContext reads sectors, category snapshots and mood as of asOf.
func LoadContext(ctx context.Context, q Querier, asOf time.Time) (*Context, error) {
	c := &Context{}
	rows, err := q.Query(ctx, `select id, name, category_ids from sectors order by id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var s SectorDef
		if err := rows.Scan(&s.ID, &s.Name, &s.CategoryIDs); err != nil {
			return nil, err
		}
		c.Sectors = append(c.Sectors, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = q.Query(ctx, `select day, category_id, name, coalesce(market_cap, 0)::float8, coalesce(volume_24h, 0)::float8, coalesce(resp_hash, '')
		from category_snapshots where taken_at <= $1 order by day, category_id`, asOf)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var s CatSnap
		if err := rows.Scan(&s.Day, &s.Sector, &s.Name, &s.MarketCap, &s.Volume, &s.Hash); err != nil {
			return nil, err
		}
		c.Snaps = append(c.Snaps, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = q.Query(ctx, `select day, fear_greed, sol_usd::float8, sol_change_7d::float8, new_pools, resp_hashes
		from market_mood where day <= $1::timestamptz::date order by day`, asOf)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var m MoodDay
		if err := rows.Scan(&m.Day, &m.FearGreed, &m.SolUSD, &m.SolChange, &m.NewPools, &m.Hashes); err != nil {
			return nil, err
		}
		c.Mood = append(c.Mood, m)
	}
	return c, rows.Err()
}
