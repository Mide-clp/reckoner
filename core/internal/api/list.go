package api

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/reckoner/core/internal/app"

	"github.com/mide-clp/reckoner/core/internal/reportcard"
)

// listFilter is the SQL that picks a report card row's appearances.
var listFilter = map[string]string{
	"trending_pools":        `a.list = 'trending_pools'`,
	"trending_search_pools": `a.list = 'trending_search_pools'`,
	"new_pools":             `a.list = 'new_pools'`,
	"search_trending":       `a.list = 'search_trending'`,
	"gainers":               `a.list = 'top_gainers_losers' and a.side = 'gainers'`,
	"losers":                `a.list = 'top_gainers_losers' and a.side = 'losers'`,
}

type listToken struct {
	Member    string             `json:"member"`
	Kind      string             `json:"kind"`
	Name      *string            `json:"name"`
	Symbol    *string            `json:"symbol"`
	BaseMint  *string            `json:"base_mint"`
	FirstSeen time.Time          `json:"first_seen_at"`
	Rank      int                `json:"first_rank"`
	Price0    *float64           `json:"price_then"`
	Reserve0  *float64           `json:"money_then"`
	At        map[string]reading `json:"at"`
}

// reading is one check of a token. Change is the change the list's numbers
// count (-1 once its pool emptied), nil when the check is not counted; How
// says which, in reportcard's words.
type reading struct {
	Status  string   `json:"status"`
	Change  *float64 `json:"change"`
	How     string   `json:"how,omitempty"`
	Reserve *float64 `json:"money"`
}

// PublicDays is how many days of a list's history every reader sees.
const PublicDays = 7

type wholeHistory struct{}

// held keeps an answer in memory so it can be written out in another form.
type held struct {
	h    http.Header
	code int
	body bytes.Buffer
}

func (h *held) Header() http.Header         { return h.h }
func (h *held) WriteHeader(code int)        { h.code = code }
func (h *held) Write(b []byte) (int, error) { return h.body.Write(b) }

