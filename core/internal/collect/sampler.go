package collect

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/lifetable"
)

// Sampler settings (F3).
const (
	PerPad      = 100 // pools kept per launchpad per hour
	MaxPages    = 10  // pages read per venue per hour at most
	CatchUp     = 3   // missed hours read again, newest first
	SampleSrc   = "megafilter"
	samplerLoop = "sampler"
)

// Taken is one pool the sampler keeps.
type Taken struct {
	Pool cg.Pool
	Pad  string
	Info *cg.TokenInfo
	Hash *string
}

// SlotRead is what reading one venue's hour found.
type SlotRead struct {
	Venue     Venue
	Start     time.Time
	Pages     int
	ReadToEnd bool
	Hashes    []string
	Pools     []cg.Pool // in the hour, newest first, one per token
}

// ReadSlot pages through a venue's pools created in [start, start+1h),
// newest first, until the answer runs out or every pad's cap could be met.
// It never asks CoinGecko to sort or filter by anything but creation time
// and venue.
func (d *Deps) ReadSlot(ctx context.Context, v Venue, start time.Time) (*SlotRead, error) {
	c := d.CG.For(samplerLoop)
	end := start.Add(time.Hour)
	out := &SlotRead{Venue: v, Start: start}
	want := PerPad * len(v.Pads)
	seen := map[string]bool{}
	full := 0
	for page := 1; page <= MaxPages; page++ {
		ps, n, r, err := c.Megafilter(ctx, cg.Window{Dex: v.Dex, From: start, To: end, Page: page})
		if err != nil {
			return out, err
		}
		out.Pages = page
		if h := hashOf(r); h != nil {
			out.Hashes = append(out.Hashes, *h)
		}
		if page == 1 {
			full = n
		}
		older := false
		for _, p := range ps {
			if p.CreatedAt == nil || p.Dex != "" && p.Dex != v.Dex {
				continue
			}
			if p.CreatedAt.Before(start) {
				older = true
				continue
			}
			if !p.CreatedAt.Before(end) || seen[p.BaseMint] {
				continue
			}
			seen[p.BaseMint] = true
			out.Pools = append(out.Pools, p)
		}
		if n == 0 || n < full || older {
			out.ReadToEnd = true
			break
		}
		if len(out.Pools) >= want {
			break
		}
	}
	sort.SliceStable(out.Pools, func(i, j int) bool { return out.Pools[i].CreatedAt.After(*out.Pools[j].CreatedAt) })
	return out, nil
}

