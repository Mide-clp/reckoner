package api

import (
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/mide-clp/half-life/core/internal/account"
)

// What a signed-in reader follows. Nothing here is shown to anyone else.

// MaxFollowedWallets is how many wallets one reader may follow.
const MaxFollowedWallets = 10

// visitGap: opening the panel again within this long is the same visit.
const visitGap = 30 * time.Minute

type followed struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

func (s *Server) followingOf(r *http.Request, wa string) (map[string][]followed, error) {
	out := map[string][]followed{"wallet": {}, "launchpad": {}, "narrative": {}}
	rows, err := s.DB.Query(r.Context(), `select f.kind, f.target, coalesce(
			case f.kind when 'launchpad' then (select p.name from launchpads p where p.id = f.target)
				when 'narrative' then (select c.name from narrative_calls c where c.id::text = f.target) end, '')
		from following f where f.wallet = $1 order by f.created_at`, wa)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind string
		var f followed
		if err := rows.Scan(&kind, &f.ID, &f.Name); err != nil {
			return nil, err
		}
		out[kind] = append(out[kind], f)
	}
	return out, rows.Err()
}

func (s *Server) following(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	out, err := s.followingOf(r, walletOf(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, msgLater)
		return
	}
	s.writeJSON(w, 200, map[string]any{"wallets": out["wallet"], "launchpads": out["launchpad"], "narratives": out["narrative"], "max_wallets": MaxFollowedWallets})
}

// follow adds (PUT) or removes (DELETE) one thing the reader follows.
func (s *Server) follow(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	wa, kind, target := walletOf(r), r.PathValue("kind"), r.PathValue("target")
	ctx := r.Context()
	if r.Method == http.MethodDelete {
		if _, err := s.DB.Exec(ctx, `delete from following where wallet = $1 and kind = $2 and target = $3`, wa, kind, target); err != nil {
			writeErr(w, http.StatusInternalServerError, msgLater)
			return
		}
		// keep nothing for a wallet that nobody follows
		_ = account.DropUnfollowed(ctx, s.DB)
		s.writeJSON(w, 200, map[string]any{"following": false})
		return
	}
	var known bool
	switch kind {
	case "wallet":
		if known = validWallet(target); known {
			var n int
			_ = s.DB.QueryRow(ctx, `select count(*) from following where wallet = $1 and kind = 'wallet' and target <> $2`, wa, target).Scan(&n)
			if n >= MaxFollowedWallets {
				writeErr(w, http.StatusConflict, "Up to "+strconv.Itoa(MaxFollowedWallets)+" wallets can be followed. Stop following one to add another.")
				return
			}
		}
	case "launchpad":
		_ = s.DB.QueryRow(ctx, `select exists (select 1 from launchpads where id = $1)`, target).Scan(&known)
	case "narrative":
		if id, err := strconv.ParseInt(target, 10, 64); err == nil {
			_ = s.DB.QueryRow(ctx, `select exists (select 1 from narrative_calls where id = $1)`, id).Scan(&known)
		}
	}
	if !known {
		writeErr(w, http.StatusNotFound, "There is nothing to follow at that address.")
		return
	}
	if _, err := s.DB.Exec(ctx, `insert into following (wallet, kind, target, created_at) values ($1, $2, $3, $4) on conflict do nothing`, wa, kind, target, time.Now().UTC()); err != nil {
		writeErr(w, http.StatusInternalServerError, msgLater)
		return
	}
	s.writeJSON(w, 200, map[string]any{"following": true})
}

// change is one row of "Since your last visit": something that happened to
// a thing the reader follows.
type change struct {
	Kind     string    `json:"kind"` // launchpad, narrative, editions
	ID       string    `json:"id,omitempty"`
	Name     string    `json:"name"`
	Sentence string    `json:"sentence"`
	At       time.Time `json:"at"`
	Href     string    `json:"href"`
}

func count(n int, one, many string) string {
	if n == 1 {
		return "One " + one
	}
	return commas(n) + " " + many
}

// lastVisit records this look at the panel and answers the visit before it
// (nil on the first). A second look within half an hour is the same visit.
func (s *Server) lastVisit(r *http.Request, wa string, record bool) *time.Time {
	ctx, now := r.Context(), time.Now().UTC()
	var seen time.Time
	var before *time.Time
	err := s.DB.QueryRow(ctx, `select seen_at, before_at from reader_visits where wallet = $1`, wa).Scan(&seen, &before)
	if !record {
		return before
	}
	switch {
	case err != nil:
		_, _ = s.DB.Exec(ctx, `insert into reader_visits (wallet, seen_at) values ($1, $2) on conflict do nothing`, wa, now)
	case now.Sub(seen) > visitGap:
		before = &seen
		_, _ = s.DB.Exec(ctx, `update reader_visits set before_at = seen_at, seen_at = $2 where wallet = $1`, wa, now)
	}
	return before
}

