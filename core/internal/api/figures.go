package api

import (
	"context"
	"net/http"
	"sort"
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

// strip is the line under the nameplate: only while updates are paused.
func (s *Server) strip(p paused) string {
	switch {
	case p.Paused && p.At != nil:
		return "Updates are paused since " + note.Clock(*p.At) + " on " + note.Date(*p.At) + ". The numbers are as they stood then."
	case p.Paused:
		return "Updates are paused. The numbers are as they stood then."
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
	s.mu.RLock()
	e := s.erratum
	s.mu.RUnlock()
	// the first half hour whose launches were all read
	var every *time.Time
	_ = s.DB.QueryRow(r.Context(), `select full_read_from from collect_state`).Scan(&every)
	var strip any
	if t := s.strip(p); t != "" {
		strip = t
	}
	s.writeJSON(w, 200, map[string]any{
		"app":   app.Name,
		"as_of": res.AsOf, "read_at": res.AsOf, "paused": p.Paused, "paused_at": p.At,
		"cohort": cohortOf(res.Cohort), "every_launch_from": every,
		// every count names its population: the cohort's tokens are
		// cohort.n; followed_since_start is every week together. For weeks
		// before every launch was read, the part read and the week's births
		"sampled_share": res.SampledShare, "born_estimate": res.BornEstimate,
		"followed_since_start": len(res.Data.Launches),
		"attribution":          app.Attribution, "attribution_url": app.AttributionURL,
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
// at it yet: a screen draws only those.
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

type rowJSON struct {
	lifetable.Row
	FigureID string `json:"figure_id"`
}

type tableJSON struct {
	Launchpad string `json:"launchpad"`
	Name      string `json:"name"`
	N         int    `json:"n"` // tokens followed in the week
	// the period the table is of: every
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
