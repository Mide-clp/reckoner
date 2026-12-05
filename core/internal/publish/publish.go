// Package publish turns what was read (model.Data) into what is published:
// life tables per launchpad, cohort and definition, the launch-to-listing
// funnel, runners, causes of death, safety-check splits, sectors, buyers,
// and one figure per published number with its sentence and sources.
// It is pure: the same data and as_of give the same result.
package publish

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/half-life/core/internal/figures"
	"github.com/mide-clp/half-life/core/internal/lifetable"
	"github.com/mide-clp/half-life/core/internal/model"
	"github.com/mide-clp/half-life/core/internal/note"
)

// All is the launchpad id for every launchpad together.
const All = "all"

// HeadlineAge is the age the hanging figure is printed at.
const HeadlineAge = "7d"

// Week is one cohort: launches born Monday 00:00 UTC to the next Monday.
type Week struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"` // the Sunday, for print; the week ends at From+7d
	N    int       `json:"n"`
	// First is the earliest launch in the week (zero when none), so a week
	// still running names the days it really has (copy deck bug 1).
	First time.Time `json:"first,omitempty"`
	// Partial marks the week still in progress: listed so a reader can see
	// how its tokens are doing so far, never the cohort, never an edition.
	Partial bool `json:"partial,omitempty"`
}

// firstBorn is the earliest launch among ls, or zero.
func firstBorn(ls []lifetable.Launch) time.Time {
	var t time.Time
	for _, l := range ls {
		if t.IsZero() || l.BornAt.Before(t) {
			t = l.BornAt
		}
	}
	return t.UTC()
}

// Key is the week's id, its Monday.
func (w Week) Key() string { return w.From.Format("2006-01-02") }

// End is the instant the week ends.
func (w Week) End() time.Time { return w.From.AddDate(0, 0, 7) }

// Label is "30 Nov to 6 Dec".
func (w Week) Label() string { return note.Short(w.From) + " to " + note.Short(w.To) }

// Monday is the start of t's week.
func Monday(t time.Time) time.Time {
	t = t.UTC()
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	off := (int(d.Weekday()) + 6) % 7
	return d.AddDate(0, 0, -off)
}

// PadInfo is a launchpad as published.
type PadInfo struct {
	model.Pad
	N            int      `json:"n"`
	LineStyle    string   `json:"line_style"`
	SampledShare *float64 `json:"sampled_share"`
	// BornEstimate is how many tokens the launchpad's venues made in the
	// cohort week, estimated from the sampled share; N is how many of them
	// Half-Life followed (design review finding 6: "tokens made" is this,
	// never N).
	BornEstimate *int `json:"born_estimate"`
}

// Cause is one cause of death with its count and share of deaths.
type Cause struct {
	Cause     string          `json:"cause"`
	Label     string          `json:"label"`
	Term      string          `json:"term"`
	Count     int             `json:"count"`
	Share     lifetable.Share `json:"share"`
	ExampleTx string          `json:"example_tx"`
	FigureID  string          `json:"figure_id"`
}

// Death is one launch's death at one floor.
type Death struct {
	Launch int64
	Floor  string
	Age    string
	Cause  string
	Tx     string
}

// CheckRow is one outcome of one safety check.
type CheckRow struct {
	Outcome    string          `json:"outcome"`
	Label      string          `json:"label"`
	N          int             `json:"n"`
	Survival7d lifetable.Share `json:"survival_7d"`
	FigureID   string          `json:"figure_id"`
}

// CheckSplit is one safety check and its outcomes.
type CheckSplit struct {
	CheckID  string        `json:"check_id"`
	Label    string        `json:"label"`
	Term     string        `json:"term"`
	Rows     []CheckRow    `json:"rows"`
	Sentence note.Sentence `json:"sentence"`
}

