// Package editions freezes a week's tables into one data file, fingerprints
// it, exports its files with a manifest, and anchors the fingerprint on
// Solana when a publisher key is loaded.
//
// Carried from crypto-research-harness: meme/core/internal/digest (the
// reader bounded by as_of, Doc.Sum over canonical JSON, and the clock test)
// and meme/core/internal/archive (export, manifest, verify), cut to one
// export per edition with no encryption. No code in this package reads the
// clock: every query is bounded by the edition's as_of.
package editions

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/half-life/core/internal/app"
	"github.com/mide-clp/half-life/core/internal/lifetable"
	"github.com/mide-clp/half-life/core/internal/model"
	"github.com/mide-clp/half-life/core/internal/note"
	"github.com/mide-clp/half-life/core/internal/publish"
)

// FreezeMinute is when the weekly freeze runs, Mondays 00:30 UTC.
const FreezeMinute = 30

// AsOfFor is the freeze time for the edition of a cohort week: the Monday
// two weeks after the week starts, at 00:30 UTC, so every launch in the
// cohort has reached its 7-day reading.
func AsOfFor(weekOf time.Time) time.Time {
	return publish.Monday(weekOf).AddDate(0, 0, 14).Add(FreezeMinute * time.Minute)
}

// WeekFor is the cohort week an edition frozen at asOf covers.
func WeekFor(asOf time.Time) time.Time {
	return publish.Monday(asOf.Add(-FreezeMinute*time.Minute)).AddDate(0, 0, -14)
}

// FigureValue is one figure as frozen.
type FigureValue struct {
	Value  *float64 `json:"value"`
	Lo     *float64 `json:"lo"`
	Hi     *float64 `json:"hi"`
	N      *int     `json:"n"`
	Unit   string   `json:"unit"`
	Reason *string  `json:"reason"`
	Title  string   `json:"title"`
}

// TableValue is one frozen life table.
type TableValue struct {
	Launchpad  string          `json:"launchpad"`
	Name       string          `json:"name"`
	Definition string          `json:"definition"`
	N          int             `json:"n"`
	HalfLife   string          `json:"half_life"`
	Rows       []lifetable.Row `json:"rows"`
	InputHash  string          `json:"input_hash"`
}

// Dataset is the one data file of an edition: the bytes whose SHA-256 is
// the edition's fingerprint and goes in the memo.
type Dataset struct {
	App           string                      `json:"app"`
	Edition       int                         `json:"edition"`
	MethodVersion int                         `json:"method_version"`
	WeekOf        string                      `json:"week_of"`
	CohortFrom    string                      `json:"cohort_from"`
	CohortTo      string                      `json:"cohort_to"`
	AsOf          time.Time                   `json:"as_of"`
	DataKind      string                      `json:"data_kind"`
	Attribution   string                      `json:"attribution"`
	Launches      int                         `json:"launches"`
	Note          []string                    `json:"note"`
	Headline      publish.Headline            `json:"headline"`
	Tables        []TableValue                `json:"tables"`
	Funnels       map[string]lifetable.Funnel `json:"funnels"`
	Runners       map[string]lifetable.Share  `json:"runners"`
	Figures       map[string]FigureValue      `json:"figures"`
	Mood          []model.MoodDay             `json:"mood"`
	Sources       Sources                     `json:"sources"`
	// the week's Lists and Narratives, under the same seal (A11)
	Lists      *ListsSection `json:"lists,omitempty"`
	Narratives *NarrSection  `json:"narratives,omitempty"`
}

// Sources says how many CoinGecko answers the edition was counted from, and
// fingerprints their list; the list itself is the edition's sources.txt,
// one answer fingerprint per line.
type Sources struct {
	Answers    int    `json:"answers"`
	ListSHA256 string `json:"list_sha256"` // the SHA-256 of sources.txt
	list       []string
}

