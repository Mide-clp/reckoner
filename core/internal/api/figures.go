package api

import (
	"context"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/half-life/core/internal/app"
	"github.com/mide-clp/half-life/core/internal/lifetable"
	"github.com/mide-clp/half-life/core/internal/note"
	"github.com/mide-clp/half-life/core/internal/publish"
)

type cohortJSON struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Label string `json:"label"`
	N     int    `json:"n"`
	// First: the day of the week's earliest launch, empty when none
	First string `json:"first,omitempty"`
	// FirstAt: the earliest launch's time, for when each age is first due
	FirstAt *time.Time `json:"first_at,omitempty"`
	// Partial: the week is still in progress
	Partial bool `json:"partial"`
}

func cohortOf(w publish.Week) cohortJSON {
	c := cohortJSON{From: w.Key(), To: w.To.Format("2006-01-02"), Label: w.Label(), N: w.N, Partial: w.Partial}
	if !w.First.IsZero() {
		c.First = w.First.Format("2006-01-02")
		f := w.First.UTC()
		c.FirstAt = &f
	}
	return c
}

type paused struct {
	Paused bool
	At     *time.Time
}

func (s *Server) pausedState(ctx context.Context) paused {
	var p paused
	_ = s.DB.QueryRow(ctx, `select paused, paused_at from collect_state`).Scan(&p.Paused, &p.At)
	return p
}

// strip is the line under the nameplate: replay, synthetic, paused.
func (s *Server) strip(p paused) string {
	switch {
	case s.S.Kind == "synthetic":
		return "Synthetic data. Made up for this demo, not recorded from CoinGecko. Set on " + longDate(s.S.RecordedOn) + "."
	case s.S.Mode == "replay":
		return "Reprint. Recorded on " + longDate(s.S.RecordedOn) + "."
	case p.Paused && p.At != nil:
		return "Paused. Collecting was paused at " + note.Clock(*p.At) + " on " + note.Date(*p.At) + "."
	case p.Paused:
		return "Paused. Collecting is paused."
	}
	return ""
}

func longDate(day string) string {
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return day
	}
	return note.Date(t)
}

func (s *Server) meta(w http.ResponseWriter, r *http.Request) {
	res, _ := s.result()
	p := s.pausedState(r.Context())
	var last any
	var id int
	var week time.Time
	if err := s.DB.QueryRow(r.Context(), `select id, week_of from editions order by week_of desc limit 1`).Scan(&id, &week); err == nil {
		last = map[string]any{"id": id, "week_of": week.Format("2006-01-02")}
	}
	var rec any
	if s.S.RecordedOn != "" {
		rec = s.S.RecordedOn
	}
	s.mu.RLock()
	e := s.erratum
	s.mu.RUnlock()
	var strip any
	if t := s.strip(p); t != "" {
		strip = t
	}
	s.writeJSON(w, 200, map[string]any{
		"app": app.Name, "mode": s.S.Mode, "data_kind": s.S.Kind, "recorded_on": rec,
		"as_of": res.AsOf, "read_at": res.AsOf, "paused": p.Paused, "paused_at": p.At,
		"cohort": cohortOf(res.Cohort), "sampled_share": res.SampledShare,
		// every count names its population (design review finding 6): the
		// cohort's followed tokens are cohort.n, its estimated births
		// born_estimate; followed_since_start is every week together
		"born_estimate": res.BornEstimate, "followed_since_start": len(res.Data.Launches),
		"attribution": app.Attribution, "attribution_url": app.AttributionURL,
		"last_edition": last, "erratum": e, "strip": strip,
		"method_version": app.MethodVersion,
		"definitions":    lifetable.Definitions, "ages": agesOut(res),
		"first_figure": firstFigures(res),
		"older_cohorts": map[string]any{"on": false,
			"note": "Tokens launched before Half-Life began to check are not read. For pools launched 7 days ago, CoinGecko returns about one in five. That is 184 pump.fun pools a half-hour, against 650 to 2,400 launched in a half-hour now. At 30 days it returns almost none, by a rule Half-Life cannot see. A table of that remainder would be biased. Each age's numbers start when the tokens checked reach it (first_figure). Checked 3 December 2026."},
	})
}