// listHistory is one list's whole history for a signed-in reader: as JSON,
// or with .csv as a file of one line a day.
func (s *Server) listHistory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, asCSV := strings.CutSuffix(r.PathValue("id"), ".csv")
	r.SetPathValue("id", id)
	r = r.WithContext(context.WithValue(r.Context(), wholeHistory{}, true))
	if !asCSV {
		s.list(w, r)
		return
	}
	rec := &held{h: http.Header{}, code: 200}
	s.list(rec, r)
	var out struct {
		Days []struct {
			Day    string   `json:"day"`
			Tokens int      `json:"tokens"`
			N24    int      `json:"n_24h"`
			Mean24 *float64 `json:"mean_24h"`
			Lo24   *float64 `json:"lo_24h"`
			Hi24   *float64 `json:"hi_24h"`
			Gone   int      `json:"gone"`
			GoneOf int      `json:"gone_of"`
		} `json:"days"`
	}
	if rec.code != 200 || json.Unmarshal(rec.body.Bytes(), &out) != nil {
		writeErr(w, http.StatusNotFound, "There is no list at this address.")
		return
	}
	num := func(v *float64) string {
		if v == nil {
			return ""
		}
		return strconv.FormatFloat(*v, 'f', 6, 64)
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+app.Slug+`-`+id+`.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"day", "tokens_that_appeared", "tokens_a_day_old", "average_change_a_day_later", "likely_low", "likely_high", "gone_within_a_day", "gone_counted_over"})
	for _, d := range out.Days {
		_ = cw.Write([]string{d.Day, strconv.Itoa(d.Tokens), strconv.Itoa(d.N24), num(d.Mean24), num(d.Lo24), num(d.Hi24), strconv.Itoa(d.Gone), strconv.Itoa(d.GoneOf)})
	}
	cw.Flush()
}

// list is one list: its days, each with how many tokens first appeared and
// that day's record on Solana. For one day (?day=, the latest by default) it
// gives every token with its price and pool money then, and its readings at
// 1, 6 and 24 hours. Only followed tokens count: Solana coins, and new pools
// by the rule.
func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	where, ok := listFilter[id]
	if !ok {
		writeErr(w, 404, "There is no list at this address.")
		return
	}
	ctx := r.Context()
	cond := where + ` and a.followed and (a.kind = 'pool' or exists (select 1 from coin_platforms p where p.coin_id = a.member))`
	rows, err := s.DB.Query(ctx, `select a.day::text, count(*), d.sha256, d.memo_status, d.memo_signature, d.memo_block_time from list_appearances a
		left join day_records d on d.day = a.day and d.kind = case when exists (select 1 from day_records x
			where x.day = a.day and x.kind = 'lists' and x.memo_status = 'confirmed') then 'lists' else 'edition' end where `+cond+` group by a.day, d.sha256, d.memo_status, d.memo_signature, d.memo_block_time order by a.day desc`)
	if err != nil {
		writeErr(w, 500, "The list could not be read.")
		return
	}
	type dayJSON struct {
		Day       string     `json:"day"`
		Tokens    int        `json:"tokens"`
		SHA256    *string    `json:"sha256"`
		Memo      *string    `json:"memo_status"`
		Signature *string    `json:"signature"`
		WrittenAt *time.Time `json:"written_at"`
		// the day's own result: the average change a day later with its likely
		// range, and how many were gone within a day
		N24    int      `json:"n_24h"`
		Mean24 *float64 `json:"mean_24h"`
		Lo24   *float64 `json:"lo_24h"`
		Hi24   *float64 `json:"hi_24h"`
		Gone   int      `json:"gone"`
		GoneOf int      `json:"gone_of"`
		// stretches of the day when the list was not saved
		Gaps []listGap `json:"gaps,omitempty"`
	}
	days := []dayJSON{}
	for rows.Next() {
		var d dayJSON
		if err := rows.Scan(&d.Day, &d.Tokens, &d.SHA256, &d.Memo, &d.Signature, &d.WrittenAt); err != nil {
			rows.Close()
			writeErr(w, 500, "The list could not be read.")
			return
		}
		days = append(days, d)
	}
	rows.Close()
	// a reader who is not signed in sees the newest PublicDays days; the
	// whole history is the signed-in reader's
	whole, _ := ctx.Value(wholeHistory{}).(bool)
	older := 0
	if !whole && len(days) > PublicDays {
		older = len(days) - PublicDays
		days = days[:PublicDays]
	}
	// each day shown gets its own numbers, counted the way the lists table
	// counts them (the newest 14 without the whole history)
	for i := range days {
		if i >= 14 && !whole {
			break
		}
		from, err := time.Parse("2006-01-02", days[i].Day)
		if err != nil {
			continue
		}
		in, err := s.dayTokens(ctx, from)
		if err != nil || in[id] == nil {
			continue
		}
		c := reportcard.Compute(in[id].Tokens, 1)
		h := c.At["24h"]
		days[i].N24, days[i].Gone, days[i].GoneOf = h.N, c.Gone, c.GoneOf
		if !h.TooFew {
			m := h.Mean
			days[i].Mean24 = &m
			if c.HasRange {
				lo, hi := c.Lo24, c.Hi24
				days[i].Lo24, days[i].Hi24 = &lo, &hi
			}
		}
	}
	// a stretch with no saved read, more than three times the list's usual
	// interval (15 minutes; gainers and losers hourly), is said on its day
	src, usual := id, 15*time.Minute
	if id == "gainers" || id == "losers" {
		src, usual = "top_gainers_losers", time.Hour
	}
	if grows, err := s.DB.Query(ctx, `select prev, fetched_at from (select fetched_at, lag(fetched_at) over (order by fetched_at) prev
		from list_snapshots where list = $1 and status = 200) x where fetched_at - prev > $2::interval order by prev`, src, fmt.Sprintf("%d minutes", int((3*usual).Minutes())+5)); err == nil {
		for grows.Next() {
			var from, to time.Time
			if grows.Scan(&from, &to) != nil {
				continue
			}
			from, to = from.UTC(), to.UTC()
			for i := range days {
				if days[i].Day == from.Format("2006-01-02") {
					g := listGap{From: from.Format("15:04"), To: to.Format("15:04")}
					if to.Format("2006-01-02") != days[i].Day {
						g.To = "24:00"
					}
					days[i].Gaps = append(days[i].Gaps, g)
				}
			}
		}
		grows.Close()
	}
	day := r.URL.Query().Get("day")
	if day == "" && len(days) > 0 {
		day = days[0].Day
	}
	toks := []listToken{}
	if day != "" {
		if _, err := time.Parse("2006-01-02", day); err != nil {
			writeErr(w, 400, "The day must look like 2026-12-05.")
			return
		}
		trs, err := s.DB.Query(ctx, `select a.id, a.member, a.kind, m.name, m.symbol, a.base_mint, a.first_seen_at, a.first_rank, a.price_usd::float8, a.reserve_usd::float8,
			f.horizon, f.status, f.price_usd::float8, f.reserve_usd::float8 from list_appearances a
			left join lateral (select name, symbol from list_members x where x.member = a.member and x.list = a.list and x.fetched_at = a.first_seen_at limit 1) m on true
			left join followups f on f.appearance_id = a.id
			where `+cond+` and a.day = $1::date
			order by a.first_seen_at, a.first_rank, a.id, f.horizon`, day)
		if err != nil {
			writeErr(w, 500, "The list could not be read.")
			return
		}
		at := map[int64]int{}
		var counted []reportcard.Token
		for trs.Next() {
			var aid int64
			var t listToken
			var h, st *string
			var p, res *float64
			if err := trs.Scan(&aid, &t.Member, &t.Kind, &t.Name, &t.Symbol, &t.BaseMint, &t.FirstSeen, &t.Rank, &t.Price0, &t.Reserve0, &h, &st, &p, &res); err != nil {
				trs.Close()
				writeErr(w, 500, "The list could not be read.")
				return
			}
			i, seen := at[aid]
			if !seen {
				t.At = map[string]reading{}
				toks = append(toks, t)
				counted = append(counted, reportcard.Token{Pool: t.Kind == "pool", Price0: t.Price0, Reserve0: t.Reserve0})
				i = len(toks) - 1
				at[aid] = i
			}
			if h != nil {
				toks[i].At[*h] = reading{Status: *st, Reserve: res}
				counted[i].Readings = append(counted[i].Readings, reportcard.Reading{Horizon: *h, Status: *st, Price: p, Reserve: res})
			}
		}
		trs.Close()
		// each change as the list's numbers count it
		for i := range toks {
			for h, rd := range toks[i].At {
				c, how := counted[i].Outcome(h)
				if how == reportcard.Counted || how == reportcard.Lost {
					rd.Change = &c
				}
				rd.How = how
				toks[i].At[h] = rd
			}
		}
	}
	s.writeJSON(w, 200, map[string]any{"id": id, "days": days, "day": day, "tokens": toks, "cluster": s.S.Cluster, "older_days": older})
}

// listDays keeps each day's tokens for a few minutes: every list's page asks
// for the same days, and readings land every 5 minutes.
var listDays struct {
	sync.Mutex
	m map[listDayKey]listDayVal
}

type listDayKey struct {
	db  any
	day time.Time
}

type listDayVal struct {
	at time.Time
	in map[string]*reportcard.Input
}

func (s *Server) dayTokens(ctx context.Context, day time.Time) (map[string]*reportcard.Input, error) {
	k := listDayKey{s.DB, day}
	listDays.Lock()
	v, ok := listDays.m[k]
	listDays.Unlock()
	if ok && time.Since(v.at) < listsCardTTL {
		return v.in, nil
	}
	in, err := reportcard.Load(ctx, s.DB, day, day.Add(24*time.Hour))
	if err != nil {
		return nil, err
	}
	listDays.Lock()
	if listDays.m == nil {
		listDays.m = map[listDayKey]listDayVal{}
	}
	listDays.m[k] = listDayVal{time.Now(), in}
	listDays.Unlock()
	return in, nil
}

// listGap is a stretch of a day, in UTC clock times, when a list was not saved.
type listGap struct {
	From string `json:"from"`
	To   string `json:"to"`
}