// Build makes the dataset from data read as of the edition's as_of.
func Build(id int, d *model.Data, mc *model.Context, kind string) (*Dataset, *publish.Result) {
	week := WeekFor(d.AsOf)
	r := publish.ComputeFor(d, kind, week)
	from := FirstSampled(d, week)
	ds := &Dataset{App: app.Name, Edition: id, MethodVersion: app.MethodVersion, WeekOf: week.Format("2006-01-02"),
		CohortFrom: from.Format("2006-01-02"),
		CohortTo:   week.AddDate(0, 0, 6).Format("2006-01-02"), AsOf: d.AsOf, DataKind: kind, Attribution: app.Attribution,
		Launches: r.Cohort.N, Funnels: map[string]lifetable.Funnel{}, Runners: map[string]lifetable.Share{}, Figures: map[string]FigureValue{}}
	ds.Headline = r.HeadlineFor(publish.All, lifetable.DefaultDefinition)
	wk := r.Cohort.Key()
	scopes := []string{publish.All}
	for _, p := range r.Pads {
		scopes = append(scopes, p.ID)
	}
	for _, s := range scopes {
		for _, def := range lifetable.Definitions {
			t := r.Tables[publish.TableKey(s, def.Key, wk)]
			ds.Tables = append(ds.Tables, TableValue{Launchpad: s, Name: r.PadName(s), Definition: def.Key, N: t.N, HalfLife: t.HalfLife, Rows: t.Rows, InputHash: t.InputHash})
		}
		ds.Funnels[s] = r.Funnels[s+"|"+wk]
		ds.Runners[s] = r.Runners[s+"|"+wk]
	}
	// Every figure of the cohort week.
	hashes := map[string]bool{}
	for id, f := range r.Figures {
		if !strings.Contains(id, "."+wk) {
			continue
		}
		ds.Figures[id] = FigureValue{Value: f.Value, Lo: f.Lo, Hi: f.Hi, N: f.N, Unit: f.Unit, Reason: f.Reason, Title: f.Title}
		for _, h := range f.Hashes {
			hashes[h] = true
		}
	}
	list := make([]string, 0, len(hashes))
	for h := range hashes {
		list = append(list, h)
	}
	sort.Strings(list)
	sum := sha256.Sum256([]byte(strings.Join(list, "\n")))
	ds.Sources = Sources{Answers: len(list), ListSHA256: hex.EncodeToString(sum[:]), list: list}
	for _, m := range mc.Mood {
		if !m.Day.Before(week) && m.Day.Before(week.AddDate(0, 0, 7)) {
			ds.Mood = append(ds.Mood, m)
		}
	}
	ds.Note = weeklyNote(r, week, from)
	return ds, r
}

// FirstSampled is the first day of the cohort week with a sample slot: the
// week's Monday, or a later day when sampling began during the week (the
// first week of a new install).
func FirstSampled(d *model.Data, week time.Time) time.Time {
	end := week.AddDate(0, 0, 7)
	first := end
	for _, s := range d.Slots {
		if !s.Start.Before(week) && s.Start.Before(first) {
			first = s.Start
		}
	}
	if first.Equal(end) {
		return week
	}
	return first.UTC().Truncate(24 * time.Hour)
}

// weeklyNote is at most six sentences, every number filled from a stored
// figure: the headline, its range and half-life, then the largest
// launchpads' 7-day shares, after a first line when the week was only
// partly sampled.
func weeklyNote(r *publish.Result, week, from time.Time) []string {
	s := r.SentenceFor(publish.All, lifetable.DefaultDefinition)
	var lines []string
	if from.After(week) {
		// said first, so the six-sentence cap never drops it
		lines = append(lines, fmt.Sprintf("Half-Life began to check on %s, so this edition covers tokens launched %s to %s only.",
			note.DayMonth(from), note.DayMonth(from), note.DayMonth(week.AddDate(0, 0, 6))))
	}
	lines = append(lines, note.Sentences(s.Text)...)
	for _, p := range r.Pads {
		// from the stored figure, so every number in the note has one behind it
		f := r.Figures[publish.SurvivalID(p.ID, lifetable.DefaultDefinition, r.Cohort.Key(), publish.HeadlineAge)]
		if f.Value == nil || f.N == nil {
			continue
		}
		lines = append(lines, fmt.Sprintf("On %s, %s of %s tokens were still trading at 7 days.", p.Name, note.Pct(*f.Value), note.Thousands(int64(*f.N))))
	}
	return note.Note(lines...)
}

// Bytes is the dataset's canonical JSON: sorted keys, no spaces, so the
// same dataset always gives the same bytes and fingerprint.
func (ds *Dataset) Bytes() ([]byte, error) {
	b, err := json.Marshal(ds)
	if err != nil {
		return nil, err
	}
	return canonicalJSON(b)
}

// Sum is the SHA-256 of Bytes, in hex.
func Sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// canonicalJSON re-encodes JSON with sorted keys and no spaces (carried
// from meme/core/internal/digest/digest.go canonicalJSON).
func canonicalJSON(b []byte) ([]byte, error) {
	var v any
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

// Memo is the text written to Solana: half-life:v1:<edition>:<sha256>.
func Memo(id int, sha string) string {
	return fmt.Sprintf("%s:v1:%d:%s", app.Slug, id, sha)
}
