package api

import (
	"context"
	"strings"
	"time"
)

// fBuy is one buy of a followed wallet, with the first list its token was
// on that UTC day ("" when it was on none).
type fBuy struct {
	Mint, Name, List string
	At               time.Time
}

// followedBuys are wallet's kept buys in [from, to), oldest first.
func (s *Server) followedBuys(ctx context.Context, wallet string, from, to time.Time) ([]fBuy, error) {
	rows, err := s.DB.Query(ctx, `select b.mint, b.at, coalesce(x.row, ''),
			coalesce(nullif(x.name, ''), (select l.name from launches l where l.base_mint = b.mint and l.name is not null limit 1), '')
		from followed_buys b
		left join lateral (
			select case when a.list = 'top_gainers_losers' then a.side else a.list end as row,
				(select m.name from list_members m where m.member = a.member and m.name is not null limit 1) as name
			from list_appearances a
			where a.day = (b.at at time zone 'utc')::date and a.followed and (
				(a.kind = 'pool' and a.base_mint = b.mint) or
				(a.kind = 'coin' and exists (select 1 from coin_platforms p where p.coin_id = a.member and p.solana_mint = b.mint)))
			order by a.first_seen_at limit 1) x on true
		where b.wallet = $1 and b.at >= $2 and b.at < $3
		order by b.at`, wallet, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []fBuy
	for rows.Next() {
		var b fBuy
		if err := rows.Scan(&b.Mint, &b.At, &b.List, &b.Name); err != nil {
			return nil, err
		}
		if _, ok := listNames[b.List]; !ok {
			b.List = ""
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// buysSay is the sentence for a followed wallet's buys: how many tokens it
// bought, and which were on a list that day. when is "since then" or
// "that day".
func buysSay(bs []fBuy, when string) (string, int) {
	tokens, listed := map[string]bool{}, map[string]string{}
	var order []string
	for _, b := range bs {
		tokens[b.Mint] = true
		if b.List != "" {
			if _, ok := listed[b.Mint]; !ok {
				order = append(order, b.Mint)
			}
			listed[b.Mint] = tokenName(b) + " (" + listNames[b.List] + ")"
		}
	}
	say := "It bought one token " + when + "."
	if len(tokens) != 1 {
		say = "It bought " + commas(len(tokens)) + " tokens " + when + "."
	}
	switch len(order) {
	case 0:
		say += " None was on a list the day it was bought."
	default:
		names := make([]string, 0, 3)
		for _, m := range order[:min(3, len(order))] {
			names = append(names, listed[m])
		}
		more := ""
		if len(order) > 3 {
			more = ", and " + commas(len(order)-3) + " more"
		}
		say += " " + count(len(order), "was on a list the day it was bought: ", "were on a list the day they were bought: ") + strings.Join(names, ", ") + more + "."
	}
	return say, len(order)
}

// shortWallet is how a followed wallet is named to the reader who follows it.
func shortWallet(w string) string {
	if len(w) < 10 {
		return w
	}
	return w[:4] + "…" + w[len(w)-4:]
}

func tokenName(b fBuy) string {
	if b.Name != "" {
		return b.Name
	}
	return "a token"
}
