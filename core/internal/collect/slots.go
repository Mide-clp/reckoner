package collect

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/lifetable"
)

// Discovery settings.
const (
	// SlotLen is discovery's unit. Half an hour, read from 10 minutes
	// after it ends, stores every launch about 40 to 45 minutes after its
	// birth: before its 1-hour reading's window opens at 54 minutes.
	SlotLen = 30 * time.Minute
	// WholePages is how many pages a slot may hold and still be read as one
	// window; a busier slot is read in shorter windows of about PartPages
	// pages each, so no read goes deep into a long list.
	WholePages   = 8
	PartPages    = 6
	WindowPages  = 30  // pages read in one window at most
	SlotPages    = 160 // pages read for one venue's slot at most
	CatchUp      = 12  // missed slots read again, newest first (6 hours)
	SampleSrc    = "megafilter"
	discoverLoop = "discovery"
)

// Taken is one pool the sampler keeps.
type Taken struct {
	Pool cg.Pool
	Pad  string
	Info *cg.TokenInfo
	Hash *string
}

// SlotRead is what reading one venue's slot found.
type SlotRead struct {
	Venue     Venue
	Start     time.Time
	Pages     int
	ReadToEnd bool // every window of the slot was read to its end
	Estimated int  // the slot's pools on the venue: a count when read to the end
	Hashes    []string
	Pools     []cg.Pool // in the slot, newest first, one per token
	assigned  map[string]int
}

// ReadSlot reads every pool a venue created in [start, start+SlotLen),
// newest first. A quiet slot is one window. A busy one (pump.fun makes
// about 850 pools in half an hour, 20 to a page) is cut into shorter
// windows by the pace of its first page, and each window is read to its
// end. It never asks CoinGecko to sort or filter by anything but creation
// time and venue.
func (d *Deps) ReadSlot(ctx context.Context, v Venue, start time.Time) (*SlotRead, error) {
	c := d.CG.For(discoverLoop)
	end := start.Add(SlotLen)
	out := &SlotRead{Venue: v, Start: start}
	seen := map[string]bool{}
	// page reads page n of [from, to). older says the page reached pools
	// created before from, so the window is read to its end; oldest is the
	// creation time of the page's oldest pool.
	page := func(from, to time.Time, n int) (older bool, size int, oldest time.Time, err error) {
		// the age bounds are worked out when the page is asked, so a long
		// read does not let the window slide
		ps, size, r, err := c.Megafilter(ctx, cg.Window{Dex: v.Dex, From: from, To: to, Page: n}, d.now())
		if err != nil {
			return false, 0, oldest, err
		}
		out.Pages++
		if h := hashOf(r); h != nil {
			out.Hashes = append(out.Hashes, *h)
		}
		for _, p := range ps {
			if p.CreatedAt == nil || p.Dex != "" && p.Dex != v.Dex {
				continue
			}
			t := *p.CreatedAt
			if oldest.IsZero() || t.Before(oldest) {
				oldest = t
			}
			if t.Before(from) {
				older = true
			}
			if t.Before(start) || !t.Before(end) || seen[p.BaseMint] {
				continue
			}
			seen[p.BaseMint] = true
			out.Pools = append(out.Pools, p)
		}
		return older, size, oldest, nil
	}
	// window reads [from, to) from page first to its end
	window := func(from, to time.Time, first int) (bool, error) {
		for n := first; n <= WindowPages && out.Pages < SlotPages; n++ {
			older, size, _, err := page(from, to, n)
			if err != nil {
				return false, err
			}
			if size < cg.PageSize || older {
				return true, nil
			}
		}
		return false, nil
	}

	older, size, oldest, err := page(start, end, 1)
	if err != nil {
		return out, err
	}
	switch {
	case size < cg.PageSize || older:
		out.ReadToEnd = true
	default:
		// pages the slot holds, at the pace of its first page
		pages := float64(WholePages + 1)
		if span := end.Sub(oldest); span > 0 {
			pages = float64(SlotLen) / float64(span)
		}
		if pages <= WholePages {
			if out.ReadToEnd, err = window(start, end, 2); err != nil {
				return out, err
			}
			break
		}
		k := int(math.Ceil(pages / PartPages))
		part := SlotLen / time.Duration(k)
		out.ReadToEnd = true
		for j := 0; j < k; j++ {
			to := end.Add(-part * time.Duration(j))
			from := to.Add(-part)
			if j == k-1 {
				from = start
			}
			done, err := window(from, to, 1)
			if err != nil {
				return out, err
			}
			out.ReadToEnd = out.ReadToEnd && done
		}
	}
	out.Estimated = len(out.Pools)
	sortPools(out.Pools)
	return out, nil
}

func sortPools(ps []cg.Pool) {
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].CreatedAt.After(*ps[j].CreatedAt) })
}