// firstFigures is, for each age, when its first figure can be printed:
// when the MinSample-th sampled launch reaches it ("from <date>").
// agesOut is the reading ages, each saying whether any week has a figure
// at it yet: a screen draws only those (design review finding 6, five
// ages or six).
func agesOut(res *publish.Result) []map[string]any {
	has := map[string]bool{}
	for _, t := range res.Tables {
		for _, row := range t.Rows {
			if row.Survival != nil {
				has[row.Age] = true
			}
		}
	}
	var out []map[string]any
	for _, a := range lifetable.Ages {
		out = append(out, map[string]any{"key": a.Key, "label": a.Label, "hours": a.Dur.Hours(), "has_figure": has[a.Key]})
	}
	return out
}

func firstFigures(res *publish.Result) map[string]*time.Time {
	born := make([]time.Time, 0, len(res.Data.Launches))
	for _, l := range res.Data.Launches {
		born = append(born, l.BornAt)
	}
	sort.Slice(born, func(i, j int) bool { return born[i].Before(born[j]) })
	out := map[string]*time.Time{}
	for _, a := range lifetable.Ages {
		if len(born) < lifetable.MinSample {
			out[a.Key] = nil
			continue
		}
		at := born[lifetable.MinSample-1].Add(a.Dur)
		out[a.Key] = &at
	}
	return out
}

type padJSON struct {
	publish.PadInfo
	HalfLife      string                     `json:"half_life"`
	HalfLifeHours *float64                   `json:"half_life_hours"`
	Survival      map[string]lifetable.Share `json:"survival"`
	Runners       lifetable.Share            `json:"runners"`
	RunnersID     string                     `json:"runners_figure_id"`
	FigureID      string                     `json:"figure_id"`
}

func padOut(res *publish.Result, p publish.PadInfo, def string) padJSON {
	t := res.Tables[publish.TableKey(p.ID, def, res.Cohort.Key())]
	out := padJSON{PadInfo: p, HalfLife: t.HalfLife, HalfLifeHours: t.HalfLifeHours, Survival: map[string]lifetable.Share{},
		Runners: res.Runners[p.ID+"|"+res.Cohort.Key()], RunnersID: publish.RunnersID(p.ID, res.Cohort.Key()),
		FigureID: publish.SurvivalID(p.ID, def, res.Cohort.Key(), publish.HeadlineAge)}
	for _, row := range t.Rows {
		out.Survival[row.Age] = lifetable.Share{K: row.Alive, N: row.AtRisk, Value: row.Survival, Lo: row.Lo, Hi: row.Hi, Reason: row.Reason}
	}
	return out
}

func (s *Server) launchpads(w http.ResponseWriter, r *http.Request) {
	res, _ := s.result()
	c := choice(r)
	var pads []padJSON
	var readAt *time.Time
	for _, p := range res.Pads {
		pads = append(pads, padOut(res, p, c.Def.Key))
		if p.ReadAt != nil && (readAt == nil || p.ReadAt.After(*readAt)) {
			readAt = p.ReadAt
		}
	}
	others := []map[string]string{}
	rows, err := s.DB.Query(r.Context(), `select distinct lp.dex_id from launch_pools lp
		where not exists (select 1 from launchpads p where lp.dex_id = any(p.dex_ids)) order by 1`)
	if err == nil {
		for rows.Next() {
			var d string
			if rows.Scan(&d) == nil {
				others = append(others, map[string]string{"dex_id": d, "why": "This venue is not tied to one launchpad, so it is not guessed."})
			}
		}
		rows.Close()
	}
	s.writeJSON(w, 200, map[string]any{"definition": c.Def.Key, "floor": c.Floor, "alive": c.Alive,
		"cohort": cohortOf(res.Cohort), "as_of": res.AsOf, "launchpads": pads, "mapping_read_at": readAt, "other_venues": others})
}

