package api

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/reckoner/core/internal/lifetable"
	"github.com/mide-clp/reckoner/core/internal/publish"
	"github.com/mide-clp/reckoner/core/internal/reportcard"
)

// Launchpads compared, and one launchpad in depth. Every share is sent as
// k of n with its range (lifetable.NewShare), so a page never works one out.

const (
	padsTTL = 5 * time.Minute
	// padsWarm is how often every launchpad's page is counted ahead of readers
	padsWarm = 15 * time.Minute
	// BigWorth and HugeWorth are the two lines a token's worth (its price
	// times every token that exists) is counted against.
	BigWorth  = 14e6
	HugeWorth = 140e6
	// ratioAfter: "1 in N launches" is given once this long has been read
	// in full, since few tokens grow large in their first days.
	ratioAfter = 14 * 24 * time.Hour
)

// worthLines are the lines "how far its new tokens got" counts.
var worthLines = []float64{100e3, 1e6, BigWorth, HugeWorth}

// A token's worth is counted only from a pool that holds WorthFloor or
// more, and only when it is at most WorthPerPool times that pool's money:
// a worth far past what its pool could ever pay out comes from a supply
// figure no one can sell into, not from the market. The pool must also
// have had WorthBuyers or more buyers that day: a pool no one trades can
// carry any price.
const (
	WorthFloor   = 10000
	WorthPerPool = 1000
	WorthBuyers  = 50
)

// worthPools is the daily census with fdv_usd left empty where the worth
// does not count.
var worthPools = fmt.Sprintf(`(select day, pool, base_mint, name, created_at, reserve_usd,
	case when reserve_usd >= %d and fdv_usd <= %d * reserve_usd and buyers_24h >= %d then fdv_usd end fdv_usd from panel_pools)`, WorthFloor, WorthPerPool, WorthBuyers)

// padWhat is one line on what a launchpad is, and its own site, for the
// launchpads that have a plain answer.
var padWhat = map[string][2]string{
	"pump-fun":          {"Tokens launch on a bonding curve on pump.fun and move to PumpSwap once the curve is bought out.", "https://pump.fun"},
	"letsbonk":          {"Tokens launch on LetsBonk's own curve and move to Raydium.", "https://letsbonk.fun"},
	"meteora-dbc":       {"A bonding curve program by Meteora that many launch sites use. Its tokens move to Meteora's open pools.", "https://www.meteora.ag"},
	"raydium-launchlab": {"Raydium's launch program, used by Raydium's own site and by others. Its tokens move to Raydium.", "https://raydium.io/launchpad/"},
	"bags-fm":           {"Tokens launch on Bags, a launch site with its own venue.", "https://bags.fm"},
}

// handChecked names the launchpads whose moves to an open pool were opened by
// hand and found to be real moves. Until a launchpad with an unusual rate is
// checked, its moves are not shown.
//
// Meteora DBC and Bags: for 20 moved tokens of each, both accounts were read
// from Solana. Every one had its curve pool under the DBC program and a
// separate open pool under Meteora's DAMM v2 program. Each pool held the
// token's mint.
var handChecked = map[string]bool{"meteora-dbc": true, "bags-fm": true}

// unusualMoved is the share of moved tokens above which a launchpad's
// moves wait for a hand check.
const unusualMoved = 0.5

type padRow struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Parent string `json:"parent,omitempty"`
	// LaunchesYesterday is a count of a whole day, every launch read;
	// FirstCountOn says when the first such count comes
	LaunchesYesterday *int             `json:"launches_yesterday"`
	FirstCountOn      string           `json:"first_count_on,omitempty"`
	Launches          int              `json:"launches"`
	Moved             *lifetable.Share `json:"moved"`
	Trading1d         *padShare        `json:"trading_1d"`
	Trading7d         *padShare        `json:"trading_7d"`
	Worth14m          int              `json:"worth_14m"`
	TrendingK         int              `json:"trending_k"`
	TrendingTotal     int              `json:"trending_total"`
	CreatorOver10     lifetable.Share  `json:"creator_over_10"`
	KeptPower         lifetable.Share  `json:"kept_power"`
	Quiet             bool             `json:"quiet"`
	// what the middle token's pool holds at its 1-hour check: a launchpad whose
	// pools start above a line passes more of them over it
	FirstPool *float64   `json:"first_pool_usd"`
	Curve     []padShare `json:"curve"`
}

// padShare is a share at one age. Weighted marks the all-launchpads share
// of a week read in part: the launchpads' shares weighted by their
// launches, so it is not k over n.
type padShare struct {
	Age string `json:"age"`
	lifetable.Share
	Weighted bool   `json:"weighted,omitempty"`
	NotYet   int    `json:"not_yet"`
	FirstOn  string `json:"first_on,omitempty"`
}

// padCache keeps each launchpad answer by key. An answer older than
// padsTTL is still served at once and counted again behind the reader, and
// KeepPadsWarm counts every launchpad's page ahead of time, so no reader
// waits for the count.
type padCache struct {
	sync.Mutex
	at     map[string]time.Time
	body   map[string]any
	flight map[string]chan struct{} // the keys being counted now
}

// lock locks the cache and makes its maps on first use.
func (c *padCache) lock() {
	c.Lock()
	if c.body == nil {
		c.at, c.body, c.flight = map[string]time.Time{}, map[string]any{}, map[string]chan struct{}{}
	}
}

type padInfo struct {
	ID, Name, Venue, Note, Parent string
	Active                        bool
	IDs                           []string // the launchpads counted under it
}

