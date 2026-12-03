package api_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// agree checks design review findings 4 and 6 (and docs/design WORDS.md): one figure has one value on
// every route that serves it, every count says what it counts, and each
// meaning of alive has one set of words.
func agree(t *testing.T, get func(string) (int, string)) {
	t.Helper()
	decode := func(path string, v any) {
		code, body := get(path)
		if code != 200 {
			t.Fatalf("%s: %d", path, code)
		}
		if err := json.Unmarshal([]byte(body), v); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	type table struct {
		Launchpad    string   `json:"launchpad"`
		N            int      `json:"n"`
		BornEstimate *int     `json:"born_estimate"`
		SampledShare *float64 `json:"sampled_share"`
		HalfLife     string   `json:"half_life"`
		Rows         []struct {
			Age      string   `json:"age"`
			Survival *float64 `json:"survival"`
		} `json:"rows"`
	}
	var meta struct {
		Cohort struct {
			From string
			N    int
		} `json:"cohort"`
		BornEstimate *int     `json:"born_estimate"`
		SampledShare *float64 `json:"sampled_share"`
		Definitions  []struct {
			Key, Name, Says, Means string
			Trading                bool
		} `json:"definitions"`
		Ages []struct {
			Key       string `json:"key"`
			HasFigure *bool  `json:"has_figure"`
		} `json:"ages"`
	}
	decode("/api/meta", &meta)
	var lt struct {
		Cohort   struct{ From string }  `json:"cohort"`
		Headline struct{ Label string } `json:"headline"`
		Sentence struct{ Text string }  `json:"sentence"`
		All      table                  `json:"all"`
		Tables   []table                `json:"tables"`
	}
	decode("/api/life-tables", &lt)
	var pads struct {
		Launchpads []struct {
			ID           string   `json:"id"`
			N            int      `json:"n"`
			BornEstimate *int     `json:"born_estimate"`
			SampledShare *float64 `json:"sampled_share"`
			HalfLife     string   `json:"half_life"`
			Survival     map[string]struct {
				Value *float64 `json:"value"`
			} `json:"survival"`
		} `json:"launchpads"`
	}
	decode("/api/launchpads", &pads)

	// tokens followed in the cohort week: one number everywhere
	if lt.Cohort.From != meta.Cohort.From || lt.All.N != meta.Cohort.N {
		t.Errorf("cohort %s n %d in life tables, %s n %d in meta", lt.Cohort.From, lt.All.N, meta.Cohort.From, meta.Cohort.N)
	}
	sum, tsum := 0, 0
	for _, p := range pads.Launchpads {
		sum += p.N
	}
	for _, x := range lt.Tables {
		tsum += x.N
	}
	if sum != meta.Cohort.N || tsum != meta.Cohort.N {
		t.Errorf("followed: launchpads add to %d, tables to %d, cohort says %d", sum, tsum, meta.Cohort.N)
	}
	// estimated births and the sampled share: the same on every route
	if !sameInt(meta.BornEstimate, lt.All.BornEstimate) || !sameFloat(meta.SampledShare, lt.All.SampledShare) {
		t.Errorf("all launchpads: meta born %v share %v, life tables born %v share %v",
			deref(meta.BornEstimate), derefF(meta.SampledShare), deref(lt.All.BornEstimate), derefF(lt.All.SampledShare))
	}
	byPad := map[string]table{}
	for _, x := range lt.Tables {
		byPad[x.Launchpad] = x
	}
	for _, p := range pads.Launchpads {
		x := byPad[p.ID]
		if p.N != x.N || !sameInt(p.BornEstimate, x.BornEstimate) || !sameFloat(p.SampledShare, x.SampledShare) || p.HalfLife != x.HalfLife {
			t.Errorf("%s: launchpads n %d born %v half-life %q; life tables n %d born %v half-life %q",
				p.ID, p.N, deref(p.BornEstimate), p.HalfLife, x.N, deref(x.BornEstimate), x.HalfLife)
		}
		if p.BornEstimate != nil && *p.BornEstimate < p.N {
			t.Errorf("%s: %d born but %d followed", p.ID, *p.BornEstimate, p.N)
		}
		for _, row := range x.Rows {
			if !sameFloat(p.Survival[row.Age].Value, row.Survival) {
				t.Errorf("%s at %s: %v on launchpads, %v in life tables", p.ID, row.Age, derefF(p.Survival[row.Age].Value), derefF(row.Survival))
			}
		}

		// the launchpad's own page: the same week and the same figures as
		// the front page's row for it
		var page struct {
			Cohort struct{ From string } `json:"cohort"`
			Table  table                 `json:"table"`
		}
		decode("/api/launchpads/"+p.ID, &page)
		if page.Cohort.From != meta.Cohort.From || page.Table.N != p.N || page.Table.HalfLife != p.HalfLife {
			t.Errorf("%s page: week %s n %d, front page week %s n %d", p.ID, page.Cohort.From, page.Table.N, meta.Cohort.From, p.N)
		}
	}

	// one set of words per meaning; "trading" is only the swap test
	for _, d := range meta.Definitions {
		if d.Name == "" || d.Says == "" || d.Means == "" {
			t.Errorf("definition %s has no words: %+v", d.Key, d)
		}
		// WORDS.md: "still trading" is a pool holding the line's amount; the
		// swap test is only ever "traded that day"; nothing is "alive"
		if d.Trading && (strings.Contains(d.Name+d.Says+d.Means, "still trading") || !strings.Contains(d.Name, "traded that day")) {
			t.Errorf("the swap test is worded %q, %q, %q", d.Name, d.Says, d.Means)
		}
		if !d.Trading && (d.Name != "still trading" || !strings.Contains(d.Says, "still trading")) {
			t.Errorf("%s is worded %q, %q; want still trading", d.Key, d.Name, d.Says)
		}
		if w := d.Name + " " + d.Says + " " + d.Means; strings.Contains(w, "alive") || strings.Contains(w, "launch") || strings.Contains(w, "dead") {
			t.Errorf("%s uses a retired word: %q", d.Key, w)
		}
		if d.Key == "liquid_5k" {
			if !strings.HasPrefix(lt.Headline.Label, d.Name) {
				t.Errorf("headline %q does not use the definition's name %q", lt.Headline.Label, d.Name)
			}
			if lt.Sentence.Text != "" && strings.Contains(lt.Sentence.Text, "Of those") && !strings.Contains(lt.Sentence.Text, d.Says) {
				t.Errorf("sentence %q does not use %q", lt.Sentence.Text, d.Says)
			}
		}
	}
	for _, a := range meta.Ages {
		if a.HasFigure == nil {
			t.Errorf("age %s does not say whether it has a figure", a.Key)
		}
	}
}

func sameInt(a, b *int) bool       { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
func sameFloat(a, b *float64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
func deref(a *int) any {
	if a == nil {
		return nil
	}
	return *a
}
func derefF(a *float64) any {
	if a == nil {
		return nil
	}
	return *a
}