type rowJSON struct {
	lifetable.Row
	FigureID string `json:"figure_id"`
}

type tableJSON struct {
	Launchpad string `json:"launchpad"`
	Name      string `json:"name"`
	N         int    `json:"n"` // tokens followed in the week
	// the period the table is of (product review finding 10): every
	// figure says which tokens it counts
	From    string `json:"from"`
	To      string `json:"to"`
	Period  string `json:"period"`
	Partial bool   `json:"partial"`
	// Weighted: the all-launchpads shares are the launchpads' shares
	// weighted by how many tokens each made, so a share is not alive over
	// reached; print "based on N tokens", never "k of N"
	Weighted bool `json:"weighted"`
	// HalfGoneBy is the half-life as the span the checks support
	HalfGoneBy    string        `json:"half_gone_by"`
	BornEstimate  *int          `json:"born_estimate"`
	SampledShare  *float64      `json:"sampled_share"`
	LineStyle     string        `json:"line_style"`
	Rows          []rowJSON     `json:"rows"`
	HalfLife      string        `json:"half_life"`
	HalfLifeHours *float64      `json:"half_life_hours"`
	HalfLifeID    string        `json:"half_life_figure_id"`
	Sentence      note.Sentence `json:"sentence"`
}

func tableOut(res *publish.Result, pad, def string, w publish.Week) tableJSON {
	t := res.Tables[publish.TableKey(pad, def, w.Key())]
	out := tableJSON{Launchpad: pad, Name: res.PadName(pad), N: t.N, HalfLife: t.HalfLife, HalfLifeHours: t.HalfLifeHours,
		HalfLifeID: publish.HalfLifeID(pad, def, w.Key())}
	out.SampledShare, out.BornEstimate = res.ShareAndBorn(pad, w.From)
	out.From, out.To, out.Period, out.Partial = w.Key(), w.To.Format("2006-01-02"), w.Label(), w.Partial
	out.Weighted, out.HalfGoneBy = t.Weighted, note.HalfSpan(t.HalfLife)
	if p, ok := res.Pad(pad); ok {
		out.LineStyle = p.LineStyle
	} else {
		out.LineStyle = "solid"
	}
	for _, row := range t.Rows {
		out.Rows = append(out.Rows, rowJSON{Row: row, FigureID: publish.SurvivalID(pad, def, w.Key(), row.Age)})
	}
	if w.From.Equal(res.Cohort.From) {
		out.Sentence = res.SentenceFor(pad, def)
	}
	return out
}

// week is the cohort asked for, or the latest when none is; false when
// one is asked for that has no tables.
func (s *Server) week(res *publish.Result, r *http.Request) (publish.Week, bool) {
	c := r.URL.Query().Get("cohort")
	if c == "" || c == res.Cohort.Key() {
		return res.Cohort, true
	}
	for _, w := range res.Weeks {
		if w.Key() == c {
			return w, true
		}
	}
	return publish.Week{}, false
}

func (s *Server) lifeTables(w http.ResponseWriter, r *http.Request) {
	res, _ := s.result()
	c := choice(r)
	wk, ok := s.week(res, r)
	if !ok {
		// a week with no launches has no tables: say so rather than answer
		// with another week's (the launchpad table's Since last week reads this)
		writeErr(w, http.StatusNotFound, "There are no life tables for that week: no tokens launched in it were checked.")
		return
	}
	var ids []string
	if q := r.URL.Query().Get("launchpads"); q != "" {
		ids = strings.Split(q, ",")
	} else {
		for _, p := range res.Pads {
			ids = append(ids, p.ID)
		}
	}
	var tables []tableJSON
	for _, id := range ids {
		if _, ok := res.Pad(id); ok {
			tables = append(tables, tableOut(res, id, c.Def.Key, wk))
		}
	}
	weeks := []cohortJSON{}
	for _, x := range res.Weeks {
		weeks = append(weeks, cohortOf(x))
	}
	s.writeJSON(w, 200, map[string]any{"definition": c.Def.Key, "floor": c.Floor, "alive": c.Alive, "cohort": cohortOf(wk), "weeks": weeks,
		"as_of": res.AsOf, "headline": res.HeadlineFor(publish.All, c.Def.Key), "sentence": res.SentenceFor(publish.All, c.Def.Key),
		"all": tableOut(res, publish.All, c.Def.Key, wk), "tables": tables})
}

