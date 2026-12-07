package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"github.com/mide-clp/half-life/core/internal/collect"
	"net/http"
	"sort"
	"time"

	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/reportcard"
	"github.com/mide-clp/longtail-platform/go/wallet"
)

// The wallet paste on Lists: a wallet's last 100 trades (one call),
// each buy matched to a token on one of the recorded lists that UTC day,
// with the token's price change in the day after it appeared there and
// whether it was gone, both as the report card counts them. The wallet is
// never stored: the trades sit in memory for 10 minutes and the allowance
// counts a salted hash.
//
// Buys of tokens on no list are counted but not priced: their day-later
// price would cost a call per token.

// notBuys are mints whose receipt is a sale, not a buy.
var notBuys = map[string]bool{
	cg.WrappedSOL: true,
	"EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v": true, // USDC
	"Es9vMFrzaCERmJfrF4H2FYD4KCoNkY2Lv7VeG2Ys2vT8": true, // USDT
}

type listedBuy struct {
	Mint      string    `json:"mint"`
	Name      string    `json:"name"`
	Symbol    string    `json:"symbol"`
	BoughtAt  time.Time `json:"bought_at"`
	PaidSOL   *float64  `json:"paid_sol"`
	PaidUSD   *float64  `json:"paid_usd"`
	List      string    `json:"list"`
	Rank      int       `json:"rank"`
	Appeared  time.Time `json:"appeared_at"`
	Before    bool      `json:"appeared_before"` // on the list before this buy
	Lists     int       `json:"lists"`           // lists it was on that day
	Change24h *float64  `json:"change_24h"`
	Gone      *bool     `json:"gone"` // nil when the card would leave it out (coins, missing readings)
	app       int64
}

// validWallet reports whether w is a Solana address.
func validWallet(w string) bool {
	var pk wallet.PublicKey
	return len(w) >= 32 && len(w) <= 44 && pk.UnmarshalText([]byte(w)) == nil
}

func (s *Server) listedBuys(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	addr := r.PathValue("w")
	if !validWallet(addr) {
		writeErr(w, http.StatusBadRequest, "That is not a Solana wallet address. Paste the address, not a name or a transaction.")
		return
	}
	if s.Hooks.Trades == nil {
		writeErr(w, http.StatusServiceUnavailable, msgLater)
		return
	}
	visitor := s.reader(w, r)
	ts, at, err := s.Hooks.Trades(r.Context(), addr, visitor)
	if err != nil {
		limited(w, err)
		return
	}
	out, err := s.matchBuys(r, ts)
	if err != nil {
		writeErr(w, 500, "The lists could not be read.")
		return
	}
	out["read_at"] = at
	s.writeJSON(w, 200, out)
}

