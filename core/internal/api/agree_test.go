package api_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// agree checks design review findings 4 and 6: one figure has one value on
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
	// tokens followed in the cohort week: one number everywhere
	if lt.Cohort.From != meta.Cohort.From || lt.All.N != meta.Cohort.N {
		t.Errorf("cohort %s n %d in life tables, %s n %d in meta", lt.Cohort.From, lt.All.N, meta.Cohort.From, meta.Cohort.N)
	}
	tsum := 0
	for _, x := range lt.Tables {
		tsum += x.N
	}
	if tsum != meta.Cohort.N {
		t.Errorf("followed: tables add to %d, cohort says %d", tsum, meta.Cohort.N)
	}
	// estimated births and the sampled share: the same on every route
	if !sameInt(meta.BornEstimate, lt.All.BornEstimate) || !sameFloat(meta.SampledShare, lt.All.SampledShare) {
		t.Errorf("all launchpads: meta born %v share %v, life tables born %v share %v",
			deref(meta.BornEstimate), derefF(meta.SampledShare), deref(lt.All.BornEstimate), derefF(lt.All.SampledShare))
	}
	// one set of words per meaning; "trading" is only the swap test
	for _, d := range meta.Definitions {
		if d.Name == "" || d.Says == "" || d.Means == "" {
			t.Errorf("definition %s has no words: %+v", d.Key, d)
		}
		// "still trading" is a pool holding the line's amount; the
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