// padList is every launchpad, with LaunchLab holding the sites built on it.
func (s *Server) padList(ctx context.Context) ([]padInfo, error) {
	rows, err := s.DB.Query(ctx, `select id, name, coalesce(venue, dex_ids[1], ''), coalesce(note, ''), coalesce(active, true) from launchpads order by name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []padInfo
	for rows.Next() {
		var p padInfo
		if err := rows.Scan(&p.ID, &p.Name, &p.Venue, &p.Note, &p.Active); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	for i := range out {
		p := &out[i]
		p.IDs = []string{p.ID}
		if p.Venue != p.ID {
			for _, q := range out {
				if q.ID == p.Venue {
					p.Parent = q.ID
				}
			}
		}
	}
	for i := range out {
		for _, q := range out {
			if q.Parent == out[i].ID {
				out[i].IDs = append(out[i].IDs, q.ID)
			}
		}
	}
	return out, rows.Err()
}

// padWeek is the week the shares are of: the latest whole week, or while it
// has no tokens the week still running.
func padWeek(res *publish.Result, r *http.Request) (publish.Week, bool) {
	return padWeekOf(res, r.URL.Query().Get("cohort"))
}

// padWeekOf is the week named by cohort, or the newest week with tokens.
func padWeekOf(res *publish.Result, c string) (publish.Week, bool) {
	if c != "" {
		for _, w := range res.Weeks {
			if w.Key() == c {
				return w, true
			}
		}
		return publish.Week{}, c == res.Cohort.Key()
	}
	if res.Cohort.N > 0 {
		return res.Cohort, true
	}
	for i := len(res.Weeks) - 1; i >= 0; i-- {
		if w := res.Weeks[i]; w.Partial && w.N > 0 {
			return w, true
		}
	}
	return res.Cohort, true
}

// padTable is the life table of a launchpad's tokens launched in wk: the
// published one, or for LaunchLab with its sites one counted over them all.
func padTable(res *publish.Result, p padInfo, def lifetable.Definition, wk publish.Week) lifetable.Table {
	if len(p.IDs) == 1 {
		return res.Tables[publish.TableKey(p.ID, def.Key, wk.Key())]
	}
	in := map[string]bool{}
	for _, id := range p.IDs {
		in[id] = true
	}
	var ls []lifetable.Launch
	end := wk.From.AddDate(0, 0, 7)
	for _, l := range res.Data.Launches {
		if in[l.Launchpad] && !l.BornAt.Before(wk.From) && l.BornAt.Before(end) {
			ls = append(ls, l)
		}
	}
	return lifetable.Compute(ls, def, res.AsOf)
}

// curveOf turns a table's rows into shares by age. firstOn gives the day
// an age's first number comes, for ages nothing has reached.
func curveOf(t lifetable.Table, wk publish.Week) []padShare {
	out := make([]padShare, 0, len(t.Rows))
	for _, row := range t.Rows {
		a, _ := lifetable.AgeByKey(row.Age)
		ps := padShare{Age: row.Age, NotYet: row.NotYet, Weighted: t.Weighted}
		ps.Share = lifetable.Share{K: row.Alive, N: row.AtRisk, Value: row.Survival, Lo: row.Lo, Hi: row.Hi, Reason: row.Reason}
		if row.AtRisk == 0 && !wk.First.IsZero() {
			ps.FirstOn = wk.First.Add(a.Dur).Add(24 * time.Hour).Format("2006-01-02")
		}
		out = append(out, ps)
	}
	return out
}

func at(c []padShare, age string) *padShare {
	for i := range c {
		if c[i].Age == age {
			return &c[i]
		}
	}
	return nil
}

// padOf says which launchpad a token came from: the launch on record, else
// what its mint ends in. "" when neither tells.
const padOfSQL = `coalesce(l.launchpad_id, case right(x.base_mint, 4) when 'pump' then 'pump-fun' when 'bonk' then 'letsbonk' when 'BAGS' then 'bags-fm' when 'moon' then 'moonit' else '' end)`

type dayCount struct {
	Day string `json:"day"`
	N   *int   `json:"n"` // nil for a day not read whole
}

// padDays are the last seven whole days' launch counts. A day counts only
// when every half hour of it was read to its end.
func (s *Server) padDays(ctx context.Context, ids []string, now time.Time) ([]dayCount, error) {
	today := now.UTC().Truncate(24 * time.Hour)
	rows, err := s.DB.Query(ctx, `select d.day,
			(select count(*) from launches l where l.launchpad_id = any($1) and l.born_at >= d.day and l.born_at < d.day + interval '1 day'),
			coalesce((select bool_and(x.ok) from (select sum(slot_minutes) = 1440 and bool_and(read_to_end)
					and sum(pools_taken) >= sum(coalesce(pools_estimated, pools_taken)) ok
				from read_slots r where r.launchpad_id = any($1) and r.slot_start >= d.day and r.slot_start < d.day + interval '1 day'
				group by r.launchpad_id) x), false)
		from generate_series($2::timestamptz, $3::timestamptz, interval '1 day') d(day) order by 1`, ids, today.AddDate(0, 0, -7), today.AddDate(0, 0, -1))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []dayCount
	for rows.Next() {
		var d time.Time
		var n int
		var whole bool
		if err := rows.Scan(&d, &n, &whole); err != nil {
			return nil, err
		}
		dc := dayCount{Day: d.UTC().Format("2006-01-02")}
		if whole {
			dc.N = &n
		}
		out = append(out, dc)
	}
	return out, rows.Err()
}

// firstCountOn is the day the first whole-day count can be shown: the day
// after the first whole day since every launch was read.
func firstCountOn(every *time.Time) string {
	if every == nil {
		return ""
	}
	d := every.UTC().Truncate(24 * time.Hour)
	if !d.Equal(every.UTC()) {
		d = d.AddDate(0, 0, 1)
	}
	return d.AddDate(0, 0, 1).Format("2006-01-02")
}

func (s *Server) everyFrom(ctx context.Context) *time.Time {
	var t *time.Time
	_ = s.DB.QueryRow(ctx, `select full_read_from from collect_state`).Scan(&t)
	return t
}

// padFirstPool is what the middle token's pool held at its 1-hour check;
// nil under the fewest tokens a number is given for.
func (s *Server) padFirstPool(ctx context.Context, ids []string) *float64 {
	var n int
	var med *float64
	_ = s.DB.QueryRow(ctx, `select count(*), percentile_cont(0.5) within group (order by o.reserve_usd)::float8
		from launches l join observations o on o.launch_id = l.id and o.age = '1h' and o.status in ('ok', 'late')
		where l.launchpad_id = any($1) and o.reserve_usd is not null`, ids).Scan(&n, &med)
	if n < lifetable.MinSample {
		return nil
	}
	return med
}

// movedPart is one launchpad's tokens at least a day old and how many of
// them moved to an open pool. Whole is true for the tokens launched since
// every launch is read, false for the ones kept before, when a set number
// was checked an hour on each launchpad.
type movedPart struct {
	Pad   string
	Whole bool
	N, K  int
}

// movedCount adds the parts up to k of n. One launchpad counts all its
// tokens. All launchpads together count only the tokens launched since every
// launch is read: before that a small launchpad had as many tokens checked
// as a large one, so adding them up would lean toward the small ones. While
// no launch has been read that way yet, every token counts. All launchpads
// together also leaves out any launchpad whose moves wait for a hand check.
func movedCount(parts []movedPart, all bool) (k, n int) {
	whole := false
	padN, padK := map[string]int{}, map[string]int{}
	for _, p := range parts {
		whole = whole || p.Whole
		padN[p.Pad] += p.N
		padK[p.Pad] += p.K
	}
	for _, p := range parts {
		if all && whole && !p.Whole {
			continue
		}
		if all && padN[p.Pad] >= lifetable.MinSample && float64(padK[p.Pad]) > unusualMoved*float64(padN[p.Pad]) && !handChecked[p.Pad] {
			continue
		}
		n, k = n+p.N, k+p.K
	}
	return k, n
}

// padMoved is the share of a launchpad's day-old tokens that moved to an
// open pool; nil while its moves wait for a hand check.
func (s *Server) padMoved(ctx context.Context, p padInfo, now time.Time) (*lifetable.Share, bool, error) {
	rows, err := s.DB.Query(ctx, `select launchpad_id, coalesce(born_at >= (select full_read_from from collect_state), false), count(*),
			count(*) filter (where graduated_at is not null) from launches
		where launchpad_id = any($1) and born_at <= $2 group by 1, 2`, p.IDs, now.Add(-24*time.Hour))
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var parts []movedPart
	for rows.Next() {
		var x movedPart
		if err := rows.Scan(&x.Pad, &x.Whole, &x.N, &x.K); err != nil {
			return nil, false, err
		}
		parts = append(parts, x)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	k, n := movedCount(parts, p.ID == publish.All)
	sh := lifetable.NewShare(k, n)
	if sh.Value != nil && *sh.Value > unusualMoved && !handChecked[p.ID] {
		return nil, true, nil
	}
	return &sh, false, nil
}

// safety counts, over a launchpad's tokens, the checks read from Solana.
type safety struct {
	Mint, Freeze, Ext, Creator, Power lifetable.Share
}

func (s *Server) padSafety(ctx context.Context, ids []string) (safety, error) {
	var v [10]int
	err := s.DB.QueryRow(ctx, `with c as (select b.launch_id,
				max(case when b.check_id = 'mint_authority' and b.outcome <> 'could_not_run' then (b.outcome = 'fail')::int end) c_mint,
				max(case when b.check_id = 'freeze_authority' and b.outcome <> 'could_not_run' then (b.outcome = 'fail')::int end) c_freeze,
				max(case when b.check_id = 'token_extensions' and b.outcome <> 'could_not_run' then (b.outcome = 'fail')::int end) c_ext,
				max(case when b.check_id = 'dev_held_share' and b.outcome <> 'could_not_run' and b.source = 'rpc' then (b.outcome = 'fail')::int end) c_dev
			from birth_checks b join launches l on l.id = b.launch_id where $1::text[] is null or l.launchpad_id = any($1) group by 1)
		select coalesce(sum(c_mint), 0), count(c_mint), coalesce(sum(c_freeze), 0), count(c_freeze), coalesce(sum(c_ext), 0), count(c_ext), coalesce(sum(c_dev), 0), count(c_dev),
			count(*) filter (where c_mint = 1 or c_freeze = 1), count(*) filter (where c_mint is not null and c_freeze is not null) from c`, ids).
		Scan(&v[0], &v[1], &v[2], &v[3], &v[4], &v[5], &v[6], &v[7], &v[8], &v[9])
	return safety{lifetable.NewShare(v[0], v[1]), lifetable.NewShare(v[2], v[3]), lifetable.NewShare(v[4], v[5]),
		lifetable.NewShare(v[6], v[7]), lifetable.NewShare(v[8], v[9])}, err
}

// panelDays gives the first and the newest day for which the daily read of
// pools with $10,000 or more is complete.
func (s *Server) panelDays(ctx context.Context) (first, last *time.Time) {
	_ = s.DB.QueryRow(ctx, `select min(day)::timestamptz, max(day)::timestamptz from panel_pools`).Scan(&first, &last)
	return
}

// padBig counts, for every launchpad, its tokens worth BigWorth or more on
// the newest panel day (one row a token: its largest pool).
func (s *Server) padBig(ctx context.Context) (map[string]int, error) {
	rows, err := s.DB.Query(ctx, `with x as (select distinct on (base_mint) base_mint, fdv_usd from `+worthPools+` w0
			where day = (select max(day) from `+worthPools+` w0) and base_mint is not null order by base_mint, reserve_usd desc nulls last)
		select `+padOfSQL+`, count(*) from x left join launches l on l.base_mint = x.base_mint where x.fdv_usd >= $1 group by 1`, BigWorth)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
		out[publish.All] += n
	}
	return out, rows.Err()
}

// trendRow is one appearance on the trending pools list: the pool, the
// token it trades and the launchpad the token came from.
type trendRow struct {
	Pool, Token, Pad string
}

// trendCount counts the tokens on the list by launchpad, and gives each
// pool's launchpad. A token counts once, however many of its pools were on
// the list and on however many days.
func trendCount(rows []trendRow) (n map[string]int, of map[string]string) {
	n, of = map[string]int{}, map[string]string{}
	seen := map[string]bool{}
	for _, r := range rows {
		of[r.Pool] = r.Pad
		if seen[r.Token] {
			continue
		}
		seen[r.Token] = true
		n[r.Pad]++
		n[publish.All]++
	}
	return n, of
}

// padTrending counts the tokens that were on CoinGecko's trending pools
// list for Solana in the last seven days by launchpad, and gives each
// pool's launchpad.
func (s *Server) padTrending(ctx context.Context, now time.Time) (map[string]int, map[string]string, error) {
	rows, err := s.DB.Query(ctx, `select x.member, coalesce(x.base_mint, x.member), `+padOfSQL+` from list_appearances x left join launches l on l.base_mint = x.base_mint
		where x.list = 'trending_pools' and x.first_seen_at >= $1`, now.AddDate(0, 0, -7))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var all []trendRow
	for rows.Next() {
		var r trendRow
		if err := rows.Scan(&r.Pool, &r.Token, &r.Pad); err != nil {
			return nil, nil, err
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	n, of := trendCount(all)
	return n, of, nil
}

// priceCheck is one check of a token: its price and what its pool held.
type priceCheck struct {
	Price, Pool float64
}

// bestTimes is a token's best checked price as a multiple of its price at 1
// hour; 1 when it never rose. A price counts only from a pool holding
// reportcard.GoneUnderUSD or more. An emptied pool goes on reporting a
// price, sometimes millions of times the last real one, and nobody can
// sell at it. A token whose pool was already under that line at 1 hour has
// no real price to rise from, so it never rose.
func bestTimes(first priceCheck, later []priceCheck) float64 {
	best := 1.0
	if first.Price <= 0 || first.Pool < reportcard.GoneUnderUSD {
		return best
	}
	for _, c := range later {
		if c.Pool >= reportcard.GoneUnderUSD && c.Price/first.Price > best {
			best = c.Price / first.Price
		}
	}
	return best
}

// quantile is the value a share q of xs lies under, between the two
// nearest values when it falls between them. xs is sorted here.
func quantile(xs []float64, q float64) float64 {
	sort.Float64s(xs)
	pos := q * float64(len(xs)-1)
	lo := int(pos)
	if lo+1 >= len(xs) {
		return xs[len(xs)-1]
	}
	return xs[lo] + (xs[lo+1]-xs[lo])*(pos-float64(lo))
}

// bestDay is the tokens launched on one day: the middle token's best price
// and the best tenth's, nil under the fewest tokens a number is given for.
type bestDay struct {
	Day      string   `json:"day"`
	N        int      `json:"n"`
	Middle   *float64 `json:"middle"`
	TopTenth *float64 `json:"top_tenth"`
}

func bestOf(day string, times []float64) bestDay {
	d := bestDay{Day: day, N: len(times)}
	if d.N >= lifetable.MinSample {
		m, t := quantile(times, 0.5), quantile(times, 0.9)
		d.Middle, d.TopTenth = &m, &t
	}
	return d
}

// padBest is the best price reached by a launchpad's tokens at least a day
// old with a price at 1 hour: over them all, and for each of the last seven
// days they launched on.
func (s *Server) padBest(ctx context.Context, ids []string, now time.Time) (map[string]any, error) {
	rows, err := s.DB.Query(ctx, `select (l.born_at at time zone 'utc')::date::text,
			(max(o.price_usd) filter (where o.age = '1h'))::float8, coalesce(max(o.reserve_usd) filter (where o.age = '1h'), 0)::float8,
			coalesce(array_agg(o.price_usd::float8) filter (where o.age <> '1h'), '{}'),
			coalesce(array_agg(coalesce(o.reserve_usd, 0)::float8) filter (where o.age <> '1h'), '{}')
		from launches l join observations o on o.launch_id = l.id and o.status in ('ok', 'late') and o.price_usd > 0
		where l.launchpad_id = any($1) and l.born_at <= $2 group by l.id, l.born_at
		having max(o.price_usd) filter (where o.age = '1h') > 0`, ids, now.Add(-24*time.Hour))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []float64
	byDay := map[string][]float64{}
	for rows.Next() {
		var day string
		var first priceCheck
		var prices, pools []float64
		if err := rows.Scan(&day, &first.Price, &first.Pool, &prices, &pools); err != nil {
			return nil, err
		}
		later := make([]priceCheck, len(prices))
		for i := range prices {
			later[i] = priceCheck{prices[i], pools[i]}
		}
		m := bestTimes(first, later)
		all = append(all, m)
		byDay[day] = append(byDay[day], m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	days := make([]string, 0, len(byDay))
	for d := range byDay {
		days = append(days, d)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(days)))
	bdays := []bestDay{}
	for i := 0; i < len(days) && i < 7; i++ {
		bdays = append(bdays, bestOf(days[i], byDay[days[i]]))
	}
	o := bestOf("", all)
	best := map[string]any{"n": o.N, "days": bdays}
	if o.Middle != nil {
		best["middle"], best["top_tenth"] = *o.Middle, *o.TopTenth
	}
	return best, nil
}

func sum(m map[string]int, ids []string) int {
	t := 0
	for _, id := range ids {
		t += m[id]
	}
	return t
}

// padAnswer is the answer kept under key. A kept answer is returned at
// once; when it is older than padsTTL it is counted again in the background.
// With none kept, the caller waits for one count, shared by every caller.
func (s *Server) padAnswer(ctx context.Context, key string, count func(context.Context) (any, error)) (any, error) {
	s.pads.lock()
	if b, ok := s.pads.body[key]; ok {
		if time.Since(s.pads.at[key]) >= padsTTL {
			if _, busy := s.pads.flight[key]; !busy {
				s.pads.flight[key] = make(chan struct{})
				go func() {
					bg, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
					defer cancel()
					if _, err := s.padCount(bg, key, count); err != nil {
						log.Printf("launchpads: %v", err)
					}
				}()
			}
		}
		s.pads.Unlock()
		return b, nil
	}
	if ch, busy := s.pads.flight[key]; busy {
		s.pads.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		s.pads.lock()
		b, ok := s.pads.body[key]
		s.pads.Unlock()
		if ok {
			return b, nil
		}
		return count(ctx)
	}
	s.pads.flight[key] = make(chan struct{})
	s.pads.Unlock()
	return s.padCount(ctx, key, count)
}

// padCount counts key's answer, keeps it and frees those waiting for it.
// The caller has put key in flight.
func (s *Server) padCount(ctx context.Context, key string, count func(context.Context) (any, error)) (any, error) {
	b, err := count(ctx)
	s.pads.lock()
	if err == nil {
		s.pads.body[key], s.pads.at[key] = b, time.Now()
	}
	close(s.pads.flight[key])
	delete(s.pads.flight, key)
	s.pads.Unlock()
	return b, err
}

func (s *Server) cached(ctx context.Context, key string, w http.ResponseWriter, count func(context.Context) (any, error)) {
	b, err := s.padAnswer(ctx, key, count)
	if err != nil {
		log.Printf("launchpads: %v", err)
		writeErr(w, 500, "The launchpads could not be read. Try again later.")
		return
	}
	s.writeJSON(w, 200, b)
}

// KeepPadsWarm counts the launchpad list and every launchpad's page now and
// every padsWarm after, until ctx ends, so a first reader gets a kept answer.
func (s *Server) KeepPadsWarm(ctx context.Context) {
	t := time.NewTicker(padsWarm)
	defer t.Stop()
	for {
		s.warmNamed(ctx)
		s.warmPads(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// warmNamed reads the named narratives again, so their page never waits.
func (s *Server) warmNamed(ctx context.Context) {
	s.pads.lock()
	if _, busy := s.pads.flight[namedKey]; busy {
		s.pads.Unlock()
		return
	}
	s.pads.flight[namedKey] = make(chan struct{})
	s.pads.Unlock()
	if _, err := s.padCount(ctx, namedKey, s.namedCalls); err != nil && ctx.Err() == nil {
		log.Printf("narratives: %v", err)
	}
}

func (s *Server) warmPads(ctx context.Context) {
	res, _ := s.result()
	if res == nil {
		return
	}
	wk, _ := padWeekOf(res, "")
	fresh := func(key string, count func(context.Context) (any, error)) {
		s.pads.lock()
		if _, busy := s.pads.flight[key]; busy {
			s.pads.Unlock()
			return
		}
		s.pads.flight[key] = make(chan struct{})
		s.pads.Unlock()
		if _, err := s.padCount(ctx, key, count); err != nil && ctx.Err() == nil {
			log.Printf("launchpads: %v", err)
		}
	}
	fresh(padsKey(wk), func(ctx context.Context) (any, error) { return s.padRows(ctx, res, wk) })
	pads, err := s.padList(ctx)
	if err != nil {
		return
	}
	for _, p := range pads {
		if ctx.Err() != nil {
			return
		}
		fresh(padKey(p.ID, wk), func(ctx context.Context) (any, error) { return s.padDepth(ctx, res, p, pads, wk) })
	}
}

func padsKey(wk publish.Week) string           { return "all|" + wk.Key() }
func padKey(id string, wk publish.Week) string { return "pad|" + id + "|" + wk.Key() }

// launchpads is GET /api/launchpads: one row a launchpad, all launchpads
// first.
func (s *Server) launchpads(w http.ResponseWriter, r *http.Request) {
	res, _ := s.result()
	wk, ok := padWeek(res, r)
	if !ok {
		writeErr(w, http.StatusNotFound, "No tokens launched in that week were checked.")
		return
	}
	s.cached(r.Context(), padsKey(wk), w, func(ctx context.Context) (any, error) { return s.padRows(ctx, res, wk) })
}

// padRows is the launchpad list: one row a launchpad, all launchpads first.
func (s *Server) padRows(ctx context.Context, res *publish.Result, wk publish.Week) (any, error) {
	{
		now := time.Now().UTC()
		pads, err := s.padList(ctx)
		if err != nil {
			return nil, err
		}
		every := s.everyFrom(ctx)
		big, err := s.padBig(ctx)
		if err != nil {
			return nil, err
		}
		trend, _, err := s.padTrending(ctx, now)
		if err != nil {
			return nil, err
		}
		def, _ := lifetable.DefinitionByKey(lifetable.DefaultDefinition)
		all := padInfo{ID: publish.All, Name: "All launchpads"}
		for _, p := range pads {
			all.IDs = append(all.IDs, p.ID)
		}
		var out []padRow
		for _, p := range append([]padInfo{all}, pads...) {
			row := padRow{ID: p.ID, Name: p.Name, Parent: p.Parent, TrendingTotal: trend[publish.All]}
			var last *time.Time
			if err := s.DB.QueryRow(ctx, `select count(*), max(born_at) from launches where launchpad_id = any($1)`, p.IDs).Scan(&row.Launches, &last); err != nil {
				return nil, err
			}
			if p.ID != publish.All && row.Launches == 0 && !p.Active {
				continue // found in the venue list, never seen to launch
			}
			row.Quiet = last == nil || last.Before(now.AddDate(0, 0, -7))
			days, err := s.padDays(ctx, p.IDs, now)
			if err != nil {
				return nil, err
			}
			if len(days) > 0 && days[len(days)-1].N != nil {
				row.LaunchesYesterday = days[len(days)-1].N
			} else {
				row.FirstCountOn = firstCountOn(every)
			}
			if row.Moved, _, err = s.padMoved(ctx, p, now); err != nil {
				return nil, err
			}
			if p.ID != publish.All {
				row.FirstPool = s.padFirstPool(ctx, p.IDs)
			}
			var t lifetable.Table
			if p.ID == publish.All {
				t = res.Tables[publish.TableKey(publish.All, def.Key, wk.Key())]
			} else {
				t = padTable(res, p, def, wk)
			}
			row.Curve = curveOf(t, wk)
			row.Trading1d, row.Trading7d = at(row.Curve, "24h"), at(row.Curve, "7d")
			if p.ID == publish.All {
				row.Worth14m, row.TrendingK = big[publish.All], trend[publish.All]
			} else {
				row.Worth14m, row.TrendingK = sum(big, p.IDs), sum(trend, p.IDs)
			}
			sf, err := s.padSafety(ctx, p.IDs)
			if err != nil {
				return nil, err
			}
			row.CreatorOver10, row.KeptPower = sf.Creator, sf.Power
			out = append(out, row)
		}
		return map[string]any{"as_of": res.AsOf, "cohort": cohortOf(wk), "every_launch_from": every, "min": lifetable.MinSample,
			"big_worth": BigWorth, "launchpads": out}, nil
	}
}

type bigToken struct {
	Name      string   `json:"name"`
	Symbol    string   `json:"symbol"`
	Worth     float64  `json:"worth"`
	Highest   float64  `json:"highest"`
	HighestOn string   `json:"highest_on"`
	Born      *string  `json:"born"`
	URL       string   `json:"url"`
	Mint      string   `json:"mint"` // shortened, to tell tokens with one name apart
	Change    *float64 `json:"change,omitempty"`
}

const geckoPool = "https://www.geckoterminal.com/solana/pools/"

// symbolOf reads the token's ticker from a pool's name ("WIF / SOL").
func symbolOf(pool string) string {
	if i := strings.Index(pool, " / "); i > 0 {
		return pool[:i]
	}
	return pool
}

// launchpad is GET /api/launchpads/{id}: one launchpad in depth.
func (s *Server) launchpad(w http.ResponseWriter, r *http.Request) {
	res, _ := s.result()
	wk, ok := padWeek(res, r)
	id := r.PathValue("id")
	ctx := r.Context()
	pads, err := s.padList(ctx)
	if err != nil {
		writeErr(w, 500, "The launchpad could not be read. Try again later.")
		return
	}
	var p *padInfo
	for i := range pads {
		if pads[i].ID == id {
			p = &pads[i]
		}
	}
	if p == nil || !ok {
		writeErr(w, http.StatusNotFound, "There is no launchpad at this address.")
		return
	}
	s.cached(ctx, padKey(id, wk), w, func(ctx context.Context) (any, error) {
		res, _ := s.result() // the newest count when this runs behind a reader
		return s.padDepth(ctx, res, *p, pads, wk)
	})
}

func (s *Server) padDepth(ctx context.Context, res *publish.Result, p padInfo, pads []padInfo, wk publish.Week) (any, error) {
	now := time.Now().UTC()
	every := s.everyFrom(ctx)
	out := map[string]any{"id": p.ID, "name": p.Name, "as_of": res.AsOf, "cohort": cohortOf(wk), "every_launch_from": every,
		"min": lifetable.MinSample, "big_worth": BigWorth, "huge_worth": HugeWorth}
	if p.Parent != "" {
		for _, q := range pads {
			if q.ID == p.Parent {
				out["parent"] = map[string]string{"id": q.ID, "name": q.Name}
			}
		}
	}
	if x, ok := padWhat[p.ID]; ok {
		out["what"], out["site"] = x[0], x[1]
	} else if p.Parent != "" {
		out["what"] = p.Note
		var web *string
		_ = s.DB.QueryRow(ctx, `select c.web from chain_names c join launchpads lp on c.key = any(lp.chain_keys) where lp.id = $1 and c.web is not null limit 1`, p.ID).Scan(&web)
		if web != nil && strings.HasPrefix(*web, "https://") {
			out["site"] = *web
		}
	}
	var n int
	var since *time.Time
	if err := s.DB.QueryRow(ctx, `select count(*), min(born_at) from launches where launchpad_id = any($1)`, p.IDs).Scan(&n, &since); err != nil {
		return nil, err
	}
	out["launches"], out["since"] = n, since

	// where its tokens move to
	rows, err := s.DB.Query(ctx, `select coalesce(v.name, lp.dex_id), count(*) from launch_pools lp join launches l on l.id = lp.launch_id
		left join venues_seen v on v.dex_id = lp.dex_id where l.launchpad_id = any($1) and lp.role = 'graduated' and lp.dex_id <> 'unknown'
		group by 1 order by 2 desc limit 3`, p.IDs)
	if err != nil {
		return nil, err
	}
	movesTo := []string{}
	for rows.Next() {
		var name string
		var k int
		if err := rows.Scan(&name, &k); err != nil {
			rows.Close()
			return nil, err
		}
		movesTo = append(movesTo, name)
	}
	rows.Close()
	out["moves_to"] = movesTo

	// launches a day
	days, err := s.padDays(ctx, p.IDs, now)
	if err != nil {
		return nil, err
	}
	out["days"] = days
	if len(days) == 0 || days[len(days)-1].N == nil {
		out["first_count_on"] = firstCountOn(every)
	}

	// still trading at each age, at the three lines, beside all launchpads
	trading, allT := map[string][]padShare{}, map[string][]padShare{}
	for _, key := range []string{"liquid_1k", "liquid_5k", "liquid_25k"} {
		def, _ := lifetable.DefinitionByKey(key)
		floor := strings.TrimPrefix(key, "liquid_")
		trading[floor] = curveOf(padTable(res, p, def, wk), wk)
		allT[floor] = curveOf(res.Tables[publish.TableKey(publish.All, key, wk.Key())], wk)
	}
	out["trading"], out["trading_all"] = trading, allT
	out["first_pool_usd"] = s.padFirstPool(ctx, p.IDs)

	// moved to an open pool, and how long it took
	moved, waits, err := s.padMoved(ctx, p, now)
	if err != nil {
		return nil, err
	}
	if !waits {
		var h [5]int
		var timed int
		if err := s.DB.QueryRow(ctx, `select count(*) filter (where m < 10), count(*) filter (where m >= 10 and m < 60), count(*) filter (where m >= 60 and m < 360),
				count(*) filter (where m >= 360 and m < 1440), count(*) filter (where m >= 1440), count(*)
			from (select extract(epoch from moved_at - born_at) / 60 m from launches
				where launchpad_id = any($1) and moved_at is not null and born_at <= $2) x`, p.IDs, now.Add(-24*time.Hour)).
			Scan(&h[0], &h[1], &h[2], &h[3], &h[4], &timed); err != nil {
			return nil, err
		}
		all := padInfo{ID: publish.All}
		for _, q := range pads {
			all.IDs = append(all.IDs, q.ID)
		}
		// the same share the launchpad list gives for all launchpads
		allMoved, _, err := s.padMoved(ctx, all, now)
		if err != nil {
			return nil, err
		}
		out["moved"] = map[string]any{"share": moved, "all": allMoved, "minutes_hist": h, "timed": timed}
	}

	// its biggest tokens, from the daily read of every pool with $10,000 or more
	first, last := s.panelDays(ctx)
	if last != nil {
		in := `(` + padOfSQL + `) = any($1)`
		brows, err := s.DB.Query(ctx, `with x as (select distinct on (base_mint) base_mint, pool, name, fdv_usd, created_at from `+worthPools+` w0
				where day = $2 and base_mint is not null order by base_mint, reserve_usd desc nulls last),
			h as (select distinct on (base_mint) base_mint, fdv_usd, day from `+worthPools+` w0 where base_mint is not null and fdv_usd is not null order by base_mint, fdv_usd desc),
			w as (select base_mint, max(fdv_usd) fdv from `+worthPools+` w0 where day = $2::date - 7 group by 1)
			select coalesce(nullif(l.name, ''), ''), coalesce(nullif(l.symbol, ''), x.name), x.fdv_usd::float8, h.fdv_usd::float8, h.day::text,
				coalesce(l.born_at, (select min(q.created_at) from panel_pools q where q.base_mint = x.base_mint)), x.pool, (x.fdv_usd / nullif(w.fdv, 0) - 1)::float8, x.base_mint
			from x left join lateral (select name, symbol, born_at, launchpad_id from launches l where l.base_mint = x.base_mint order by born_at limit 1) l on true join h on h.base_mint = x.base_mint left join w on w.base_mint = x.base_mint
			where `+in+` and x.fdv_usd is not null order by x.fdv_usd desc`, p.IDs, *last)
		if err != nil {
			return nil, err
		}
		var toks, movers []bigToken
		big, huge := 0, 0
		for brows.Next() {
			var t bigToken
			var born *time.Time
			var pool, mint string
			if err := brows.Scan(&t.Name, &t.Symbol, &t.Worth, &t.Highest, &t.HighestOn, &born, &pool, &t.Change, &mint); err != nil {
				brows.Close()
				return nil, err
			}
			t.Symbol = symbolOf(t.Symbol)
			if t.Name == "" {
				t.Name = t.Symbol
			}
			if born != nil {
				b := born.UTC().Format(time.RFC3339)
				t.Born = &b
			}
			t.URL = geckoPool + pool
			t.Mint = shortWallet(mint)
			if t.Change != nil {
				movers = append(movers, t)
			}
			if t.Worth >= HugeWorth {
				huge++
			}
			if t.Worth >= BigWorth {
				big++
				if len(toks) < 50 {
					t.Change = nil
					toks = append(toks, t)
				}
			}
		}
		brows.Close()
		if toks == nil {
			toks = []bigToken{}
		}
		// how far the tokens launched on record got
		var ever [4]int
		if err := s.DB.QueryRow(ctx, `select count(*) filter (where m >= $2), count(*) filter (where m >= $3), count(*) filter (where m >= $4), count(*) filter (where m >= $5)
			from (select max(pp.fdv_usd) m from `+worthPools+` pp join launches l on l.base_mint = pp.base_mint where l.launchpad_id = any($1) group by l.id) x`,
			p.IDs, worthLines[0], worthLines[1], worthLines[2], worthLines[3]).Scan(&ever[0], &ever[1], &ever[2], &ever[3]); err != nil {
			return nil, err
		}
		b := map[string]any{"day": last.Format("2006-01-02"), "over_14m": big, "over_140m": huge, "tokens": toks, "ever": ever, "lines": worthLines}
		if every != nil {
			var newBig, launched int
			if err := s.DB.QueryRow(ctx, `select count(*), count(*) filter (where exists (select 1 from `+worthPools+` pp where pp.base_mint = l.base_mint and pp.day = $3 and pp.fdv_usd >= $4))
				from launches l where l.launchpad_id = any($1) and l.born_at >= $2`, p.IDs, *every, *last, BigWorth).Scan(&launched, &newBig); err != nil {
				return nil, err
			}
			b["new_big"], b["launched"], b["counted_from"] = newBig, launched, every
			if now.Sub(*every) < ratioAfter {
				b["ratio_on"] = every.Add(ratioAfter).Format("2006-01-02")
			}
		}
		out["big"] = b

		// up and down the most over seven days, among tokens in the daily read on both days
		wkOut := map[string]any{}
		if first != nil && last.Sub(*first) < 7*24*time.Hour {
			wkOut["first_on"] = first.AddDate(0, 0, 7).Format("2006-01-02")
		} else {
			sort.Slice(movers, func(i, j int) bool { return *movers[i].Change > *movers[j].Change })
			up, down := []bigToken{}, []bigToken{}
			for i := 0; i < len(movers) && i < 5 && *movers[i].Change > 0; i++ {
				up = append(up, movers[i])
			}
			for i := len(movers) - 1; i >= 0 && len(down) < 5 && *movers[i].Change < 0; i-- {
				down = append(down, movers[i])
			}
			wkOut["up"], wkOut["down"] = up, down
		}
		out["week"] = wkOut
	}

	// best price reached, at the times each token is checked
	best, err := s.padBest(ctx, p.IDs, now)
	if err != nil {
		return nil, err
	}
	out["best"] = best

	// on the trending list
	trend, of, err := s.padTrending(ctx, now)
	if err != nil {
		return nil, err
	}
	tr := map[string]any{"k": sum(trend, p.IDs), "total": trend[publish.All]}
	var from *time.Time
	_ = s.DB.QueryRow(ctx, `select min(fetched_at) from list_snapshots`).Scan(&from)
	if from != nil {
		if in, err := reportcard.Load(ctx, s.DB, maxTime(*from, now.AddDate(0, 0, -7)), now); err == nil {
			mine := map[string]bool{}
			for _, id := range p.IDs {
				mine[id] = true
			}
			var ts []reportcard.Token
			for _, t := range in["trending_pools"].Tokens {
				if mine[of[t.ID]] {
					ts = append(ts, t)
				}
			}
			a, b := reportcard.Compute(ts, 1), reportcard.Compute(in["trending_pools"].Tokens, 1)
			after := []map[string]any{}
			for _, h := range reportcard.Horizons {
				after = append(after, map[string]any{"horizon": h, "mine": horizonJSON{N: a.At[h].N, Mean: a.At[h].Mean, TooFew: a.At[h].TooFew},
					"all": horizonJSON{N: b.At[h].N, Mean: b.At[h].Mean, TooFew: b.At[h].TooFew}})
			}
			tr["after"] = after
		}
	}
	out["trending"] = tr

	// holders and safety
	sf, err := s.padSafety(ctx, p.IDs)
	if err != nil {
		return nil, err
	}
	// every launchpad together, for the comparison beside each fact
	all, err := s.padSafety(ctx, nil)
	if err != nil {
		return nil, err
	}
	out["facts"] = []map[string]any{
		{"id": "mint", "share": sf.Mint, "all": all.Mint}, {"id": "freeze", "share": sf.Freeze, "all": all.Freeze},
		{"id": "extensions", "share": sf.Ext, "all": all.Ext}, {"id": "creator", "share": sf.Creator, "all": all.Creator},
	}
	var hn int
	var hmid, htop *float64
	if err := s.DB.QueryRow(ctx, `select count(holders), percentile_cont(0.5) within group (order by holders)::float8,
		percentile_cont(0.5) within group (order by holders_top10)::float8 from launches where launchpad_id = any($1) and holders is not null`, p.IDs).Scan(&hn, &hmid, &htop); err != nil {
		return nil, err
	}
	hold := map[string]any{"n": hn, "floor": 5000}
	if hn >= lifetable.MinSample {
		hold["middle"], hold["top10"] = hmid, htop
	}
	out["holders"] = hold

	// creators who launched again in the last seven days; wallets are
	// counted, never sent
	var known, wallets, repeat, busiest, two, few, many int
	if err := s.DB.QueryRow(ctx, `select coalesce(sum(k), 0), count(*), count(*) filter (where k > 1), coalesce(max(k), 0),
			count(*) filter (where k = 2), count(*) filter (where k between 3 and 5), count(*) filter (where k > 5)
		from (select creator, count(*) k from launches where launchpad_id = any($1) and creator is not null and born_at >= $2 group by 1) x`,
		p.IDs, now.AddDate(0, 0, -7)).Scan(&known, &wallets, &repeat, &busiest, &two, &few, &many); err != nil {
		return nil, err
	}
	if known > 0 {
		var cf *time.Time
		_ = s.DB.QueryRow(ctx, `select min(born_at) from launches where launchpad_id = any($1) and creator is not null and born_at >= $2`, p.IDs, now.AddDate(0, 0, -7)).Scan(&cf)
		out["creators"] = map[string]any{"launches": known, "wallets": wallets, "repeat": repeat, "busiest": busiest, "split": [3]int{two, few, many}, "from": cf}
	}

	// latest launches
	lrows, err := s.DB.Query(ctx, `select l.name, l.symbol, l.born_at, l.current_pool, l.graduated_at is not null,
			o.reserve_usd::float8, coalesce(o.status, '')
		from launches l left join lateral (select reserve_usd, status from observations o where o.launch_id = l.id and o.status <> 'due'
			order by o.due_at desc limit 1) o on true
		where l.launchpad_id = any($1) order by l.born_at desc limit 25`, p.IDs)
	if err != nil {
		return nil, err
	}
	type latest struct {
		Name       string    `json:"name"`
		Symbol     string    `json:"symbol"`
		LaunchedAt time.Time `json:"launched_at"`
		PoolUSD    *float64  `json:"pool_usd"`
		State      string    `json:"state"`
		URL        string    `json:"url"`
	}
	ls := []latest{}
	for lrows.Next() {
		var x latest
		var pool, status string
		var movedOut bool
		if err := lrows.Scan(&x.Name, &x.Symbol, &x.LaunchedAt, &pool, &movedOut, &x.PoolUSD, &status); err != nil {
			lrows.Close()
			return nil, err
		}
		switch {
		case status == "missing" || (x.PoolUSD != nil && *x.PoolUSD < reportcard.GoneUnderUSD):
			x.State = "gone"
		case movedOut:
			x.State = "open"
		default:
			x.State = "curve"
		}
		x.Symbol = symbolOf(x.Symbol)
		x.URL = geckoPool + pool
		ls = append(ls, x)
	}
	lrows.Close()
	out["latest"] = ls
	return out, nil
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
