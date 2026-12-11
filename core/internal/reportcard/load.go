package reportcard

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Rows of the report card, in the order shown. Trending coins and top
// gainers and losers count CoinGecko coins on Solana only; new pools count
// the ones the rule follows.
var Rows = []string{"trending_pools", "trending_search_pools", "search_trending", "gainers", "losers", "new_pools"}

// Input is one row's tokens and their comparison draws.
type Input struct {
	Row    string
	Tokens []Token
	// Matched are the Tokens that got a comparison pool, and Controls are
	// those pools. Most listed pools are too new for a similar pool to
	// exist, so the two are a part of the list, not all of it.
	Matched  []Token
	Controls []Token
	// draws by status (drawn, no_match, unknown, missed, no_reading)
	Draws map[string]int
}

// Load reads the tokens that first appeared on each list in [from, to),
// with their readings, and the comparison pools drawn for them.
func Load(ctx context.Context, db *pgxpool.Pool, from, to time.Time) (map[string]*Input, error) {
	return LoadAsOf(ctx, db, from, to, time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC))
}

// LoadAsOf is Load with only the readings taken before cut, as the card
// stood then.
func LoadAsOf(ctx context.Context, db *pgxpool.Pool, from, to, cut time.Time) (map[string]*Input, error) {
	out := map[string]*Input{}
	for _, r := range Rows {
		out[r] = &Input{Row: r, Draws: map[string]int{}}
	}
	rows, err := db.Query(ctx, `
		with apps as (
			select a.id, case when a.list = 'top_gainers_losers' then a.side else a.list end as row, a.member, a.price_usd::float8 p0, a.reserve_usd::float8 r0, a.kind = 'pool' as pool
			from list_appearances a
			where a.first_seen_at >= $1 and a.first_seen_at < $2 and a.followed
			  and (a.kind = 'pool' or exists (select 1 from coin_platforms p where p.coin_id = a.member)))
		select x.id, x.row, x.member, x.p0, x.r0, f.horizon, f.status, f.price_usd::float8, f.reserve_usd::float8, false, x.pool
		from apps x join followups f on f.appearance_id = x.id and coalesce(f.observed_at, f.due_at) < $3
		union all
		select x.id, x.row, c.pool, c.price_usd::float8, c.reserve_usd::float8, f.horizon, f.status, f.price_usd::float8, f.reserve_usd::float8, true, true
		from apps x join controls c on c.appearance_id = x.id and c.status = 'drawn' join control_followups f on f.appearance_id = c.appearance_id
			and coalesce(f.observed_at, f.due_at) < $3
		order by 10, 1, 6`, from, to, cut)
	if err != nil {
		return nil, err
	}
	type key struct {
		id      int64
		control bool
	}
	at := map[key]int{}
	listed := map[string][]int64{} // each row's appearance ids, in the order of its Tokens
	for rows.Next() {
		var id int64
		var row, member, h, st string
		var p0, r0, p, r *float64
		var control, pool bool
		if err := rows.Scan(&id, &row, &member, &p0, &r0, &h, &st, &p, &r, &control, &pool); err != nil {
			rows.Close()
			return nil, err
		}
		in := out[row]
		if in == nil {
			continue
		}
		list := &in.Tokens
		if control {
			list = &in.Controls
		}
		k := key{id, control}
		i, ok := at[k]
		if !ok && !control {
			listed[row] = append(listed[row], id)
		}
		if !ok {
			*list = append(*list, Token{ID: member, Pool: pool, Price0: p0, Reserve0: r0})
			i = len(*list) - 1
			at[k] = i
		}
		(*list)[i].Readings = append((*list)[i].Readings, Reading{Horizon: h, Status: st, Price: p, Reserve: r})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// the listed tokens that got a comparison pool, in the list's order
	for row, in := range out {
		for i, id := range listed[row] {
			if _, has := at[key{id, true}]; has {
				in.Matched = append(in.Matched, in.Tokens[i])
			}
		}
	}
	drows, err := db.Query(ctx, `select case when a.list = 'top_gainers_losers' then a.side else a.list end, c.status, count(*)
		from controls c join list_appearances a on a.id = c.appearance_id where a.first_seen_at >= $1 and a.first_seen_at < $2 group by 1, 2`, from, to)
	if err != nil {
		return nil, err
	}
	defer drows.Close()
	for drows.Next() {
		var row, st string
		var n int
		if err := drows.Scan(&row, &st, &n); err != nil {
			return nil, err
		}
		if in := out[row]; in != nil {
			in.Draws[st] = n
		}
	}
	return out, drows.Err()
}
