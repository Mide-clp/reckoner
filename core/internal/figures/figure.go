// Package figures holds the one shape of a published number. The rule is
// carried from the harness worker's fact shape (worker/worker/facts/pack.py
// _fact, reimplemented in Go, pick DL9): every figure is {value, source,
// as_of}, and a missing value is null with a reason, never left out.
package figures

import (
	"sort"
	"time"

	"github.com/mide-clp/half-life/core/internal/lifetable"
)

// Scope says which launches a figure counts, so the pools behind it can be
// listed again.
type Scope struct {
	Launchpad  string    `json:"launchpad"` // "all" or a launchpad id
	Definition string    `json:"definition"`
	From       time.Time `json:"cohort_from"`
	To         time.Time `json:"cohort_to"`
	Age        string    `json:"age,omitempty"`
	Split      string    `json:"split,omitempty"` // "check:<id>:<outcome>", "sector:<id>", "cause:<cause>", "funnel:<stage>", "runner"
}

// Figure is one published number.
type Figure struct {
	ID         string         `json:"id"`
	Title      string         `json:"title"`
	Value      *float64       `json:"value"`
	Lo         *float64       `json:"lo"`
	Hi         *float64       `json:"hi"`
	Unit       string         `json:"unit"` // share, count, hours
	N          *int           `json:"n"`
	Reason     *string        `json:"reason"`
	Sentence   string         `json:"sentence"`
	Source     string         `json:"source"`
	AsOf       time.Time      `json:"as_of"`
	Definition string         `json:"definition"`
	Counts     map[string]int `json:"counts"`
	Hashes     []string       `json:"resp_hashes"`
	Scope      Scope          `json:"scope"`
}

// FromShare makes a share figure; under the sample floor the value is null
// with the reason.
func FromShare(id, title string, s lifetable.Share, sc Scope, asOf time.Time) Figure {
	n := s.N
	f := Figure{ID: id, Title: title, Value: s.Value, Lo: s.Lo, Hi: s.Hi, Unit: "share", N: &n, Source: "life_tables", AsOf: asOf, Scope: sc,
		Counts: map[string]int{"k": s.K, "n": s.N}}
	if s.Value == nil {
		r := s.Reason
		f.Reason = &r
	}
	return f
}

// Count makes a count figure.
func Count(id, title string, v int, sc Scope, asOf time.Time) Figure {
	x := float64(v)
	return Figure{ID: id, Title: title, Value: &x, Unit: "count", N: &v, Source: "launches", AsOf: asOf, Scope: sc, Counts: map[string]int{"n": v}}
}

// Missing makes an empty figure with its reason.
func Missing(id, title, reason string, sc Scope, asOf time.Time) Figure {
	return Figure{ID: id, Title: title, Unit: "share", Reason: &reason, Source: "life_tables", AsOf: asOf, Scope: sc, Counts: map[string]int{}}
}

// HashSet collects answer fingerprints in a stable order.
type HashSet map[string]int

// Add counts one fingerprint.
func (h HashSet) Add(s string) {
	if s != "" {
		h[s]++
	}
}

// Sorted lists the fingerprints, most used first, then by value.
func (h HashSet) Sorted() []string {
	out := make([]string, 0, len(h))
	for k := range h {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if h[out[i]] != h[out[j]] {
			return h[out[i]] > h[out[j]]
		}
		return out[i] < out[j]
	})
	return out
}