// SectorRow is one sector's launches and their survival.
type SectorRow struct {
	ID         string          `json:"id"`
	Launches   int             `json:"launches"`
	Survival7d lifetable.Share `json:"survival_7d"`
	FigureID   string          `json:"figure_id"`
}

// Buyer is one wallet with enough early buys.
type Buyer struct {
	Wallet     string    `json:"wallet"`
	EarlyBuys  int       `json:"early_buys"`
	Known      int       `json:"known"`
	Alive7d    int       `json:"alive_7d"`
	Share      float64   `json:"share"`
	Lo         float64   `json:"lo"`
	Hi         float64   `json:"hi"`
	Launchpads []string  `json:"launchpads"`
	LastSeen   time.Time `json:"last_seen"`
}

// DayRow is one day of birth in the cohort grid.
type DayRow struct {
	Day   string    `json:"day"`
	N     int       `json:"n"`
	Cells []DayCell `json:"cells"`
}

// DayCell is one age of one day of birth.
type DayCell struct {
	Age      string   `json:"age"`
	Survival *float64 `json:"survival"`
	N        int      `json:"n"`
	NotYet   bool     `json:"not_yet"`
	Reason   string   `json:"reason,omitempty"`
}

// Result is everything published as of one time.
type Result struct {
	AsOf       time.Time
	Kind       string // live, recorded, synthetic
	Cohort     Week
	Weeks      []Week
	Pads       []PadInfo
	Tables     map[string]lifetable.Table // TableKey(pad, def, week)
	Funnels    map[string]lifetable.Funnel
	Runners    map[string]lifetable.Share
	Figures    map[string]figures.Figure
	Causes     map[string][]Cause // pad|definition
	Deaths     []Death
	Checks     map[string][]CheckSplit // pad
	Sectors    []SectorRow
	NoSector   SectorRow
	Buyers     []Buyer // never served in public: wallet addresses are personal
	BuyerBands []BuyerBand
	BaseShare  *float64 // the bands' base: later launches with a recorded early buy alive at 7 days
	// BandsRankedBefore splits the record: wallets are ranked on launches
	// born before it and the bands report launches born from it on
	BandsRankedBefore *time.Time
	Data              *model.Data
	SampledShare      *float64
	BornEstimate      *int // all launchpads, the cohort week
}

// TableKey names one table.
func TableKey(pad, def, week string) string { return pad + "|" + def + "|" + week }

var lineStyles = []string{"solid", "dashed", "dotted", "dashdot", "longdash"}

// Compute publishes data as of its AsOf, with the last full week as the
// cohort. When no token launched in that week was checked (sampling began
// again on 2 Dec 2026, with no earlier data), the cohort is the newest week
// that has tokens, still in progress, so no page opens on an empty week.
// Editions call ComputeFor with a full week and never take this path.
func Compute(d *model.Data, kind string) *Result {
	full := Monday(d.AsOf).AddDate(0, 0, -7)
	var newest time.Time
	has := false
	for _, l := range d.Launches {
		w := Monday(l.BornAt)
		if w.Equal(full) {
			has = true
			break
		}
		if w.After(newest) && !w.After(Monday(d.AsOf)) {
			newest = w
		}
	}
	if !has && !newest.IsZero() {
		r := ComputeFor(d, kind, newest)
		r.Cohort.Partial = newest.After(full)
		return r
	}
	return ComputeFor(d, kind, full)
}