func (s *Server) launchpad(w http.ResponseWriter, r *http.Request) {
	res, _ := s.result()
	c := choice(r)
	p, ok := res.Pad(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "There is no launchpad with that name.")
		return
	}
	k := res.Cohort.Key()
	fu := res.Funnels[p.ID+"|"+k]
	ids := map[string]string{}
	for _, st := range []string{"launched", "graduated", "liquid_7d", "listed"} {
		ids[st] = publish.FunnelID(p.ID, k, st)
	}
	q := "launchpads=" + p.ID + "&floor=" + strconv.Itoa(c.Floor) + "&alive=" + c.Alive
	s.writeJSON(w, 200, map[string]any{
		"launchpad": padOut(res, p, c.Def.Key), "cohort": cohortOf(res.Cohort), "as_of": res.AsOf,
		"definition": c.Def.Key, "floor": c.Floor, "alive": c.Alive,
		"headline": res.HeadlineFor(p.ID, c.Def.Key), "sentence": res.SentenceFor(p.ID, c.Def.Key),
		"table": tableOut(res, p.ID, c.Def.Key, res.Cohort), "all": tableOut(res, publish.All, c.Def.Key, res.Cohort),
		"funnel": map[string]any{"launched": fu.Launched, "graduated": fu.Graduated, "liquid_7d": fu.Liquid7d, "listed": fu.Listed, "old_7d": fu.Old7d,
			"figure_ids": ids, "sentence": note.Funnel(p.Name, fu.Launched, fu.Graduated, fu.Listed, res.AsOf, res.Kind,
				[]string{ids["launched"], ids["graduated"], ids["listed"]})},
		"runners": res.Runners[p.ID+"|"+k], "runners_figure_id": publish.RunnersID(p.ID, k),
		"runners_sentence": note.Runners(p.Name, res.Runners[p.ID+"|"+k], res.AsOf, res.Kind, []string{publish.RunnersID(p.ID, k)}),
		"embed_url":        "/embed/curve?" + q, "card_url": "/card/launchpad/" + p.ID + ".png",
	})
}

// cohorts is the cohort grid: one row per day of birth, newest first.
func (s *Server) cohorts(w http.ResponseWriter, r *http.Request) {
	res, _ := s.result()
	c := choice(r)
	pad := r.URL.Query().Get("launchpad")
	byDay := map[string][]lifetable.Launch{}
	for _, l := range res.Data.Launches {
		if pad != "" && pad != publish.All && l.Launchpad != pad {
			continue
		}
		byDay[l.BornAt.Format("2006-01-02")] = append(byDay[l.BornAt.Format("2006-01-02")], l)
	}
	var days []string
	for d := range byDay {
		days = append(days, d)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(days)))
	if len(days) > 14 {
		days = days[:14]
	}
	type cell struct {
		Age      string   `json:"age"`
		Survival *float64 `json:"survival"`
		Lo       *float64 `json:"lo"`
		Hi       *float64 `json:"hi"`
		N        int      `json:"n"`
		NotYet   bool     `json:"not_yet"`
		Reason   string   `json:"reason,omitempty"`
	}
	type row struct {
		Day   string `json:"day"`
		N     int    `json:"n"`
		Cells []cell `json:"cells"`
	}
	out := []row{}
	for _, d := range days {
		t := lifetable.Compute(byDay[d], c.Def, res.AsOf)
		rw := row{Day: d, N: t.N}
		for _, x := range t.Rows {
			rw.Cells = append(rw.Cells, cell{Age: x.Age, Survival: x.Survival, Lo: x.Lo, Hi: x.Hi, N: x.AtRisk, NotYet: x.AtRisk == 0 && x.NotYet > 0, Reason: x.Reason})
		}
		out = append(out, rw)
	}
	s.writeJSON(w, 200, map[string]any{"definition": c.Def.Key, "launchpad": pad, "rows": out,
		"note": "Each day of birth is its own small group, so many cells have too few tokens to print a share."})
}

