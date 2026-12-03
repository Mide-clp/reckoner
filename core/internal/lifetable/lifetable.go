// Package lifetable counts, for each age, how many launches were old enough
// to be read, how many had died and the share still alive. A launch that has
// not reached an age is left out of that age; it is never counted as alive.
package lifetable

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"time"
)

// Age is one of the six fixed reading ages.
type Age struct {
	Key   string        `json:"key"`
	Label string        `json:"label"`
	Dur   time.Duration `json:"-"`
	Hours float64       `json:"hours"`
}

// Ages are the six reading ages, youngest first.
var Ages = []Age{
	{"1h", "1 h", time.Hour, 1},
	{"6h", "6 h", 6 * time.Hour, 6},
	{"24h", "24 h", 24 * time.Hour, 24},
	{"3d", "3 d", 72 * time.Hour, 72},
	{"7d", "7 d", 168 * time.Hour, 168},
	{"30d", "30 d", 720 * time.Hour, 720},
}

// AgeByKey finds an age.
func AgeByKey(k string) (Age, bool) {
	for _, a := range Ages {
		if a.Key == k {
			return a, true
		}
	}
	return Age{}, false
}

// Window is how far either side of its due time a reading may be taken
// and still count: 10% of the age.
func Window(a Age) time.Duration { return a.Dur / 10 }

// Reading statuses.
const (
	StatusDue     = "due"
	StatusOK      = "ok"
	StatusLate    = "late"
	StatusMissing = "missing"
)

// Reading is one stored observation.
type Reading struct {
	Age        string
	Status     string
	ObservedAt *time.Time
	ReserveUSD *float64
	Swaps24h   *int
	PriceUSD   *float64
	Pool       string
}

// Launch is one sampled launch with its readings by age.
type Launch struct {
	ID          int64
	Launchpad   string
	BornAt      time.Time
	Source      string // sampler, backfill
	GraduatedAt *time.Time
	Listed      bool
	Readings    map[string]Reading
	BaseMint    string // the token's mint: public, so a reader can look the launch up
	FirstPool   string // the pool it was sampled in
}

// Definition is what "alive" means.
type Definition struct {
	Key     string  `json:"key"`
	Floor   float64 `json:"floor"`
	Trading bool    `json:"trading"`
	Label   string  `json:"label"`
	// The one set of words for this meaning, used by every sentence, label
	// and route (design review finding 4, docs/design WORDS.md): Name heads
	// a figure ("still trading"), Says completes a sentence ("Of those,
	// 2.5% were still trading after 7 days"), Means defines it.
	Name  string `json:"name"`
	Says  string `json:"says"`
	Means string `json:"means"`
}

const (
	liquidMeans  = "A token is still trading at a check if its pool still holds %s or more to trade against. Once a check finds it below the %s line, it is gone from then on, and so is a token whose pool CoinGecko no longer returns."
	tradingMeans = "A token traded that day if its pool had at least one trade in the day before the check. Once a check finds no trade, it is gone from then on."
)

func liquid(key string, floor float64, usd string) Definition {
	says := "were still trading"
	if floor != 5000 {
		says += " at the " + usd + " line"
	}
	return Definition{Key: key, Floor: floor, Label: "the " + usd + " line", Name: "still trading", Says: says,
		Means: fmt.Sprintf(liquidMeans, usd, usd)}
}

// Definitions are the four meanings of alive. "Still trading" is a pool
// holding the line's amount; the swap test is only ever "traded that day".
var Definitions = []Definition{
	liquid("liquid_1k", 1000, "$1,000"),
	liquid("liquid_5k", 5000, "$5,000"),
	liquid("liquid_25k", 25000, "$25,000"),
	{Key: "trading", Trading: true, Label: "traded that day", Name: "traded that day", Says: "had traded that day", Means: tradingMeans},
}

// DefaultDefinition is the front page's choice.
const DefaultDefinition = "liquid_5k"

// DefinitionByKey finds a definition.
func DefinitionByKey(k string) (Definition, bool) {
	for _, d := range Definitions {
		if d.Key == k {
			return d, true
		}
	}
	return Definition{}, false
}

// DefinitionFor maps the page's two choices (floor in dollars, counts as
// alive) to a stored definition key.
func DefinitionFor(floor int, alive string) string {
	if alive == "trading" {
		return "trading"
	}
	switch floor {
	case 1000:
		return "liquid_1k"
	case 25000:
		return "liquid_25k"
	default:
		return "liquid_5k"
	}
}

// State of a launch at one age.
type State int

const (
	NotYet State = iota // too young: left out
	Unread              // old enough, but no usable reading: left out
	Alive
	Died // died at this reading
	Dead // died at an earlier reading
)

func (s State) String() string {
	return [...]string{"not_yet", "unread", "alive", "died", "dead"}[s]
}

// alive says whether a usable reading meets the definition. A pool that
// CoinGecko no longer returns (missing) is dead.
func alive(r Reading, d Definition) bool {
	if r.Status == StatusMissing {
		return false
	}
	if d.Trading {
		return r.Swaps24h != nil && *r.Swaps24h > 0
	}
	return r.ReserveUSD != nil && *r.ReserveUSD >= d.Floor
}

func usable(r Reading) bool { return r.Status == StatusOK || r.Status == StatusMissing }

