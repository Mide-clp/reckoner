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

// Sampler settings (F3).
const (
	PerPad   = 100 // pools kept per launchpad per hour
	MaxPages = 10  // pages read per venue per slot at most
	// SlotLen is the sampler's unit. Half an hour, read from 10 minutes
	// after it ends, stores every launch about 40 to 45 minutes after its
	// birth: before its 1-hour reading's window opens at 54 minutes.
	SlotLen     = 30 * time.Minute
	PerSlot     = PerPad * int(SlotLen) / int(time.Hour)
	CatchUp     = 6 // missed slots read again, newest first (3 hours)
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

// SlotRead is what reading one venue's slot found.
type SlotRead struct {
	Venue     Venue
	Start     time.Time
	Pages     int
	ReadToEnd bool
	Spread    bool // pages were read spread across the slot, not from its end
	Estimated int  // the slot's pools on the venue: counted when read to the end, else estimated from the pages read
	Hashes    []string
	Pools     []cg.Pool // in the slot, newest first, one per token
	assigned  map[string]int
}

// mark is where a page read ends: page N's oldest pool was created at T.
type mark struct {
	N float64
	T time.Time
}

// pageAt is the (fractional) page at which pools created at t are listed,
// fitted from the pages read so far: between the two marks around t, or
// at the pace of the nearest two.
func pageAt(t time.Time, ms []mark) float64 {
	if len(ms) == 1 {
		return ms[0].N
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].N < ms[j].N })
	a, b := ms[0], ms[1]
	for i := 0; i+1 < len(ms); i++ {
		a, b = ms[i], ms[i+1]
		if !t.After(a.T) && !t.Before(b.T) {
			break
		}
	}
	if t.Before(ms[len(ms)-1].T) {
		a, b = ms[len(ms)-2], ms[len(ms)-1]
	}
	if t.After(ms[0].T) {
		a, b = ms[0], ms[1]
	}
	span := a.T.Sub(b.T).Seconds()
	if span <= 0 {
		return b.N
	}
	return a.N + (b.N-a.N)*a.T.Sub(t).Seconds()/span
}

// ReadSlot reads a venue's pools created in [start, start+SlotLen). A
// quiet slot is read newest first to its end. A busy one (pump.fun makes
// about 2,400 pools an hour, 20 to a page) is read at pages spread evenly
// across it, each placed from the pace of the pages read before it, so the
// sample is not the slot's last minutes. It never asks CoinGecko to sort
// or filter by anything but creation time and venue.
func (d *Deps) ReadSlot(ctx context.Context, v Venue, start time.Time) (*SlotRead, error) {
	c := d.CG.For(samplerLoop)
	end := start.Add(SlotLen)
	out := &SlotRead{Venue: v, Start: start}
	want := PerSlot * len(v.Pads)
	seen := map[string]bool{}
	now := d.now()
	read := map[int]bool{}
	// page 0 ends at the slot's end: the megafilter's first page starts there
	ms := []mark{{0, end}}
	page := func(n int) (older bool, size int, err error) {
		ps, size, r, err := c.Megafilter(ctx, cg.Window{Dex: v.Dex, From: start, To: end, Page: n}, now)
		if err != nil {
			return false, 0, err
		}
		read[n] = true
		out.Pages++
		if h := hashOf(r); h != nil {
			out.Hashes = append(out.Hashes, *h)
		}
		var oldest time.Time
		for _, p := range ps {
			if p.CreatedAt == nil || p.Dex != "" && p.Dex != v.Dex {
				continue
			}
			t := *p.CreatedAt
			if oldest.IsZero() || t.Before(oldest) {
				oldest = t
			}
			if t.Before(start) {
				older = true
				continue
			}
			if !t.Before(end) || seen[p.BaseMint] {
				continue
			}
			seen[p.BaseMint] = true
			out.Pools = append(out.Pools, p)
		}
		if size == cg.PageSize && !oldest.IsZero() {
			ms = append(ms, mark{float64(n), oldest})
		}
		return older, size, nil
	}

	older, size, err := page(1)
	if err != nil {
		return out, err
	}
	if size < cg.PageSize || older {
		out.ReadToEnd, out.Estimated = true, len(out.Pools)
		sortPools(out.Pools)
		return out, nil
	}
	toStart := pageAt(start, append([]mark(nil), ms...))
	if math.Ceil(toStart) <= float64(min(MaxPages, want/cg.PageSize+1)) {
		// few enough pages to read the slot to its end
		for n := 2; n <= MaxPages; n++ {
			older, size, err := page(n)
			if err != nil {
				return out, err
			}
			if size < cg.PageSize || older {
				out.ReadToEnd = true
				break
			}
		}
		if out.ReadToEnd {
			out.Estimated = len(out.Pools)
		}
	} else {
		out.Spread = true
		k := min((want+cg.PageSize-1)/cg.PageSize, MaxPages-1)
		part := SlotLen / time.Duration(k)
		for j := 0; j < k; j++ {
			t := end.Add(-part*time.Duration(j) - part/2)
			n := max(1, int(math.Round(pageAt(t, append([]mark(nil), ms...))+0.5)))
			if read[n] {
				continue
			}
			if _, size, err := page(n); err != nil {
				return out, err
			} else if size == 0 {
				break
			}
		}
	}
	if out.Estimated == 0 {
		out.Estimated = int(math.Round(pageAt(start, append([]mark(nil), ms...)) * cg.PageSize))
	}
	sortPools(out.Pools)
	return out, nil
}

func sortPools(ps []cg.Pool) {
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].CreatedAt.After(*ps[j].CreatedAt) })
}

// Sample reads the slots that ended before now and are not read yet, for
// every venue, and stores what it keeps. It is safe to run twice.
func (d *Deps) Sample(ctx context.Context) error {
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
	assigned := map[string]int{}
	var out []Taken
	c := d.CG.For(samplerLoop)
	var keys map[string]string
	_, keyed := Keyed[sr.Venue.Dex]
	split := keyed && len(sr.Venue.Pads) > 1
	if split {
		var err error
		if keys, err = d.poolKeys(ctx, sr.Venue.Dex, sr.Pools); err != nil {
			return nil, nil, err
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
					return nil, nil, err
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
		if count[t.Pad] >= PerSlot {
			capped[t.Pad] = true
			continue
		}
		count[t.Pad]++
		out = append(out, t)
	}
	sr.assigned = assigned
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
				name, symbol, coingecko_coin_id, first_seen_at, birth_resp_hash, info_read_at, listed_at)
			values ($1, $2, $3, $3, $4, $5, 'sampler', $6, $7, $8, $9, $10, $11, case when $8::text is not null then $9::timestamptz end)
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
		end := sr.ReadToEnd && !capped[pad.ID]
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