// matchBuys matches trades to the lists; it is apart from the handler so a
// test can hand it trades.
func (s *Server) matchBuys(r *http.Request, ts []cg.WalletTrade) (map[string]any, error) {
	ctx := r.Context()
	var from *time.Time
	if err := s.DB.QueryRow(ctx, `select min(day) from list_appearances where followed`).Scan(&from); err != nil {
		return nil, err
	}
	var buys []cg.WalletTrade
	for _, t := range ts {
		if !notBuys[t.Got] {
			buys = append(buys, t)
		}
	}
	days, mints := make([]time.Time, len(buys)), make([]string, len(buys))
	for i, b := range buys {
		days[i], mints[i] = b.At.UTC().Truncate(24*time.Hour), b.Got
	}
	type app struct {
		id                int64
		row, name, symbol string
		rank              int
		at                time.Time
		tok               reportcard.Token
	}
	type key struct {
		day  string
		mint string
	}
	apps := map[key][]*app{}
	byID := map[int64]*app{}
	rows, err := s.DB.Query(ctx, `with t(day, mint) as (select distinct * from unnest($1::date[], $2::text[]))
		select t.day, t.mint, a.id, case when a.list = 'top_gainers_losers' then a.side else a.list end, a.first_rank, a.first_seen_at,
			a.price_usd::float8, a.reserve_usd::float8,
			coalesce((select m.name from list_members m where m.member = a.member and m.name is not null limit 1), ''),
			coalesce((select m.symbol from list_members m where m.member = a.member and m.symbol is not null limit 1), '')
		from t join list_appearances a on a.day = t.day and a.followed and (
			(a.kind = 'pool' and a.base_mint = t.mint) or
			(a.kind = 'coin' and exists (select 1 from coin_platforms p where p.coin_id = a.member and p.solana_mint = t.mint)))
		order by a.first_seen_at, a.id`, days, mints)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var d time.Time
		var m string
		a := &app{}
		if err := rows.Scan(&d, &m, &a.id, &a.row, &a.rank, &a.at, &a.tok.Price0, &a.tok.Reserve0, &a.name, &a.symbol); err != nil {
			rows.Close()
			return nil, err
		}
		if _, ok := listNames[a.row]; !ok {
			continue
		}
		if byID[a.id] == nil {
			byID[a.id] = a
			ids = append(ids, a.id)
		}
		k := key{d.Format("2006-01-02"), m}
		apps[k] = append(apps[k], byID[a.id])
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	frows, err := s.DB.Query(ctx, `select appearance_id, horizon, status, price_usd::float8, reserve_usd::float8 from followups where appearance_id = any($1) order by 1, 2`, ids)
	if err != nil {
		return nil, err
	}
	for frows.Next() {
		var id int64
		var x reportcard.Reading
		if err := frows.Scan(&id, &x.Horizon, &x.Status, &x.Price, &x.Reserve); err != nil {
			frows.Close()
			return nil, err
		}
		if a := byID[id]; a != nil {
			a.tok.Readings = append(a.tok.Readings, x)
		}
	}
	frows.Close()
	if err := frows.Err(); err != nil {
		return nil, err
	}
	list := []listedBuy{}
	other := 0
	others := map[string]*otherBuy{}
	var otherOrder []string
	for i, b := range buys {
		as := apps[key{days[i].Format("2006-01-02"), mints[i]}]
		if len(as) == 0 {
			other++
			o := others[b.Got]
			if o == nil {
				o = &otherBuy{Mint: b.Got}
				others[b.Got] = o
				otherOrder = append(otherOrder, b.Got)
			}
			o.Buys++
			if b.USD != nil {
				v := *b.USD
				if o.PaidUSD != nil {
					v += *o.PaidUSD
				}
				o.PaidUSD = &v
			}
			if b.At.After(o.Last) {
				o.Last = b.At
			}
			continue
		}
		a := as[0] // the first list it appeared on that day
		x := listedBuy{Mint: b.Got, Name: a.name, Symbol: a.symbol, BoughtAt: b.At, PaidUSD: b.USD, List: a.row, Rank: a.rank, Appeared: a.at, Before: !a.at.After(b.At), Lists: len(as), app: a.id}
		if b.Gave == cg.WrappedSOL {
			x.PaidSOL = b.GaveAmt
		}
		if c, ok := a.tok.Change("24h"); ok {
			x.Change24h = &c
		}
		if g, ok := a.tok.Gone(); ok {
			x.Gone = &g
		}
		list = append(list, x)
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].BoughtAt.After(list[j].BoughtAt) })
	// the average counts each appearance once, however many times it was bought
	seen, tokens := map[int64]bool{}, map[string]bool{}
	var sum float64
	n, gone, goneOf := 0, 0, 0
	for _, x := range list {
		tokens[x.Mint] = true
		if seen[x.app] {
			continue
		}
		seen[x.app] = true
		if x.Change24h != nil {
			sum += *x.Change24h
			n++
		}
		if x.Gone != nil {
			goneOf++
			if *x.Gone {
				gone++
			}
		}
	}
	otherList, err := s.otherBuys(ctx, others, otherOrder)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"trades": len(ts), "buys": len(buys), "listed": list, "tokens": len(tokens), "other_buys": other, "others": otherList,
		"with_change": n, "gone": gone, "gone_of": goneOf, "max_trades": cg.WalletTradesMax}
	if n > 0 {
		out["mean_24h"] = sum / float64(n)
	}
	if from != nil {
		out["lists_from"] = from.Format("2006-01-02")
	}
	return out, nil
}

