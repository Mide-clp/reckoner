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

// AliveWords says what alive means in a sentence: "were still trading" or
// "had traded that day".
func AliveWords(d lifetable.Definition) string { return d.Says }

// AgeWords prints an age for prose: "7 days", "1 hour", "1 day".
func AgeWords(age string) string {
	switch age {
	case "1h":
		return "1 hour"
	case "6h":
		return "6 hours"
	case "24h":
		return "1 day"
	case "3d":
		return "3 days"
	case "7d":
		return "7 days"
	case "30d":
		return "30 days"
	}
	return age
}

// HalfSpan prints a half-life read off the fixed checks as the span the
// data supports (product review finding 7): "within 1 hour", "1 to 6
// hours", "6 hours to 1 day"; "over 30 days"; "" when it cannot be said.
func HalfSpan(h string) string {
	keys := []string{"1h", "6h", "24h", "3d", "7d", "30d"}
	switch h {
	case "":
		return ""
	case "over_30d":
		return "over 30 days"
	case "1h":
		return "within 1 hour"
	}
	for i, k := range keys {
		if k == h && i > 0 {
			a, b := strings.SplitN(AgeWords(keys[i-1]), " ", 2), strings.SplitN(AgeWords(h), " ", 2)
			if strings.TrimSuffix(a[1], "s") == strings.TrimSuffix(b[1], "s") {
				return a[0] + " to " + AgeWords(h)
			}
			return AgeWords(keys[i-1]) + " to " + AgeWords(h)
		}
	}
	return ""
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
	return "the " + AgeAdj(age) + " check"
}

// TooFew is the sentence for a figure under the sample floor.
func TooFew(n int) string {
	return fmt.Sprintf("Too few tokens to print a share: based on %s %s.", Thousands(int64(n)), wasWere(n, "token", "tokens"))
}

// Survival is the headline sentence of a page.
//
// scope is "Solana" for all launchpads or a launchpad's name.
type Survival struct {
	Scope     string
	From, To  time.Time
	N         int // tokens followed in the week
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
	who := fmt.Sprintf("%s %s %s", Thousands(int64(s.N)), s.Scope, wasWere(s.N, "token", "tokens"))
	var text string
	switch {
	case s.N == 0:
		text = fmt.Sprintf("No %s tokens launched %s were checked.", s.Scope, span)
	case s.Due != nil:
		text = join(
			fmt.Sprintf("Of %s followed %s, none is %s old yet.", who, span, AgeWords(s.Age)),
			fmt.Sprintf("The first %s figure is due %s.", AgeAdj(s.Age), DayMonth(*s.Due)),
			halfLine(s.HalfLife, s.Def),
		)
	case s.Share.Value == nil:
		text = join(
			fmt.Sprintf("Only %s %s %s reached %s.", Thousands(int64(s.Share.N)), s.Scope, wasWere(s.Share.N, "token", "tokens"), AgeWords(s.Age)),
			fmt.Sprintf("%s prints a share from %d tokens up, so there is no figure yet.", app.Name, lifetable.MinSample),
		)
	case s.Share.N < s.N:
		// the share is of the tokens that reached the age, not the whole week
		text = join(
			fmt.Sprintf("%s of %s followed %s %s a %s check.", Thousands(int64(s.Share.N)), who, span, wasWere(s.Share.N, "has", "have"), AgeAdj(s.Age)),
			fmt.Sprintf("Of those, %s %s after %s.", Pct(*s.Share.Value), AliveWords(s.Def), AgeWords(s.Age)),
			fmt.Sprintf("The likely range is %s.", Range(*s.Share.Lo, *s.Share.Hi)),
			halfLine(s.HalfLife, s.Def),
		)
	default:
		text = join(
			// two whole sentences: one clause with the longer lines would be
			// cut by fit at its comma, leaving a fragment
			fmt.Sprintf("%s %s followed %s %s a %s check.", wasWere(s.N, "The", "All"), who, span, wasWere(s.N, "has", "have"), AgeAdj(s.Age)),
			fmt.Sprintf("Of those, %s %s after %s.", Pct(*s.Share.Value), AliveWords(s.Def), AgeWords(s.Age)),
			fmt.Sprintf("The likely range is %s, based on %s tokens.", Range(*s.Share.Lo, *s.Share.Hi), Thousands(int64(s.Share.N))),
			halfLine(s.HalfLife, s.Def),
		)
	}
	return Sentence{Text: text, SourceLine: SourceLine(s.AsOf, s.Kind), FigureIDs: s.FigureIDs}
}

func halfLine(h string, _ lifetable.Definition) string {
	switch h {
	case "":
		return ""
	case "over_30d":
		return "Fewer than half were gone by 30 days."
	default:
		return fmt.Sprintf("Half were gone by %s.", readingWords(h))
	}
}

// Runners is the sentence under the runners figure.
func Runners(scope string, s lifetable.Share, asOf time.Time, kind string, ids []string) Sentence {
	var text string
	if s.Value == nil {
		text = join(fmt.Sprintf("Only %s %s %s enough checks to tell a runner.", Thousands(int64(s.N)), scope, wasWere(s.N, "token has", "tokens have")), TooFew(s.N))
	} else {
		text = join(
			fmt.Sprintf("%s of %s %s tokens went up tenfold and held it for two checks in a row.", Pct(*s.Value), Thousands(int64(s.N)), scope),
			fmt.Sprintf("The likely range is %s.", Range(*s.Lo, *s.Hi)),
		)
	}
	return Sentence{Text: text, SourceLine: SourceLine(asOf, kind), FigureIDs: ids}
}

// Funnel is the launch-to-listing sentence.
func Funnel(scope string, launched, graduated, listed int, asOf time.Time, kind string, ids []string) Sentence {
	text := join(fmt.Sprintf("Of %s %s tokens, %s graduated to an open pool and %s %s listed on CoinGecko.",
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
		text = "A theme's change needs two weekly readings, and there is only one so far." + when
	default:
		parts := []string{fmt.Sprintf("%s gained the most share this week, %s to %s of the tracked themes' value.", up.Name, Points(*up.ChangePts), Pct(up.Share))}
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
		text = fmt.Sprintf("Too few tokens failed or passed “%s” to compare their 7-day survival.", strings.ToLower(label))
	} else {
		text = join(fmt.Sprintf("Tokens that passed “%s” were still trading at 7 days %s of the time; those that failed, %s.",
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
