package note

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mide-clp/half-life/core/internal/lifetable"
)

var (
	from = time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	to   = time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	asOf = time.Date(2026, 12, 9, 14, 20, 0, 0, time.UTC)
)

func def(k string) lifetable.Definition { d, _ := lifetable.DefinitionByKey(k); return d }

func TestFormatters(t *testing.T) {
	cases := map[string]string{
		Pct(0.031):                       "3.1%",
		Pct(0.0042):                      "0.42%",
		Pct(0.31):                        "31%",
		Pct(0):                           "0%",
		Range(0.029, 0.034):              "2.9% to 3.4%",
		Thousands(18420):                 "18,420",
		Thousands(1234567):               "1,234,567",
		Thousands(999):                   "999",
		FormatUSD(5000):                  "$5,000",
		FormatUSD(1.25):                  "$1.25",
		FormatUSDCompact(2.1e6):          "$2.1M",
		FormatUSDCompact(120000):         "$120k",
		Points(1.84):                     "+1.8 points",
		Points(-0.5):                     "-0.5 points",
		FormatDuration(49 * time.Minute): "49 min",
		DayMonth(from):                   "30 November",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("got %q want %q", got, want)
		}
	}
}

// Ten cases: the same figures always give the same sentence, and every
// sentence is 110 characters or fewer.
func TestSurvivalTenCases(t *testing.T) {
	share := func(k, n int) lifetable.Share { return lifetable.NewShare(k, n) }
	due := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		s    Survival
		want string
	}{
		{Survival{Scope: "Solana", From: from, To: to, N: 18420, Age: "7d", Def: def("liquid_5k"), Share: share(310, 10000), HalfLife: "1h"},
			"10,000 of 18,420 Solana tokens followed between 30 November and 6 December have a 7-day check. Of those, 3.1% were still trading after 7 days. The likely range is 2.8% to 3.4%. Half were gone by the 1-hour check."},
		{Survival{Scope: "pump.fun", From: from, To: to, N: 9000, Age: "7d", Def: def("liquid_1k"), Share: share(900, 6000), HalfLife: "6h"},
			"6,000 of 9,000 pump.fun tokens followed between 30 November and 6 December have a 7-day check. Of those, 15% were still trading at the $1,000 line after 7 days. The likely range is 14% to 16%. Half were gone by the 6-hour check."},
		{Survival{Scope: "LaunchLab", From: from, To: to, N: 12, Age: "7d", Def: def("liquid_5k"), Share: share(1, 12)},
			"Only 12 LaunchLab tokens reached 7 days. Half-Life prints a share from 30 tokens up, so there is no figure yet."},
		{Survival{Scope: "Solana", From: from, To: to, N: 500, Age: "7d", Def: def("liquid_5k"), Due: &due, HalfLife: "1h"},
			"Of 500 Solana tokens followed between 30 November and 6 December, none is 7 days old yet. The first 7-day figure is due 11 December. Half were gone by the 1-hour check."},
		{Survival{Scope: "Solana", From: from, To: to, N: 0, Age: "7d", Def: def("liquid_5k")},
			"No Solana tokens launched between 30 November and 6 December were checked."},
		{Survival{Scope: "Meteora DBC", From: from, To: to, N: 3000, Age: "7d", Def: def("trading"), Share: share(1200, 2400), HalfLife: "over_30d"},
			"2,400 of 3,000 Meteora DBC tokens followed between 30 November and 6 December have a 7-day check. Of those, 50% had traded that day after 7 days. The likely range is 48% to 52%. Fewer than half were gone by 30 days."},
		{Survival{Scope: "LetsBonk", From: from, To: to, N: 4000, Age: "24h", Def: def("liquid_25k"), Share: share(40, 4000), HalfLife: "1h"},
			"All 4,000 LetsBonk tokens followed between 30 November and 6 December have a 1-day check. Of those, 1.0% were still trading at the $25,000 line after 1 day. The likely range is 0.77% to 1.3%, based on 4,000 tokens. Half were gone by the 1-hour check."},
		{Survival{Scope: "Solana", From: from, To: to, N: 100, Age: "7d", Def: def("liquid_5k"), Share: share(0, 30), HalfLife: "1h"},
			"30 of 100 Solana tokens followed between 30 November and 6 December have a 7-day check. Of those, 0% were still trading after 7 days. The likely range is 0% to 8.3%. Half were gone by the 1-hour check."},
		{Survival{Scope: "Moonshot", From: from, To: to, N: 29, Age: "7d", Def: def("liquid_5k"), Share: share(3, 29)},
			"Only 29 Moonshot tokens reached 7 days. Half-Life prints a share from 30 tokens up, so there is no figure yet."},
		{Survival{Scope: "Solana", From: from, To: to, N: 18420, Age: "7d", Def: def("liquid_5k"), Share: share(310, 10000)},
			"10,000 of 18,420 Solana tokens followed between 30 November and 6 December have a 7-day check. Of those, 3.1% were still trading after 7 days. The likely range is 2.8% to 3.4%."},
	}
	for i, c := range cases {
		c.s.AsOf = asOf
		got := c.s.Build()
		again := c.s.Build()
		if got.Text != again.Text {
			t.Errorf("case %d: not stable", i)
		}
		if got.Text != c.want {
			t.Errorf("case %d:\n got  %q\n want %q", i, got.Text, c.want)
		}
		for _, s := range Sentences(got.Text) {
			if utf8.RuneCountInString(s) > MaxSentence {
				t.Errorf("case %d: sentence over %d: %q", i, MaxSentence, s)
			}
		}
		if !strings.HasSuffix(got.SourceLine, "Data by CoinGecko API.") {
			t.Errorf("source line %q", got.SourceLine)
		}
	}
}

func TestTooFew(t *testing.T) {
	if TooFew(12) != "Too few tokens to print a share: based on 12 tokens." {
		t.Fatal(TooFew(12))
	}
}

func TestNoteCappedAtSix(t *testing.T) {
	var lines []string
	for i := 0; i < 9; i++ {
		lines = append(lines, "A line.")
	}
	if got := Note(lines...); len(got) != MaxNoteLines {
		t.Fatalf("%d lines", len(got))
	}
}

func TestSourceLineKinds(t *testing.T) {
	if s := SourceLine(asOf, "synthetic"); !strings.Contains(s, "synthetic data") {
		t.Fatal(s)
	}
	if s := SourceLine(asOf, "live"); s != "Half-Life, as read 9 December 2026. Data by CoinGecko API." {
		t.Fatal(s)
	}
}

// TestSingulars: one launch is "was", never "were" (review finding 14).
func TestSingulars(t *testing.T) {
	got := Funnel("Solana", 40, 3, 1, asOf, "live", nil).Text
	if !strings.Contains(got, "1 was listed") {
		t.Errorf("funnel: %q", got)
	}
}

// TestHalfSpan: a half-life read off fixed checks is printed as the span the
// checks support, never one age (product review finding 7).
func TestHalfSpan(t *testing.T) {
	for in, want := range map[string]string{"1h": "within 1 hour", "6h": "1 to 6 hours", "24h": "6 hours to 1 day", "3d": "1 to 3 days",
		"7d": "3 to 7 days", "30d": "7 to 30 days", "over_30d": "over 30 days", "": ""} {
		if got := HalfSpan(in); got != want {
			t.Errorf("HalfSpan(%q) = %q, want %q", in, got, want)
		}
	}
}