// Sample reads the hours that ended before now and are not read yet, for
// every venue, and stores what it keeps. It is safe to run twice.
func (d *Deps) Sample(ctx context.Context) error {
	// an hour is read from ten past the next hour, so its last pools are
	// indexed
	last := d.now().Add(-10 * time.Minute).Truncate(time.Hour).Add(-time.Hour)
	var errs []string
	for _, v := range Venues() {
		for i := 0; i < CatchUp; i++ {
			slot := last.Add(-time.Duration(i) * time.Hour)
			done, err := d.slotDone(ctx, v, slot)
			if err != nil {
				return err
			}
			if done {
				continue
			}
			if err := d.sampleSlot(ctx, v, slot); err != nil {
				if stopping(err) {
					return err
				}
				errs = append(errs, fmt.Sprintf("%s %s: %v", v.Dex, slot.Format("15:04"), err))
			}
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

func (d *Deps) slotDone(ctx context.Context, v Venue, slot time.Time) (bool, error) {
	var n int
	err := d.DB.QueryRow(ctx, `select count(*) from sample_slots where slot_start = $1 and source = $2 and launchpad_id = any($3)`,
		slot, SampleSrc, padIDs(v)).Scan(&n)
	return n >= len(v.Pads), err
}

func padIDs(v Venue) []string {
	var out []string
	for _, p := range v.Pads {
		out = append(out, p.ID)
	}
	return out
}

func (d *Deps) sampleSlot(ctx context.Context, v Venue, slot time.Time) error {
	sr, err := d.ReadSlot(ctx, v, slot)
	if err != nil {
		return err
	}
	taken, capped, err := d.assign(ctx, sr)
	if err != nil && !stopping(err) {
		return err
	}
	if err != nil {
		// the ceiling or the switch stopped the token reads: keep nothing
		// from this hour, so it is read again whole
		return err
	}
	return d.saveSlot(ctx, sr, taken, capped)
}

// assign gives each pool its launchpad (reading token info on a shared
// venue) and keeps the newest PerPad per pad. capped says which pads hit
// the cap, so the hour was not covered to its start.
func (d *Deps) assign(ctx context.Context, sr *SlotRead) ([]Taken, map[string]bool, error) {
	count := map[string]int{}
	capped := map[string]bool{}
	var out []Taken
	c := d.CG.For(samplerLoop)
	for _, p := range sr.Pools {
		t := Taken{Pool: p}
		if len(sr.Venue.Pads) > 1 {
			info, r, err := c.TokenInfo(ctx, p.BaseMint)
			if err != nil {
				if stopping(err) {
					return nil, nil, err
				}
				continue // cannot tell the pad apart; not taken
			}
			t.Info, t.Hash = info, hashOf(r)
			t.Pad = sr.Venue.Assign(info.Categories)
		} else {
			t.Pad = sr.Venue.Pads[0].ID
		}
		if t.Pad == "" {
			continue
		}
		if count[t.Pad] >= PerPad {
			capped[t.Pad] = true
			continue
		}
		count[t.Pad]++
		out = append(out, t)
	}
	return out, capped, nil
}

func (d *Deps) saveSlot(ctx context.Context, sr *SlotRead, taken []Taken, capped map[string]bool) error {
	at := d.now()
	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	oldest := map[string]time.Time{}
	n := map[string]int{}
	var birthHash *string
	if len(sr.Hashes) > 0 {
		birthHash = &sr.Hashes[0]
	}
	for _, t := range taken {
		p := t.Pool
		born := p.CreatedAt.UTC()
		if o, ok := oldest[t.Pad]; !ok || born.Before(o) {
			oldest[t.Pad] = born
		}
		name, symbol := p.Name, cg.Symbol(p.Name)
		var coin *string
		var infoAt *time.Time
		if t.Info != nil {
			if t.Info.Name != "" {
				name = t.Info.Name
			}
			if t.Info.Symbol != "" {
				symbol = t.Info.Symbol
			}
			if t.Info.CoinGeckoID != "" {
				coin = &t.Info.CoinGeckoID
			}
			infoAt = &at
		}
		var id int64
		err := tx.QueryRow(ctx, `insert into launches (base_mint, launchpad_id, first_pool, current_pool, born_at, slot_start, source,
				name, symbol, coingecko_coin_id, first_seen_at, birth_resp_hash, info_read_at)
			values ($1, $2, $3, $3, $4, $5, 'sampler', $6, $7, $8, $9, $10, $11)
			on conflict (base_mint) do nothing returning id`,
			p.BaseMint, t.Pad, p.Address, born, sr.Start, name, symbol, coin, at, birthHash, infoAt).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // already sampled
		}
		if err != nil {
			return err
		}
		n[t.Pad]++
		if _, err := tx.Exec(ctx, `insert into launch_pools (launch_id, pool_address, dex_id, role, created_at) values ($1, $2, $3, 'first', $4)
			on conflict do nothing`, id, p.Address, sr.Venue.Dex, born); err != nil {
			return err
		}
		for _, a := range lifetable.Ages {
			if _, err := tx.Exec(ctx, `insert into observations (launch_id, age, due_at, pool_address) values ($1, $2, $3, $4)
				on conflict do nothing`, id, a.Key, born.Add(a.Dur), p.Address); err != nil {
				return err
			}
		}
		if t.Info != nil {
			if err := saveSectors(ctx, tx, id, t.Info.Categories); err != nil {
				return err
			}
		}
	}
	for _, pad := range sr.Venue.Pads {
		var old *time.Time
		if o, ok := oldest[pad.ID]; ok {
			old = &o
		}
		end := sr.ReadToEnd && !capped[pad.ID]
		if _, err := tx.Exec(ctx, `insert into sample_slots (launchpad_id, slot_start, source, pages_read, pools_taken, read_to_end, oldest_taken_at, resp_hashes, read_at)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			on conflict (launchpad_id, slot_start, source) do update set pages_read = excluded.pages_read, pools_taken = sample_slots.pools_taken + excluded.pools_taken,
				read_to_end = excluded.read_to_end, oldest_taken_at = excluded.oldest_taken_at, resp_hashes = excluded.resp_hashes, read_at = excluded.read_at`,
			pad.ID, sr.Start, SampleSrc, sr.Pages, n[pad.ID], end, old, orEmpty(sr.Hashes), at); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// saveSectors files a launch under every kept sector its categories name.
func saveSectors(ctx context.Context, q execer, id int64, cats []string) error {
	for _, s := range Sectors {
		for _, c := range cats {
			if containsStr(s.Cats, c) {
				if _, err := q.Exec(ctx, `insert into launch_sectors (launch_id, sector_id) values ($1, $2) on conflict do nothing`, id, s.ID); err != nil {
					return err
				}
				break
			}
		}
	}
	return nil
}

func containsStr(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