func (s *Server) checks(w http.ResponseWriter, r *http.Request) {
	res, _ := s.result()
	pad := r.URL.Query().Get("launchpad")
	if pad == "" {
		pad = publish.All
	}
	sub := 0
	var ages []float64 // minutes from birth to the check, one per launch
	for _, l := range res.Data.Launches {
		cs := res.Data.Checks[l.ID]
		if (pad == publish.All || l.Launchpad == pad) && len(cs) > 0 {
			sub++
			ages = append(ages, cs[0].ReadAt.Sub(l.BornAt).Minutes())
		}
	}
	// the checks are read when a launch is sampled, not at its birth
	var age map[string]any
	if len(ages) > 0 {
		sort.Float64s(ages)
		age = map[string]any{"min_minutes": math.Round(ages[0]), "median_minutes": math.Round(ages[len(ages)/2]), "max_minutes": math.Round(ages[len(ages)-1])}
	}
	s.writeJSON(w, 200, map[string]any{"launchpad": pad, "subsample": sub, "checks": res.Checks[pad], "age_at_check": age,
		"note": "Five safety checks are run on some of the tokens checked. Each runs when the token is first checked, ten minutes to two hours after launch (age_at_check), not at launch. By then holder shares may already show early trading. CoinGecko's holder numbers are in beta, as its documentation says."})
}

func (s *Server) deaths(w http.ResponseWriter, r *http.Request) {
	res, _ := s.result()
	c := choice(r)
	pad := r.URL.Query().Get("launchpad")
	if pad == "" {
		pad = publish.All
	}
	def := c.Def.Key
	if c.Def.Trading {
		def = "liquid_5k"
	}
	causes := res.Causes[pad+"|"+def]
	dead := 0
	for _, x := range causes {
		dead += x.Count
	}
	s.writeJSON(w, 200, map[string]any{"launchpad": pad, "definition": def, "cohort": cohortOf(res.Cohort), "dead": dead, "causes": causes,
		"note": "CoinGecko reports liquidity events for PumpSwap and Meteora DAMM v2 only. A token gone on any other venue is “not covered”. One whose pool has not been read since is “not read”. Neither is folded into “faded away”. A removal's transaction signature is shown because it is the evidence for “liquidity removed”, a claim about the pool. Early buys' signatures are never shown: they lead to the buyers."})
}

func (s *Server) figure(w http.ResponseWriter, r *http.Request) {
	res, _ := s.result()
	id := r.PathValue("id")
	f, ok := res.Figures[id]
	if !ok {
		writeErr(w, 404, "There is no figure with that id.")
		return
	}
	type source struct {
		Hash      string    `json:"hash"`
		URL       string    `json:"url"`
		FetchedAt time.Time `json:"fetched_at"`
		Bytes     int       `json:"bytes"`
	}
	srcs := []source{}
	limit := f.Hashes
	if len(limit) > 50 {
		limit = limit[:50]
	}
	if len(limit) > 0 {
		rows, err := s.DB.Query(r.Context(), `select hash, url, fetched_at, bytes from responses where hash = any($1) order by fetched_at desc`, limit)
		if err == nil {
			for rows.Next() {
				var x source
				if rows.Scan(&x.Hash, &x.URL, &x.FetchedAt, &x.Bytes) == nil {
					srcs = append(srcs, x)
				}
			}
			rows.Close()
		}
	}
	s.writeJSON(w, 200, map[string]any{"figure": f, "sources": srcs, "sources_total": len(f.Hashes),
		"pools_href": "/api/pools?figure=" + id, "data_kind": s.S.Kind})
}