// since is what happened to the launchpads and narratives a reader follows
// since their last visit, newest first. Opening it is the visit.
func (s *Server) since(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	wa, ctx := walletOf(r), r.Context()
	before := s.lastVisit(r, wa, true)
	f, err := s.followingOf(r, wa)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, msgLater)
		return
	}
	items := []change{}
	out := map[string]any{"first_visit": before == nil, "following": f}
	if before == nil {
		out["items"] = items
		s.writeJSON(w, 200, out)
		return
	}
	out["since"] = *before
	for _, p := range f["launchpad"] {
		// a launchpad's own launches and those of the sites that launch through it
		var n, moved int
		var last *time.Time
		_ = s.DB.QueryRow(ctx, `select count(*), count(*) filter (where l.graduated_at > $2), max(l.born_at)
			from launches l where (l.launchpad_id = $1 or l.launchpad_id like $1 || '-%') and l.born_at > $2`, p.ID, *before).Scan(&n, &moved, &last)
		if n == 0 || last == nil {
			continue
		}
		say := count(n, "token launched", "tokens launched") + " since then."
		if moved > 0 {
			say += " " + count(moved, "of them has moved to an open pool.", "of them have moved to an open pool.")
		}
		items = append(items, change{Kind: "launchpad", ID: p.ID, Name: p.Name, Sentence: say, At: *last, Href: "/launchpad/" + p.ID})
	}
	day := before.Format("2006-01-02")
	for _, c := range f["narrative"] {
		id, _ := strconv.ParseInt(c.ID, 10, 64)
		href := "/narratives/" + c.ID
		rows, err := s.DB.Query(ctx, `select t.day, t.from_stage, t.to_stage from narrative_stages t where t.call_id = $1 and t.day > $2::date and t.from_stage <> t.to_stage order by t.day`, id, day)
		if err == nil {
			for rows.Next() {
				var d time.Time
				var from, to string
				if rows.Scan(&d, &from, &to) == nil {
					items = append(items, change{Kind: "narrative", ID: c.ID, Name: c.Name, Sentence: "It went from " + from + " to " + to + ".", At: d, Href: href})
				}
			}
			rows.Close()
		}
		rows, err = s.DB.Query(ctx, `select k.day, count(*) from narrative_checks k where k.call_id = $1 and k.day > $2::date and k.read and not k.holds group by 1 order by 1`, id, day)
		if err == nil {
			for rows.Next() {
				var d time.Time
				var n int
				if rows.Scan(&d, &n) == nil {
					items = append(items, change{Kind: "narrative", ID: c.ID, Name: c.Name, Sentence: count(n, "warning sign was hit that day.", "warning signs were hit that day."), At: d, Href: href})
				}
			}
			rows.Close()
		}
		rows, err = s.DB.Query(ctx, `select o.computed_at, o.days from narrative_outcomes o where o.call_id = $1 and o.computed_at > $2 order by 1`, id, *before)
		if err == nil {
			for rows.Next() {
				var at time.Time
				var days int
				if rows.Scan(&at, &days) == nil {
					items = append(items, change{Kind: "narrative", ID: c.ID, Name: c.Name, Sentence: "Its " + strconv.Itoa(days) + "-day check came due.", At: at, Href: href})
				}
			}
			rows.Close()
		}
	}
	for _, fw := range f["wallet"] {
		bs, err := s.followedBuys(ctx, fw.ID, *before, time.Now().UTC())
		if err != nil || len(bs) == 0 {
			continue
		}
		say, _ := buysSay(bs, "since then")
		items = append(items, change{Kind: "wallet", ID: fw.ID, Name: shortWallet(fw.ID), Sentence: say, At: bs[len(bs)-1].At, Href: "/wallet/" + fw.ID})
	}
	var eds int
	var edAt *time.Time
	_ = s.DB.QueryRow(ctx, `select count(*), max(made_at) from day_records where kind = 'edition' and made_at > $1`, *before).Scan(&eds, &edAt)
	if eds > 0 && edAt != nil {
		items = append(items, change{Kind: "editions", Name: "Editions", Sentence: count(eds, "daily edition was sealed since then.", "daily editions were sealed since then."), At: *edAt, Href: "/editions"})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].At.After(items[j].At) })
	out["more"] = 0
	if len(items) > 8 {
		out["more"] = len(items) - 8
		items = items[:8]
	}
	out["items"] = items
	s.writeJSON(w, 200, out)
}