// States walks one launch through the six ages as of asOf.
func States(l Launch, d Definition, asOf time.Time) []State {
	out := make([]State, len(Ages))
	dead := false
	for i, a := range Ages {
		if l.BornAt.Add(a.Dur).After(asOf) {
			out[i] = NotYet
			continue
		}
		if dead {
			out[i] = Dead
			continue
		}
		r, ok := l.Readings[a.Key]
		if !ok || !usable(r) || (r.ObservedAt != nil && r.ObservedAt.After(asOf)) {
			out[i] = Unread
			continue
		}
		if alive(r, d) {
			out[i] = Alive
		} else {
			out[i] = Died
			dead = true
		}
	}
	return out
}

// Row is one age of a life table.
type Row struct {
	Age    string `json:"age"`
	AtRisk int    `json:"at_risk"`
	Deaths int    `json:"deaths"`
	// DeathsMissing are the deaths read as a pool CoinGecko no longer
	// returns (twice, a run apart), not as a reading under the line
	DeathsMissing int `json:"deaths_missing"`
	Dead          int `json:"dead"`
	// Revived are launches counted dead at this age (dead is final) whose
	// own reading at this age is back above the line: the cost of the rule
	Revived  int      `json:"revived"`
	Alive    int      `json:"alive"`
	NotYet   int      `json:"not_yet"`
	Unread   int      `json:"unread"`
	Survival *float64 `json:"survival"`
	Lo       *float64 `json:"lo"`
	Hi       *float64 `json:"hi"`
	Reason   string   `json:"reason,omitempty"`
}

// Table is one life table.
type Table struct {
	Launchpad  string    `json:"launchpad"`
	Definition string    `json:"definition"`
	Split      string    `json:"split,omitempty"`
	From       time.Time `json:"cohort_from"`
	To         time.Time `json:"cohort_to"`
	N          int       `json:"n"`
	Rows       []Row     `json:"rows"`
	// HalfLife is the key of the first age at which survival is 50% or
	// less; "over_30d" when every printed age is above half and 30 days is
	// read; empty when it cannot be said yet.
	HalfLife      string   `json:"half_life"`
	HalfLifeHours *float64 `json:"half_life_hours"`
	InputHash     string   `json:"input_hash"`
	// Weighted is true for the all-launchpads table: survival is the
	// launchpads' survival weighted by their estimated births (Stratify).
	Weighted bool `json:"weighted,omitempty"`
}

// Compute builds one table over launches (already chosen for the cohort and
// launchpad) as of asOf.
func Compute(launches []Launch, d Definition, asOf time.Time) Table {
	t := Table{Definition: d.Key, N: len(launches), Rows: make([]Row, len(Ages))}
	for i, a := range Ages {
		t.Rows[i].Age = a.Key
	}
	h := sha256.New()
	ids := make([]int64, 0, len(launches))
	for _, l := range launches {
		ids = append(ids, l.ID)
		for i, s := range States(l, d, asOf) {
			r := &t.Rows[i]
			switch s {
			case NotYet:
				r.NotYet++
			case Unread:
				r.Unread++
			case Alive:
				r.AtRisk++
				r.Alive++
			case Died:
				r.AtRisk++
				r.Deaths++
				r.Dead++
				if l.Readings[Ages[i].Key].Status == StatusMissing {
					r.DeathsMissing++
				}
			case Dead:
				r.AtRisk++
				r.Dead++
				if rd, ok := l.Readings[Ages[i].Key]; ok && rd.Status == StatusOK && alive(rd, d) &&
					(rd.ObservedAt == nil || !rd.ObservedAt.After(asOf)) {
					r.Revived++
				}
			}
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	fmt.Fprintf(h, "%s|%s|%v", d.Key, asOf.UTC().Format(time.RFC3339), ids)
	for i := range t.Rows {
		r := &t.Rows[i]
		s := NewShare(r.Alive, r.AtRisk)
		if r.AtRisk == 0 && r.NotYet > 0 {
			s.Reason = ReasonNotYet
		}
		r.Survival, r.Lo, r.Hi, r.Reason = s.Value, s.Lo, s.Hi, s.Reason
		fmt.Fprintf(h, "|%d,%d,%d,%d,%d", r.AtRisk, r.Deaths, r.Alive, r.NotYet, r.Unread)
	}
	t.HalfLife, t.HalfLifeHours = HalfLife(t.Rows)
	t.InputHash = hex.EncodeToString(h.Sum(nil))
	return t
}

// HalfLife is the first age at which survival is 50% or less.
func HalfLife(rows []Row) (string, *float64) {
	for i, r := range rows {
		if r.Survival == nil {
			return "", nil
		}
		if *r.Survival <= 0.5 {
			hrs := Ages[i].Hours
			return Ages[i].Key, &hrs
		}
	}
	return "over_30d", nil
}

// RowAt returns the row for an age key.
func (t Table) RowAt(age string) (Row, bool) {
	for _, r := range t.Rows {
		if r.Age == age {
			return r, true
		}
	}
	return Row{}, false
}

// OldestPrinted is the oldest age with a printed share, or "".
func (t Table) OldestPrinted() string {
	k := ""
	for _, r := range t.Rows {
		if r.Survival != nil {
			k = r.Age
		}
	}
	return k
}
