package note

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mide-clp/half-life/core/internal/app"
	"github.com/mide-clp/half-life/core/internal/lifetable"
)

// Sentence is what goes under a chart: the text (one or two sentences, each
// MaxSentence runes or fewer), the source line Copy sentence appends, and
// the ids of the figures every number in the text came from.
type Sentence struct {
	Text       string   `json:"text"`
	SourceLine string   `json:"source_line"`
	FigureIDs  []string `json:"figure_ids"`
}

// Copy is the text Copy sentence puts on the clipboard.
func (s Sentence) Copy() string { return s.Text + " " + s.SourceLine }

// SourceLine is "Half-Life, as read 9 December 2026. Data by CoinGecko API."
// Recorded and synthetic data say so.
func SourceLine(asOf time.Time, kind string) string {
	base := fmt.Sprintf("%s, as read %s.", app.Name, Date(asOf))
	switch kind {
	case "synthetic":
		base = fmt.Sprintf("%s, synthetic data as of %s.", app.Name, Date(asOf))
	case "recorded":
		base = fmt.Sprintf("%s, recorded data as read %s.", app.Name, Date(asOf))
	}
	return base + " " + app.Attribution + "."
}

// fit enforces the length rule on one sentence: over MaxSentence runes it
// is split at the last clause break that fits, into two sentences.
func fit(s string) []string {
	if utf8.RuneCountInString(s) <= MaxSentence {
		return []string{s}
	}
	r := []rune(s)
	cut := string(r[:MaxSentence])
	i := strings.LastIndex(cut, ", ")
	if i < 30 {
		i = strings.LastIndex(cut, " ")
	}
	head := strings.TrimSpace(s[:i])
	tail := strings.TrimSpace(strings.TrimPrefix(s[i:], ","))
	if !strings.HasSuffix(head, ".") {
		head += "."
	}
	tail = upperFirst(tail)
	return append([]string{head}, fit(tail)...)
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	r, n := utf8.DecodeRuneInString(s)
	return strings.ToUpper(string(r)) + s[n:]
}

func join(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, fit(p)...)
		}
	}
	return strings.Join(out, " ")
}