// ComputeFor publishes with the cohort week starting at cohort (a Monday).
func ComputeFor(d *model.Data, kind string, cohort time.Time) *Result {
	asOf := d.AsOf
	r := &Result{AsOf: asOf, Kind: kind, Tables: map[string]lifetable.Table{}, Funnels: map[string]lifetable.Funnel{},
		Runners: map[string]lifetable.Share{}, Figures: map[string]figures.Figure{}, Causes: map[string][]Cause{},
		Checks: map[string][]CheckSplit{}, Data: d}

	// Weeks with launches, oldest first; the cohort is the last full week.
	cur := Monday(cohort)
	byWeek := map[string][]lifetable.Launch{}
	byPadWeek := map[string][]lifetable.Launch{}
	for _, l := range d.Launches {
		w := Monday(l.BornAt).Format("2006-01-02")
		byWeek[w] = append(byWeek[w], l)
		byPadWeek[l.Launchpad+"|"+w] = append(byPadWeek[l.Launchpad+"|"+w], l)
	}
	for k := range byWeek {
		from, _ := time.Parse("2006-01-02", k)
		// the week in progress is listed as partial; it is never the cohort
		partial := from.After(Monday(asOf).AddDate(0, 0, -7))
		r.Weeks = append(r.Weeks, Week{From: from, To: from.AddDate(0, 0, 6), N: len(byWeek[k]), First: firstBorn(byWeek[k]), Partial: partial})
	}
	sort.Slice(r.Weeks, func(i, j int) bool { return r.Weeks[i].From.Before(r.Weeks[j].From) })
	ck := cur.Format("2006-01-02")
	r.Cohort = Week{From: cur, To: cur.AddDate(0, 0, 6), N: len(byWeek[ck]), First: firstBorn(byWeek[ck])}

	// Launchpads, largest in the cohort first.
	for _, p := range d.Pads {
		pi := PadInfo{Pad: p, N: len(byPadWeek[p.ID+"|"+r.Cohort.Key()])}
		pi.SampledShare, pi.BornEstimate = r.ShareAndBorn(p.ID, r.Cohort.From)
		r.Pads = append(r.Pads, pi)
	}
	sort.SliceStable(r.Pads, func(i, j int) bool {
		if r.Pads[i].N != r.Pads[j].N {
			return r.Pads[i].N > r.Pads[j].N
		}
		return r.Pads[i].ID < r.Pads[j].ID
	})
	for i := range r.Pads {
		r.Pads[i].LineStyle = lineStyles[i%len(lineStyles)]
	}
	r.SampledShare, r.BornEstimate = r.ShareAndBorn(All, r.Cohort.From)

	// Life tables, funnels and runners per launchpad and week.
	scopes := append([]string{All}, padIDs(r.Pads)...)
	for _, w := range r.Weeks {
		for _, pad := range scopes {
			ls := byWeek[w.Key()]
			if pad != All {
				ls = byPadWeek[pad+"|"+w.Key()]
			}
			for _, def := range lifetable.Definitions {
				t := lifetable.Compute(ls, def, asOf)
				t.Launchpad, t.From, t.To = pad, w.From, w.End()
				r.Tables[TableKey(pad, def.Key, w.Key())] = t
				r.tableFigures(t, w, ls)
			}
			fk := pad + "|" + w.Key()
			r.Funnels[fk] = lifetable.ComputeFunnel(ls, asOf)
			r.Runners[fk] = lifetable.Runners(ls)
			r.funnelFigures(pad, w)
		}
	}

	// The all-launchpads tables are the launchpads' tables weighted by
	// their estimated births (review finding 4).
	for _, w := range r.Weeks {
		for _, def := range lifetable.Definitions {
			var parts []lifetable.Table
			var weights []float64
			for _, p := range r.Pads {
				t, ok := r.Tables[TableKey(p.ID, def.Key, w.Key())]
				if !ok || t.N == 0 {
					continue
				}
				_, births := r.WeekShare(p.ID, w.From)
				if births <= 0 {
					births = float64(t.N)
				}
				parts = append(parts, t)
				weights = append(weights, births)
			}
			t := lifetable.Stratify(parts, weights, def)
			t.Launchpad, t.From, t.To = All, w.From, w.End()
			r.Tables[TableKey(All, def.Key, w.Key())] = t
			r.tableFigures(t, w, byWeek[w.Key()])
		}
	}

	r.computeDeaths()
	r.computeChecks()
	r.computeSectors()
	r.computeBuyers()
	return r
}