// mineOn is what an edition's day held for the things a reader follows: a
// followed launchpad's launches that day and a followed narrative's stage
// change. It also has warning signs hit or checks due that day. It is the
// reader's own view and is never part of the sealed files.
func (s *Server) mineOn(r *http.Request, f map[string][]followed, day time.Time) []change {
	ctx, end := r.Context(), day.AddDate(0, 0, 1)
	items := []change{}
	for _, p := range f["launchpad"] {
		var n, moved int
		_ = s.DB.QueryRow(ctx, `select count(*), count(*) filter (where l.graduated_at is not null) from launches l
			where (l.launchpad_id = $1 or l.launchpad_id like $1 || '-%') and l.born_at >= $2 and l.born_at < $3`, p.ID, day, end).Scan(&n, &moved)
		if n == 0 {
			continue
		}
		say := count(n, "token launched that day.", "tokens launched that day.")
		if moved > 0 {
			say += " " + count(moved, "has moved to an open pool since.", "have moved to an open pool since.")
		}
		items = append(items, change{Kind: "launchpad", ID: p.ID, Name: p.Name, Sentence: say, At: day, Href: "/launchpad/" + p.ID})
	}
	for _, c := range f["narrative"] {
		id, _ := strconv.ParseInt(c.ID, 10, 64)
		href := "/narratives/" + c.ID
		var from, to string
		if s.DB.QueryRow(ctx, `select from_stage, to_stage from narrative_stages where call_id = $1 and day = $2::date and from_stage <> to_stage limit 1`, id, day).Scan(&from, &to) == nil {
			items = append(items, change{Kind: "narrative", ID: c.ID, Name: c.Name, Sentence: "It went from " + from + " to " + to + ".", At: day, Href: href})
		}
		var hit int
		_ = s.DB.QueryRow(ctx, `select count(*) from narrative_checks where call_id = $1 and day = $2::date and read and not holds`, id, day).Scan(&hit)
		if hit > 0 {
			items = append(items, change{Kind: "narrative", ID: c.ID, Name: c.Name, Sentence: count(hit, "warning sign was hit that day.", "warning signs were hit that day."), At: day, Href: href})
		}
		var days int
		if s.DB.QueryRow(ctx, `select o.days from narrative_outcomes o join narrative_calls c on c.id = o.call_id where o.call_id = $1 and c.day + o.days = $2::date limit 1`, id, day).Scan(&days) == nil {
			items = append(items, change{Kind: "narrative", ID: c.ID, Name: c.Name, Sentence: "Its " + strconv.Itoa(days) + "-day check came due.", At: day, Href: href})
		}
	}
	// a followed wallet's day counts when something it bought was on a list
	for _, fw := range f["wallet"] {
		bs, err := s.followedBuys(ctx, fw.ID, day, end)
		if err != nil || len(bs) == 0 {
			continue
		}
		if say, listed := buysSay(bs, "that day"); listed > 0 {
			items = append(items, change{Kind: "wallet", ID: fw.ID, Name: shortWallet(fw.ID), Sentence: say, At: day, Href: "/wallet/" + fw.ID})
		}
	}
	return items
}

// myEditions marks, for the reader alone, the editions that carry news
// about what they follow and those sealed since their last visit.
func (s *Server) myEditions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	wa := walletOf(r)
	f, err := s.followingOf(r, wa)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, msgLater)
		return
	}
	last := s.lastVisit(r, wa, false)
	type mark struct {
		ForYou []string `json:"for_you"`
		New    bool     `json:"new"`
	}
	days := map[string]mark{}
	rows, err := s.DB.Query(r.Context(), `select day, made_at from day_records where kind = 'edition' order by day desc limit 60`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, msgLater)
		return
	}
	type ed struct{ day, made time.Time }
	var eds []ed
	for rows.Next() {
		var e ed
		if rows.Scan(&e.day, &e.made) == nil {
			eds = append(eds, e)
		}
	}
	rows.Close()
	newCount := 0
	for _, e := range eds {
		m := mark{ForYou: []string{}, New: last != nil && e.made.After(*last)}
		seen := map[string]bool{}
		for _, it := range s.mineOn(r, f, e.day) {
			if !seen[it.Kind+it.ID] {
				seen[it.Kind+it.ID] = true
				m.ForYou = append(m.ForYou, it.Name)
			}
		}
		if m.New && len(m.ForYou) > 0 {
			newCount++
		}
		days[e.day.Format("2006-01-02")] = m
	}
	s.writeJSON(w, 200, map[string]any{"days": days, "new": newCount, "follows": len(f["launchpad"])+len(f["narrative"])+len(f["wallet"]) > 0})
}

// myEdition is "What you follow, on this day" for one edition.
func (s *Server) myEdition(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	day, err := time.Parse("2006-01-02", r.PathValue("day"))
	if err != nil {
		writeErr(w, 404, "There is no edition for that day.")
		return
	}
	f, err := s.followingOf(r, walletOf(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, msgLater)
		return
	}
	s.writeJSON(w, 200, map[string]any{"mine": s.mineOn(r, f, day)})
}