// Sentences splits a text into its sentences (for the length test).
func Sentences(text string) []string {
	var out []string
	for _, p := range strings.SplitAfter(text, ". ") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// AliveWords says what alive means in a sentence: "still held $5,000" or
// "still traded".
func AliveWords(d lifetable.Definition) string {
	if d.Trading {
		return "were still trading"
	}
	return "still held " + FormatUSD(d.Floor)
}

// AgeWords prints an age for prose: "7 days", "1 hour", "24 hours".
func AgeWords(age string) string {
	switch age {
	case "1h":
		return "1 hour"
	case "6h":
		return "6 hours"
	case "24h":
		return "24 hours"
	case "3d":
		return "3 days"
	case "7d":
		return "7 days"
	case "30d":
		return "30 days"
	}
	return age
}

// AgeAdj prints an age as a modifier: "7-day", "1-hour".
func AgeAdj(age string) string {
	w := strings.SplitN(AgeWords(age), " ", 2)
	if len(w) != 2 {
		return age
	}
	return w[0] + "-" + strings.TrimSuffix(w[1], "s")
}

func readingWords(age string) string {
	return "the " + AgeAdj(age) + " reading"
}

// TooFew is the sentence for a figure under the sample floor.
func TooFew(n int) string {
	return fmt.Sprintf("Too few launches to print a share (n = %s).", Thousands(int64(n)))
}

// Survival is the headline sentence of a page.
//
// scope is "Solana" for all launchpads or a launchpad's name.
type Survival struct {
	Scope     string
	From, To  time.Time
	N         int // launches in the cohort
	Age       string
	Def       lifetable.Definition
	Share     lifetable.Share
	HalfLife  string // "1h"... "over_30d" or ""
	Due       *time.Time
	AsOf      time.Time
	Kind      string // live, recorded, synthetic
	FigureIDs []string
}

// Build writes the sentence.
func (s Survival) Build() Sentence {
	span := fmt.Sprintf("between %s and %s", DayMonth(s.From), DayMonth(s.To))
	who := fmt.Sprintf("%s %s launches", Thousands(int64(s.N)), s.Scope)
	var text string
	switch {
	case s.N == 0:
		text = fmt.Sprintf("No %s launches were sampled %s.", s.Scope, span)
	case s.Due != nil:
		text = join(
			fmt.Sprintf("Of %s sampled %s, none is %s old yet.", who, span, AgeWords(s.Age)),
			fmt.Sprintf("The first %s figure is due %s.", AgeAdj(s.Age), DayMonth(*s.Due)),
			halfLine(s.HalfLife, s.Def),
		)
	case s.Share.Value == nil:
		text = join(
			fmt.Sprintf("Only %s %s launches were old enough to read at %s.", Thousands(int64(s.Share.N)), s.Scope, AgeWords(s.Age)),
			fmt.Sprintf("%s prints a share from %d launches up, so there is no figure yet.", app.Name, lifetable.MinSample),
		)
	case s.Share.N < s.N:
		// the share is of the launches old enough, not of the whole week
		text = join(
			fmt.Sprintf("%s of %s sampled %s %s a %s reading.", Thousands(int64(s.Share.N)), who, span, wasWere(s.Share.N, "has", "have"), AgeAdj(s.Age)),
			fmt.Sprintf("Of those, %s %s after %s.", Pct(*s.Share.Value), AliveWords(s.Def), AgeWords(s.Age)),
			fmt.Sprintf("The 90%% range is %s.", Range(*s.Share.Lo, *s.Share.Hi)),
			halfLine(s.HalfLife, s.Def),
		)
	default:
		text = join(
			fmt.Sprintf("Of %s sampled %s, %s %s after %s.", who, span, Pct(*s.Share.Value), AliveWords(s.Def), AgeWords(s.Age)),
			fmt.Sprintf("The 90%% range is %s (n = %s).", Range(*s.Share.Lo, *s.Share.Hi), Thousands(int64(s.Share.N))),
			halfLine(s.HalfLife, s.Def),
		)
	}
	return Sentence{Text: text, SourceLine: SourceLine(s.AsOf, s.Kind), FigureIDs: s.FigureIDs}
}

func halfLine(h string, d lifetable.Definition) string {
	below := "below it"
	if d.Trading {
		below = "no longer trading"
	}
	switch h {
	case "":
		return ""
	case "over_30d":
		return "More than half were still alive at 30 days."
	default:
		return fmt.Sprintf("Half were %s by %s.", below, readingWords(h))
	}
}

// Runners is the sentence under the runners figure.
func Runners(scope string, s lifetable.Share, asOf time.Time, kind string, ids []string) Sentence {
	var text string
	if s.Value == nil {
		text = join(fmt.Sprintf("Only %s %s launches have enough readings to tell a runner.", Thousands(int64(s.N)), scope), TooFew(s.N))
	} else {
		text = join(
			fmt.Sprintf("%s of %s %s launches went up tenfold and held it for two readings in a row.", Pct(*s.Value), Thousands(int64(s.N)), scope),
			fmt.Sprintf("The 90%% range is %s.", Range(*s.Lo, *s.Hi)),
		)
	}
	return Sentence{Text: text, SourceLine: SourceLine(asOf, kind), FigureIDs: ids}
}

// Funnel is the launch-to-listing sentence.
func Funnel(scope string, launched, graduated, listed int, asOf time.Time, kind string, ids []string) Sentence {
	text := join(fmt.Sprintf("Of %s %s launches, %s graduated to an open pool and %s %s listed on CoinGecko.",
		Thousands(int64(launched)), scope, Thousands(int64(graduated)), Thousands(int64(listed)), wasWere(listed, "was", "were")))
	return Sentence{Text: text, SourceLine: SourceLine(asOf, kind), FigureIDs: ids}
}

// Sector is one narratives line.
type Sector struct {
	Name      string
	ChangePts *float64
	Share     float64
}

// Narratives is the week's sentence on the narratives page.
func Narratives(up, down *Sector, asOf time.Time, kind string, ids []string, starts *time.Time) Sentence {
	var text string
	switch {
	case starts != nil || up == nil || up.ChangePts == nil:
		when := ""
		if starts != nil {
			when = " The first change is printed on " + DayMonth(*starts) + "."
		}
		text = "A sector's change needs two weekly readings, and there is only one so far." + when
	default:
		parts := []string{fmt.Sprintf("%s gained the most share this week, %s to %s of tracked Solana sectors.", up.Name, Points(*up.ChangePts), Pct(up.Share))}
		if down != nil && down.ChangePts != nil && *down.ChangePts < 0 {
			parts = append(parts, fmt.Sprintf("%s lost the most, %s.", down.Name, Points(*down.ChangePts)))
		}
		text = join(parts...)
	}
	return Sentence{Text: text, SourceLine: SourceLine(asOf, kind), FigureIDs: ids}
}

// Check is the sentence under the safety-check split.
func Check(label string, pass, fail lifetable.Share, asOf time.Time, kind string, ids []string) Sentence {
	var text string
	if pass.Value == nil || fail.Value == nil {
		text = fmt.Sprintf("Too few launches failed or passed “%s” to compare their 7-day survival.", strings.ToLower(label))
	} else {
		text = join(fmt.Sprintf("Launches that passed “%s” were alive at 7 days %s of the time; those that failed, %s.",
			strings.ToLower(label), Pct(*pass.Value), Pct(*fail.Value)))
	}
	return Sentence{Text: text, SourceLine: SourceLine(asOf, kind), FigureIDs: ids}
}

// MaxNoteLines is the most sentences an edition note may have.
const MaxNoteLines = 6

// Note is an edition's weekly note: the headline, then a line per
// launchpad, capped at six sentences in all.
func Note(lines ...string) []string {
	var out []string
	for _, l := range lines {
		for _, s := range fit(l) {
			if len(out) == MaxNoteLines {
				return out
			}
			out = append(out, s)
		}
	}
	return out
}

// wasWere picks the singular form for one.
func wasWere(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