// Discover reads the slots that ended before now and are not read yet, for
// every venue, and stores every launch in them. It is safe to run twice.
func (d *Deps) Discover(ctx context.Context) error {
	// the launchpad list as the daily read (or a one-off run) left it
	if err := d.RefreshPads(ctx); err != nil {
		return err
	}
	// a slot is read from 10 minutes after it ends, so its last pools are
	// indexed
	last := d.now().Add(-10 * time.Minute).Truncate(SlotLen).Add(-SlotLen)
	var errs []string
	for _, v := range Venues() {
		for i := 0; i < CatchUp; i++ {
			slot := last.Add(-time.Duration(i) * SlotLen)
			done, err := d.slotDone(ctx, v, slot)
			if err != nil {
				return err
			}
			if done {
				continue
			}
			if err := d.readSlot(ctx, v, slot); err != nil {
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
	// a half-hour already read as part of an hour slot (before 3 Dec) is done
	err := d.DB.QueryRow(ctx, `select count(distinct launchpad_id) from read_slots where source = $2 and launchpad_id = any($3)
		and (slot_start = $1 or (slot_start = date_trunc('hour', $1::timestamptz) and coalesce(slot_minutes, 60) = 60))`,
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

func (d *Deps) readSlot(ctx context.Context, v Venue, slot time.Time) error {
	sr, err := d.ReadSlot(ctx, v, slot)
	if err != nil {
		return err
	}
	if !sr.ReadToEnd {
		// a slot not read to its end is not stored: it is read again whole,
		// so no half hour is kept with launches missing
		return fmt.Errorf("the slot holds more than %d pages", SlotPages)
	}
	taken, err := d.assign(ctx, sr)
	if err != nil {
		// the ceiling or the switch stopped the reads: keep nothing from
		// this slot, so it is read again whole
		return err
	}
	if err := d.saveSlot(ctx, sr, taken); err != nil {
		return err
	}
	// the first half hour read whole is where the full record starts
	_, err = d.DB.Exec(ctx, `update collect_state set full_read_from = $1 where full_read_from is null`, slot)
	return err
}

// assign gives each pool its launchpad: by the account it names on Solana
// on a shared venue, by its mint, or by its token's groups.
func (d *Deps) assign(ctx context.Context, sr *SlotRead) ([]Taken, error) {
	assigned := map[string]int{}
	var out []Taken
	c := d.CG.For(discoverLoop)
	var keys map[string]string
	_, keyed := Keyed[sr.Venue.Dex]
	split := keyed && len(sr.Venue.Pads) > 1
	if split {
		var err error
		if keys, err = d.poolKeys(ctx, sr.Venue.Dex, sr.Pools); err != nil {
			return nil, err
		}
	}
	for _, p := range sr.Pools {
		t := Taken{Pool: p}
		if split {
			// told apart on Solana by the account the pool names
			k, ok := keys[p.Address]
			t.Pad = sr.Venue.KeyPad(k, ok)
		} else if len(sr.Venue.Pads) > 1 && sr.Venue.BySuffix() {
			// told apart by the mint; token info comes later (Births)
			t.Pad = sr.Venue.Assign(p.BaseMint, nil)
		} else if len(sr.Venue.Pads) > 1 {
			info, r, err := c.TokenInfo(ctx, p.BaseMint)
			if err != nil {
				if stopping(err) {
					return nil, err
				}
				continue // cannot tell the pad apart; not taken
			}
			t.Info, t.Hash = info, hashOf(r)
			t.Pad = sr.Venue.Assign(p.BaseMint, info.Categories)
		} else {
			t.Pad = sr.Venue.Pads[0].ID
		}
		if t.Pad == "" {
			continue
		}
		assigned[t.Pad]++
		out = append(out, t)
	}
	sr.assigned = assigned
	return out, nil
}

func (d *Deps) saveSlot(ctx context.Context, sr *SlotRead, taken []Taken) error {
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
				name, symbol, coingecko_coin_id, first_seen_at, birth_resp_hash, info_read_at, listed_at)
			values ($1, $2, $3, $3, $4, $5, 'discovery', $6, $7, $8, $9, $10, $11, case when $8::text is not null then $9::timestamptz end)
			on conflict (base_mint) do nothing returning id`,
			p.BaseMint, t.Pad, p.Address, born, sr.Start, name, symbol, coin, at, birthHash, infoAt).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // already stored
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
			if err := saveSectors(ctx, tx, id, t.Info.Categories, at); err != nil {
				return err
			}
		}
	}
	for _, pad := range sr.Venue.Pads {
		var old *time.Time
		if o, ok := oldest[pad.ID]; ok {
			old = &o
		}
		end := sr.ReadToEnd
		est := padEstimate(sr, pad.ID)
		if _, err := tx.Exec(ctx, `insert into read_slots (launchpad_id, slot_start, source, pages_read, pools_taken, read_to_end, oldest_taken_at, resp_hashes, read_at, pools_estimated, slot_minutes)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			on conflict (launchpad_id, slot_start, source) do update set pages_read = excluded.pages_read, pools_taken = read_slots.pools_taken + excluded.pools_taken,
				read_to_end = excluded.read_to_end, oldest_taken_at = excluded.oldest_taken_at, resp_hashes = excluded.resp_hashes, read_at = excluded.read_at,
				pools_estimated = excluded.pools_estimated`,
			pad.ID, sr.Start, SampleSrc, sr.Pages, n[pad.ID], end, old, orEmpty(sr.Hashes), at, est, int(SlotLen/time.Minute)); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// saveSectors files a launch under every kept sector its categories name,
// read at at.
func saveSectors(ctx context.Context, q execer, id int64, cats []string, at time.Time) error {
	for _, s := range Sectors {
		for _, c := range cats {
			if containsStr(s.Cats, c) {
				if _, err := q.Exec(ctx, `insert into launch_sectors (launch_id, sector_id, read_at) values ($1, $2, $3) on conflict do nothing`, id, s.ID, at); err != nil {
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

// padEstimate is pad's share of the venue's estimated hour, split by how
// the pools read were assigned; nil when there is no estimate.
func padEstimate(sr *SlotRead, pad string) *int {
	if sr.Estimated <= 0 {
		return nil
	}
	if len(sr.Venue.Pads) == 1 {
		e := sr.Estimated
		return &e
	}
	all := 0
	for _, n := range sr.assigned {
		all += n
	}
	if all == 0 {
		return nil
	}
	e := int(math.Round(float64(sr.Estimated) * float64(sr.assigned[pad]) / float64(all)))
	return &e
}