func padIDs(ps []PadInfo) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.ID)
	}
	return out
}

// ShareAndBorn is a week's sampled share and estimated births, rounded;
// births are nil when the share is not known.
func (r *Result) ShareAndBorn(pad string, from time.Time) (*float64, *int) {
	sh, births := r.WeekShare(pad, from)
	if sh == nil || births <= 0 {
		return sh, nil
	}
	b := int(math.Round(births))
	return sh, &b
}

// WeekShare is the part of a launchpad's births in the week starting at
// from that the sample holds, and the week's estimated births. Time with
// no slot read (the service was down, or before it started) counts as
// none covered. For All, the launchpads' shares weighted by births.
func (r *Result) WeekShare(pad string, from time.Time) (*float64, float64) {
	to := from.AddDate(0, 0, 7)
	if to.After(r.AsOf) {
		to = r.AsOf
	}
	total := to.Sub(from).Minutes()
	if total <= 0 {
		return nil, 0
	}
	covered := map[string]float64{}
	births := map[string]float64{}
	seen := false
	for _, s := range r.Data.Slots {
		if s.Start.Before(from) || !s.Start.Before(to) || (pad != All && s.Pad != pad) {
			continue
		}
		seen = true
		covered[s.Pad] += s.Coverage() * float64(s.Minutes)
		births[s.Pad] += s.Births()
	}
	if !seen {
		return nil, 0
	}
	if pad != All {
		v := covered[pad] / total
		return &v, births[pad] * total / math.Max(1, sumMinutes(r.Data.Slots, pad, from, to))
	}
	var b, taken float64
	for p, c := range covered {
		share := c / total
		if share <= 0 {
			continue
		}
		// births over the whole week, scaled up from the covered time
		est := births[p] * total / math.Max(1, sumMinutes(r.Data.Slots, p, from, to))
		b += est
		taken += est * share
	}
	if b == 0 {
		return nil, 0
	}
	v := taken / b
	return &v, b
}

func sumMinutes(ss []model.Slot, pad string, from, to time.Time) float64 {
	var m float64
	for _, s := range ss {
		if s.Pad == pad && !s.Start.Before(from) && s.Start.Before(to) {
			m += float64(s.Minutes)
		}
	}
	return m
}

// PadName names a launchpad id.
func (r *Result) PadName(id string) string {
	if id == All {
		return "Solana"
	}
	for _, p := range r.Pads {
		if p.ID == id {
			return p.Name
		}
	}
	return id
}

// Pad finds a launchpad.
func (r *Result) Pad(id string) (PadInfo, bool) {
	for _, p := range r.Pads {
		if p.ID == id {
			return p, true
		}
	}
	return PadInfo{}, false
}

// SurvivalID is the figure id of one table row.
func SurvivalID(pad, def, week, age string) string {
	return fmt.Sprintf("surv.%s.%s.%s.%s", pad, def, week, age)
}

// HalfLifeID is the figure id of a table's half-life.
func HalfLifeID(pad, def, week string) string {
	return fmt.Sprintf("halflife.%s.%s.%s", pad, def, week)
}

// FunnelID is the figure id of one funnel stage.
func FunnelID(pad, week, stage string) string {
	return fmt.Sprintf("funnel.%s.%s.%s", pad, week, stage)
}

// RunnersID is the figure id of the runners share.
func RunnersID(pad, week string) string { return fmt.Sprintf("runners.%s.%s", pad, week) }

func (r *Result) hashes(ls []lifetable.Launch, ages ...string) []string {
	h := figures.HashSet{}
	for _, l := range ls {
		for _, a := range ages {
			h.Add(r.Data.Hashes[l.ID][a])
		}
	}
	return h.Sorted()
}

func defText(def lifetable.Definition) string { return def.Means }

const notYetText = " A token too young to have reached the age is left out of it, never counted as still trading. A check taken outside its window (10% of the age either side) is left out."

