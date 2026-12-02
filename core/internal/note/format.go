// Package note writes the plain sentence under every chart, from stored
// figures, by filling fixed templates. There is no model call and no guess.
//
// Carried from crypto-research-harness core/internal/narrate (format.go:
// FormatUSDCompact, FormatDuration, ClockOrDate, FormatRelative, countWord,
// plural, trimFloat; narrate.go: MaxSentence and the length rule of
// assemble). The ledger, roles and events imports are cut.
package note

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// MaxSentence is the longest one sentence may be, in runes, before its
// source line.
const MaxSentence = 110

// FormatUSD prints dollars with thousands separators: "$5,000", "$1.25"
// under $10.
func FormatUSD(x float64) string {
	if x < 0 {
		return "-" + FormatUSD(-x)
	}
	if x < 10 && x != math.Trunc(x) {
		return fmt.Sprintf("$%.2f", x)
	}
	return "$" + Thousands(int64(math.Round(x)))
}

// FormatUSDCompact prints a market figure: "$950", "$120k", "$2.1M", "$12.4B".
func FormatUSDCompact(x float64) string {
	switch {
	case x < 1000:
		return fmt.Sprintf("$%.0f", x)
	case x < 1_000_000:
		return fmt.Sprintf("$%sk", trimFloat(x/1000, 0))
	case x < 1_000_000_000:
		return fmt.Sprintf("$%sM", trimFloat(x/1_000_000, 1))
	default:
		return fmt.Sprintf("$%sB", trimFloat(x/1_000_000_000, 1))
	}
}

// Thousands prints an integer with commas: 18420 -> "18,420".
func Thousands(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// Pct prints a share: one decimal under 10% ("3.1%"), two under 1%
// ("0.42%"), whole points from 10% ("31%"). The sign is kept.
func Pct(x float64) string {
	p := x * 100
	a := math.Abs(p)
	switch {
	case a == 0:
		return "0%"
	case a < 1:
		return trimFloat(p, 2) + "%"
	case a < 10:
		return fmt.Sprintf("%.1f%%", p)
	default:
		return fmt.Sprintf("%.0f%%", p)
	}
}

// Range prints "2.9% to 3.4%", never with a dash.
func Range(lo, hi float64) string { return Pct(lo) + " to " + Pct(hi) }

// Points prints a change in percentage points with its sign: "+1.8 points".
func Points(x float64) string {
	s := trimFloat(math.Abs(x), 1)
	switch {
	case x > 0:
		return "+" + s + " points"
	case x < 0:
		return "-" + s + " points"
	}
	return "no change"
}

// FormatDuration prints an elapsed time: "14 s", "2 min 10 s", "11 min",
// "1 h 04 min".
func FormatDuration(d time.Duration) string {
	s := int64(d.Round(time.Second) / time.Second)
	if s < 0 {
		s = 0
	}
	switch {
	case s < 60:
		return fmt.Sprintf("%d s", s)
	case s < 600:
		if s%60 == 0 {
			return fmt.Sprintf("%d min", s/60)
		}
		return fmt.Sprintf("%d min %d s", s/60, s%60)
	case s < 3600:
		return fmt.Sprintf("%d min", int64(math.Round(float64(s)/60)))
	default:
		return fmt.Sprintf("%d h %02d min", s/3600, (s%3600)/60)
	}
}

// Clock prints hh:mm UTC.
func Clock(t time.Time) string { return t.UTC().Format("15:04") + " UTC" }

// ClockOrDate prints "14:02 UTC" when t is on the same UTC day as now,
// else "Wed 8 Oct 14:02 UTC".
func ClockOrDate(t, now time.Time) string {
	t, now = t.UTC(), now.UTC()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return Clock(t)
	}
	return fmt.Sprintf("%s %d %s %s", t.Format("Mon"), t.Day(), t.Format("Jan"), Clock(t))
}

// FormatRelative: "Now" under a minute, then "4 min ago", "2 h ago", "3 d ago".
func FormatRelative(d time.Duration) string {
	if d < time.Minute {
		return "Now"
	}
	if d < time.Hour {
		return fmt.Sprintf("%d min ago", int(d/time.Minute))
	}
	if d < 48*time.Hour {
		return fmt.Sprintf("%d h ago", int(d/time.Hour))
	}
	return fmt.Sprintf("%d d ago", int(d/(24*time.Hour)))
}

// Date prints "9 December 2026".
func Date(t time.Time) string { return t.UTC().Format("2 January 2006") }

// DayMonth prints "30 November".
func DayMonth(t time.Time) string { return t.UTC().Format("2 January") }

// Short prints "11 Dec".
func Short(t time.Time) string { return t.UTC().Format("2 Jan") }

// countWord spells counts under ten; ten and above stay digits.
func countWord(n int) string {
	words := []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine"}
	if n >= 0 && n < len(words) {
		return words[n]
	}
	return Thousands(int64(n))
}

// plural appends s unless n is 1.
func plural(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("%s %s", Thousands(int64(n)), noun)
	}
	return fmt.Sprintf("%s %ss", Thousands(int64(n)), noun)
}

// trimFloat prints a float with at most prec decimals and no trailing zeros.
func trimFloat(x float64, prec int) string {
	s := fmt.Sprintf("%.*f", prec, x)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}