// otherBuy is one token bought while on no list, with every buy of it
// summed: named from Half-Life's own launch or coin records when it has
// them, with the launchpad it came from.
type otherBuy struct {
	Mint    string    `json:"mint"`
	Name    string    `json:"name"`
	Symbol  string    `json:"symbol"`
	Coin    string    `json:"coin,omitempty"`
	Pad     *padRef   `json:"launchpad,omitempty"`
	Buys    int       `json:"buys"`
	PaidUSD *float64  `json:"paid_usd"`
	Last    time.Time `json:"last_bought_at"`
}

func (s *Server) otherBuys(ctx context.Context, by map[string]*otherBuy, order []string) ([]otherBuy, error) {
	out := make([]otherBuy, 0, len(order))
	if len(order) == 0 {
		return out, nil
	}
	rows, err := s.DB.Query(ctx, `select m.mint, coalesce(l.name, ''), coalesce(l.symbol, ''), coalesce(l.launchpad_id, ''), coalesce(p.name, l.launchpad_id, ''),
			coalesce(l.coingecko_coin_id, (select c.coin_id from coin_platforms c where c.solana_mint = m.mint order by c.day desc limit 1), '')
		from unnest($1::text[]) m(mint) left join launches l on l.base_mint = m.mint left join launchpads p on p.id = l.launchpad_id`, order)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var m, name, sym, pad, padName, coin string
		if err := rows.Scan(&m, &name, &sym, &pad, &padName, &coin); err != nil {
			rows.Close()
			return nil, err
		}
		if o := by[m]; o != nil {
			o.Name, o.Symbol, o.Coin = name, sym, coin
			if pad != "" {
				o.Pad = &padRef{ID: pad, Name: padName}
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, m := range order {
		out = append(out, *by[m])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Last.After(out[j].Last) })
	return out, nil
}

// walletNarratives is which named narratives a pasted wallet's coins
// are in. One balances call (never recorded, kept 10 minutes in memory).
// A coin is in a narrative when it is among the coins frozen on the day the
// narrative was named; CoinGecko's coin id comes with the balance, or from
// the coin's Solana mint. The page takes each narrative's stage and numbers
// from /api/narratives/named.
func (s *Server) walletNarratives(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	addr := r.PathValue("w")
	if !validWallet(addr) {
		writeErr(w, http.StatusBadRequest, "That is not a Solana wallet address. Paste the address, not a name or a transaction.")
		return
	}
	if s.Hooks.Holdings == nil {
		writeErr(w, http.StatusServiceUnavailable, msgLater)
		return
	}
	visitor := s.reader(w, r)
	hs, total, at, err := s.Hooks.Holdings(r.Context(), addr, visitor)
	if err != nil {
		limited(w, err)
		return
	}
	out, err := s.matchHoldings(r, hs)
	if err != nil {
		writeErr(w, 500, "The narratives could not be read.")
		return
	}
	out["read_at"] = at
	out["total"] = max(total, len(hs))
	// the first launch Half-Life checked, for "launched before"
	var from *time.Time
	if err := s.DB.QueryRow(r.Context(), `select min(born_at) from launches`).Scan(&from); err == nil && from != nil {
		out["launches_from"] = from.UTC().Format("2006-01-02")
	}
	s.writeJSON(w, 200, out)
}

// TradingLine is the pool money a token from a launch needs at its last
// check to count as still trading: the launchpad pages' line.
const TradingLine = 5000.0

// holding is one token the wallet holds, in one of three groups: named (a
// coin in a narrative Half-Life named), listed (a CoinGecko coin in none),
// unlisted (no CoinGecko coin page).
type holding struct {
	Mint     string     `json:"mint,omitempty"`
	Symbol   string     `json:"symbol"`
	Name     string     `json:"name"`
	ValueUSD *float64   `json:"value_usd"`
	Group    string     `json:"group"`
	Coin     string     `json:"coin,omitempty"`
	Native   bool       `json:"native,omitempty"`
	Calls    []int64    `json:"calls,omitempty"`      // the named narratives it is in
	Groups   []string   `json:"categories,omitempty"` // CoinGecko categories Half-Life reads that hold it
	Pad      *padRef    `json:"launchpad,omitempty"`  // the launchpad it came from, when Half-Life followed its launch
	PoolUSD  *float64   `json:"pool_usd,omitempty"`   // its pool money: at Half-Life's last check when it has one (Checked set), else now
	Checked  *time.Time `json:"checked_at,omitempty"`
	Trading  *bool      `json:"trading,omitempty"` // pool money at or over TradingLine at the last check
}

type padRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type heldCoin struct {
	Coin     string   `json:"coin"`
	Symbol   string   `json:"symbol"`
	ValueUSD *float64 `json:"value_usd"`
}

type heldNarrative struct {
	CallID int64      `json:"call_id"`
	Coins  []heldCoin `json:"coins"`
	Worth  *float64   `json:"worth_usd"`
}

func (s *Server) matchHoldings(r *http.Request, hs []cg.Holding) (map[string]any, error) {
	ctx := r.Context()
	// a coin id for each holding: its own, else its Solana mint's
	var mints []string
	for _, h := range hs {
		if h.CoinID == "" && !h.Native {
			mints = append(mints, h.Mint)
		}
	}
	byMint := map[string]string{}
	if len(mints) > 0 {
		rows, err := s.DB.Query(ctx, `select distinct on (solana_mint) solana_mint, coin_id from coin_platforms where solana_mint = any($1) order by solana_mint, day desc`, mints)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var m, c string
			if rows.Scan(&m, &c) == nil {
				byMint[m] = c
			}
		}
		rows.Close()
	}
	type coin struct {
		h  cg.Holding
		id string
	}
	var coins []coin
	var ids []string
	coinOf := map[string]string{}
	for _, h := range hs {
		id := h.CoinID
		if id == "" {
			id = byMint[h.Mint]
		}
		if id != "" {
			coins = append(coins, coin{h, id})
			ids = append(ids, id)
			coinOf[h.Mint] = id
		}
	}
	rows, err := s.DB.Query(ctx, `select m.call_id, m.coin_id from narrative_call_members m join narrative_calls c on c.id = m.call_id
		where m.coin_id = any($1) order by c.day desc, c.category_id, m.rank`, ids)
	if err != nil {
		return nil, err
	}
	in := map[string][]int64{}
	var order []int64
	seen := map[int64]bool{}
	for rows.Next() {
		var id int64
		var c string
		if err := rows.Scan(&id, &c); err != nil {
			rows.Close()
			return nil, err
		}
		in[c] = append(in[c], id)
		if !seen[id] {
			seen[id] = true
			order = append(order, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	by := map[int64]*heldNarrative{}
	inAny := 0
	for _, c := range coins {
		calls := in[c.id]
		if len(calls) > 0 {
			inAny++
		}
		for _, id := range calls {
			n := by[id]
			if n == nil {
				n = &heldNarrative{CallID: id, Coins: []heldCoin{}}
				by[id] = n
			}
			n.Coins = append(n.Coins, heldCoin{Coin: c.id, Symbol: c.h.Symbol, ValueUSD: c.h.ValueUSD})
			if c.h.ValueUSD != nil {
				v := *c.h.ValueUSD
				if n.Worth != nil {
					v += *n.Worth
				}
				n.Worth = &v
			}
		}
	}
	held := make([]heldNarrative, 0, len(order))
	for _, id := range order {
		held = append(held, *by[id])
	}
	all, err := s.wholeHolding(ctx, hs, coinOf, in)
	if err != nil {
		return nil, err
	}
	var worth float64
	for _, h := range all {
		if h.ValueUSD != nil {
			worth += *h.ValueUSD
		}
	}
	return map[string]any{"tokens": len(hs), "coins": len(coins), "coins_in": inAny, "coins_out": len(coins) - inAny, "not_coins": len(hs) - len(coins),
		"held": held, "holdings": all, "worth_usd": worth, "dust_usd": DustUSD, "line_usd": TradingLine}, nil
}

// DustUSD is the worth under which a holding is folded away on the page.
const DustUSD = 1.0

// wholeHolding is every holding, largest first: named coins with their
// narratives, listed coins with the CoinGecko categories Half-Life reads
// that hold them, and unlisted tokens with the launchpad they came from and
// their pool money at Half-Life's last check.
func (s *Server) wholeHolding(ctx context.Context, hs []cg.Holding, coinOf map[string]string, in map[string][]int64) ([]holding, error) {
	out := make([]holding, 0, len(hs))
	var listed, unlisted []string
	pools := map[string]*float64{}
	for _, h := range hs {
		pools[h.Mint] = h.PoolUSD
		x := holding{Mint: h.Mint, Symbol: h.Symbol, Name: h.Name, ValueUSD: h.ValueUSD, Native: h.Native}
		switch id := coinOf[h.Mint]; {
		case h.Native:
			x.Coin = cg.SOLCoin
		case id != "":
			x.Coin = id
		}
		switch {
		case x.Coin != "" && len(in[x.Coin]) > 0:
			x.Group, x.Calls = "named", in[x.Coin]
		case x.Coin != "":
			x.Group = "listed"
			listed = append(listed, x.Coin)
		default:
			x.Group = "unlisted"
			unlisted = append(unlisted, h.Mint)
		}
		out = append(out, x)
	}
	groups := map[string][]string{}
	if len(listed) > 0 {
		rows, err := s.DB.Query(ctx, `select m.coin_id, coalesce(n.name, t.name, m.category_id) from (select distinct coin_id, category_id from category_members where coin_id = any($1)) m
			left join lateral (select name from category_snapshots c where c.category_id = m.category_id order by day desc limit 1) n on true
			left join lateral (select name from category_totals c where c.category_id = m.category_id order by day desc limit 1) t on true
			order by 1, 2`, listed)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var c, name string
			if err := rows.Scan(&c, &name); err != nil {
				rows.Close()
				return nil, err
			}
			groups[c] = append(groups[c], name)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	type launch struct {
		pad     *padRef
		pool    *float64
		checked *time.Time
	}
	launches := map[string]launch{}
	if len(unlisted) > 0 {
		rows, err := s.DB.Query(ctx, `select l.base_mint, l.launchpad_id, coalesce(p.name, l.launchpad_id), o.reserve_usd::float8, o.observed_at
			from launches l left join launchpads p on p.id = l.launchpad_id
			left join lateral (select reserve_usd, observed_at from observations where launch_id = l.id and observed_at is not null and reserve_usd is not null
				order by observed_at desc limit 1) o on true
			where l.base_mint = any($1)`, unlisted)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var m string
			var id, name *string
			var x launch
			if err := rows.Scan(&m, &id, &name, &x.pool, &x.checked); err != nil {
				rows.Close()
				return nil, err
			}
			if id != nil && *id != "" {
				x.pad = &padRef{ID: *id, Name: *name}
			}
			launches[m] = x
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	for i := range out {
		x := &out[i]
		switch x.Group {
		case "listed":
			x.Groups = groups[x.Coin]
		case "unlisted":
			// Half-Life's own last check when it followed the launch, else
			// the pool money read with the balance, now
			x.PoolUSD = pools[x.Mint]
			if l, ok := launches[x.Mint]; ok {
				x.Pad = l.pad
				if l.pool != nil {
					x.PoolUSD, x.Checked = l.pool, l.checked
				}
			}
			if x.PoolUSD != nil {
				t := *x.PoolUSD >= TradingLine
				x.Trading = &t
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].ValueUSD, out[j].ValueUSD
		if a == nil || b == nil {
			return a != nil && b == nil
		}
		return *a > *b
	})
	return out, nil
}

// reader names who a wallet check is for: the signed-in wallet in this
// browser, or else, with no session, the visitor's cookie on its network
// address. The cookie is made on a reader's first wallet check; with w nil
// (counting only) none is made.
func (s *Server) reader(w http.ResponseWriter, r *http.Request) string {
	if s.acct != nil {
		if wa := s.acct.Wallet(r); wa != "" {
			return collect.SignedIn(wa, r.UserAgent())
		}
	}
	address := r.RemoteAddr
	if s.lim != nil {
		address = s.lim.Client(r)
	}
	return collect.SignedOut(address, visitorCookie(w, r))
}

// visitorCookie is the reader's visitor id: a random value kept a year in
// a cookie of its own, made on the first visit. It names no one; it only
// tells one browser's daily checks from another's on a shared network.
func visitorCookie(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(visitorName); err == nil && len(c.Value) == 32 {
		return c.Value
	}
	if w == nil {
		return ""
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	v := hex.EncodeToString(b)
	http.SetCookie(w, &http.Cookie{Name: visitorName, Value: v, Path: "/", MaxAge: 365 * 24 * 3600, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"})
	return v
}

const visitorName = "visitor"