func (r *Result) tableFigures(t lifetable.Table, w Week, ls []lifetable.Launch) {
	def, _ := lifetable.DefinitionByKey(t.Definition)
	for _, row := range t.Rows {
		id := SurvivalID(t.Launchpad, t.Definition, w.Key(), row.Age)
		s := lifetable.Share{K: row.Alive, N: row.AtRisk, Value: row.Survival, Lo: row.Lo, Hi: row.Hi, Reason: row.Reason}
		title := fmt.Sprintf("%s at %s, %s, born %s", upper(def.Name), note.AgeWords(row.Age), r.PadName(t.Launchpad), w.Label())
		f := figures.FromShare(id, title, s, figures.Scope{Launchpad: t.Launchpad, Definition: t.Definition, From: w.From, To: w.End(), Age: row.Age}, r.AsOf)
		f.Definition = defText(def) + notYetText
		f.Counts = map[string]int{"launches": t.N, "at_risk": row.AtRisk, "alive": row.Alive, "dead": row.Dead, "died_at_this_age": row.Deaths, "not_yet": row.NotYet, "unread": row.Unread}
		f.Hashes = r.hashes(ls, upTo(row.Age)...)
		if s.Value == nil {
			f.Sentence = note.TooFew(s.N)
		} else {
			f.Sentence = fmt.Sprintf("Of %s tokens that reached %s, %s %s (likely range %s).", note.Thousands(int64(s.N)), note.AgeWords(row.Age), note.Pct(*s.Value), note.AliveWords(def), note.Range(*s.Lo, *s.Hi))
		}
		r.Figures[id] = f
	}
	hid := HalfLifeID(t.Launchpad, t.Definition, w.Key())
	sc := figures.Scope{Launchpad: t.Launchpad, Definition: t.Definition, From: w.From, To: w.End()}
	title := fmt.Sprintf("Half-life, %s, launched %s", r.PadName(t.Launchpad), w.Label())
	var f figures.Figure
	switch t.HalfLife {
	case "":
		f = figures.Missing(hid, title, "too young: an age before half were gone has too few tokens", sc, r.AsOf)
	case "over_30d":
		f = figures.Missing(hid, title, "over 30 days: fewer than half were gone at every age", sc, r.AsOf)
	default:
		f = figures.Figure{ID: hid, Title: title, Value: t.HalfLifeHours, Unit: "hours", Source: "life_tables", AsOf: r.AsOf, Scope: sc}
		f.Sentence = fmt.Sprintf("Half were gone by %s.", "the "+note.AgeAdj(t.HalfLife)+" check")
	}
	n := t.N
	f.N = &n
	f.Definition = "Half-life is the first check at which half the tokens or more are gone. " + defText(def)
	f.Counts = map[string]int{"launches": t.N}
	r.Figures[hid] = f
}

func upTo(age string) []string {
	var out []string
	for _, a := range lifetable.Ages {
		out = append(out, a.Key)
		if a.Key == age {
			break
		}
	}
	return out
}

func (r *Result) funnelFigures(pad string, w Week) {
	fk := pad + "|" + w.Key()
	fu := r.Funnels[fk]
	sc := func(stage string) figures.Scope {
		return figures.Scope{Launchpad: pad, Definition: "liquid_5k", From: w.From, To: w.End(), Split: "funnel:" + stage}
	}
	name := r.PadName(pad)
	for _, st := range []struct {
		stage string
		v     int
		title string
	}{
		{"launched", fu.Launched, "Tokens followed"},
		{"graduated", fu.Graduated, "Graduated to an open pool"},
		{"liquid_7d", fu.Liquid7d, "Still trading at 7 days"},
		{"listed", fu.Listed, "Listed on CoinGecko"},
	} {
		id := FunnelID(pad, w.Key(), st.stage)
		f := figures.Count(id, fmt.Sprintf("%s, %s, born %s", st.title, name, w.Label()), st.v, sc(st.stage), r.AsOf)
		f.Definition = "Each token is counted once, at the furthest step it reached by the time of the check. Still trading at 7 days counts only tokens a week old."
		f.Counts["old_enough_7d"] = fu.Old7d
		r.Figures[id] = f
	}
	rs := r.Runners[fk]
	id := RunnersID(pad, w.Key())
	f := figures.FromShare(id, fmt.Sprintf("Runners, %s, launched %s", name, w.Label()), rs,
		figures.Scope{Launchpad: pad, Definition: "liquid_5k", From: w.From, To: w.End(), Split: "runner"}, r.AsOf)
	f.Definition = fmt.Sprintf("A runner is a token whose price stood at %.0f times its first check or more at two checks in a row. Its pool must hold at least %s. Checks are taken at fixed ages, so a spike between two checks is not seen. A token with fewer than three checks that read a price is left out.", lifetable.RunnerMultiple, note.FormatUSD(lifetable.RunnerFloorUSD))
	r.Figures[id] = f
}

// Headline is the hanging figure for a launchpad (or All) and definition.
type Headline struct {
	FigureID string          `json:"figure_id"`
	Age      string          `json:"age"`
	Share    lifetable.Share `json:"share"`
	Label    string          `json:"label"`
	// Period names the tokens the share is of; Weighted says the share is
	// weighted by launchpad, so Share.K over Share.N is not the share
	Period   string     `json:"period"`
	Weighted bool       `json:"weighted"`
	Due      *string    `json:"due"`
	DueAt    *time.Time `json:"-"`
}

// HeadlineFor is the 7-day share of the cohort, or when it is due.
func (r *Result) HeadlineFor(pad, def string) Headline {
	t := r.Tables[TableKey(pad, def, r.Cohort.Key())]
	row, _ := t.RowAt(HeadlineAge)
	d, _ := lifetable.DefinitionByKey(def)
	label := d.Name + " after 7 days"
	h := Headline{FigureID: SurvivalID(pad, def, r.Cohort.Key(), HeadlineAge), Age: HeadlineAge, Label: label, Period: "tokens born " + r.Cohort.Label(), Weighted: t.Weighted,
		Share: lifetable.Share{K: row.Alive, N: row.AtRisk, Value: row.Survival, Lo: row.Lo, Hi: row.Hi, Reason: row.Reason}}
	if row.Survival == nil && row.AtRisk < lifetable.MinSample {
		// Due when the 30th launch of the cohort turns 7 days old.
		var born []time.Time
		for _, l := range r.Data.Launches {
			if (pad == All || l.Launchpad == pad) && !l.BornAt.Before(r.Cohort.From) && l.BornAt.Before(r.Cohort.End()) {
				born = append(born, l.BornAt)
			}
		}
		sort.Slice(born, func(i, j int) bool { return born[i].Before(born[j]) })
		if len(born) >= lifetable.MinSample {
			at := born[lifetable.MinSample-1].Add(7 * 24 * time.Hour)
			if at.After(r.AsOf) {
				s := note.Short(at)
				h.Due, h.DueAt = &s, &at
			}
		}
	}
	return h
}

// SentenceFor is the page's headline sentence.
func (r *Result) SentenceFor(pad, def string) note.Sentence {
	h := r.HeadlineFor(pad, def)
	t := r.Tables[TableKey(pad, def, r.Cohort.Key())]
	d, _ := lifetable.DefinitionByKey(def)
	return note.Survival{Scope: r.PadName(pad), From: r.Cohort.From, To: r.Cohort.To, N: t.N, Age: HeadlineAge, Def: d,
		Share: h.Share, HalfLife: t.HalfLife, Due: h.DueAt, AsOf: r.AsOf, Kind: r.Kind,
		FigureIDs: []string{h.FigureID, HalfLifeID(pad, def, r.Cohort.Key())}}.Build()
}

// upper capitalises a phrase's first letter for a title.
func upper(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
