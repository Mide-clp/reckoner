package publish

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/half-life/core/internal/figures"
	"github.com/mide-clp/half-life/core/internal/lifetable"
	"github.com/mide-clp/half-life/core/internal/note"
)

// CoveredDexes are the venues whose liquidity events CoinGecko reports
// (its documentation names PumpSwap and Meteora DAMM v2). A death on any
// other venue has the cause "not covered", never "faded away".
var CoveredDexes = map[string]bool{"pumpswap": true, "meteora-damm-v2": true}

// RemovedShare is the part of the pool one removal must take for the cause
// to be "liquidity removed".
const RemovedShare = 0.5

// Causes, in print order. The third field is the Guide's glossary entry
// (/guide#term-<slug>): the slug of a word in its All words list.
var causeOrder = []struct{ id, label, term string }{
	{"liquidity_removed", "Liquidity removed", "liquidity-removed"},
	{"faded", "Faded away", "faded-away"},
	{"not_covered", "Not covered", "not-covered"},
	{"not_read", "Not read yet", "cause"}, // the Guide's All words has no "Not read yet" entry yet
}

// CauseOf decides why a launch died at reading i under the floor: the
// largest removal between the previous reading and this one, against what
// the pool held after it. A death on a covered venue whose pool's events
// were not read after it is "not read yet", never "faded away".
func (r *Result) CauseOf(l lifetable.Launch, i int) (cause, tx string) {
	a := lifetable.Ages[i]
	rd := l.Readings[a.Key]
	from := l.BornAt
	for j := i - 1; j >= 0; j-- {
		if p, ok := l.Readings[lifetable.Ages[j].Key]; ok && p.ObservedAt != nil {
			from = *p.ObservedAt
			break
		}
	}
	to := r.AsOf
	if rd.ObservedAt != nil {
		to = *rd.ObservedAt
	}
	dex, pool := "", rd.Pool
	for _, p := range r.Data.Pools[l.ID] {
		if p.Address == rd.Pool || (rd.Pool == "" && !p.At.After(to)) {
			dex, pool = p.DexID, p.Address
		}
	}
	if !CoveredDexes[dex] {
		return "not_covered", ""
	}
	// no events read since the death: its cause is not known yet
	if read, ok := r.Data.EventsRead[pool]; !ok || read.Before(to) {
		return "not_read", ""
	}
	after := 0.0
	if rd.ReserveUSD != nil {
		after = *rd.ReserveUSD
	}
	best, bestTx := 0.0, ""
	for _, e := range r.Data.Events[pool] {
		if e.Kind != "remove" || e.At.Before(from) || e.At.After(to) {
			continue
		}
		if e.USD > best {
			best, bestTx = e.USD, e.Tx
		}
	}
	if best > 0 && best/(best+after) >= RemovedShare {
		return "liquidity_removed", bestTx
	}
	return "faded", ""
}

func (r *Result) computeDeaths() {
	scopes := append([]string{All}, padIDs(r.Pads)...)
	w := r.Cohort
	for _, def := range lifetable.Definitions {
		if def.Trading {
			continue
		}
		counts := map[string]map[string]int{}
		example := map[string]map[string]string{}
		for _, s := range scopes {
			counts[s], example[s] = map[string]int{}, map[string]string{}
		}
		for _, l := range r.Data.Launches {
			for i, st := range lifetable.States(l, def, r.AsOf) {
				if st != lifetable.Died {
					continue
				}
				c, tx := r.CauseOf(l, i)
				r.Deaths = append(r.Deaths, Death{Launch: l.ID, Floor: def.Key, Age: lifetable.Ages[i].Key, Cause: c, Tx: tx})
				if l.BornAt.Before(w.From) || !l.BornAt.Before(w.End()) {
					break
				}
				for _, s := range []string{All, l.Launchpad} {
					if counts[s] == nil {
						continue
					}
					counts[s][c]++
					if tx != "" && example[s][c] == "" {
						example[s][c] = tx
					}
				}
				break
			}
		}
		for _, s := range scopes {
			total := 0
			for _, v := range counts[s] {
				total += v
			}
			var out []Cause
			for _, co := range causeOrder {
				id := fmt.Sprintf("cause.%s.%s.%s.%s", s, def.Key, w.Key(), co.id)
				sh := lifetable.NewShare(counts[s][co.id], total)
				out = append(out, Cause{Cause: co.id, Label: co.label, Term: co.term, Count: counts[s][co.id], Share: sh, ExampleTx: example[s][co.id], FigureID: id})
				f := figures.FromShare(id, fmt.Sprintf("Deaths with the cause “%s”, %s, born %s", co.label, r.PadName(s), w.Label()), sh,
					figures.Scope{Launchpad: s, Definition: def.Key, From: w.From, To: w.End(), Split: "cause:" + co.id}, r.AsOf)
				f.Source = "deaths"
				f.Definition = fmt.Sprintf("For each launch that fell below %s, the largest liquidity removal between the reading before and the reading that found it dead. If it took half the pool or more, the cause is liquidity removed; otherwise faded away. Venues that do not report liquidity events are not covered.", note.FormatUSD(def.Floor))
				r.Figures[id] = f
			}
			r.Causes[s+"|"+def.Key] = out
		}
	}
}

// CheckLabels name the five safety checks carried from the harness, with
// their glossary entries in the Guide's All words list.
var CheckLabels = []struct{ ID, Label, Term string }{
	{"mint_authority", "Creator can still mint", "creator-can-still-mint"},
	{"freeze_authority", "Creator can freeze", "creator-can-freeze"},
	{"token_extensions", "Risky Token-2022 extensions", "safety-check"},
	{"top10_concentration", "Ten largest holders over 30%", "ten-largest-holders"},
	{"dev_held_share", "Creator holds over 10%", "safety-check"},
}

var outcomeLabels = []struct{ id, label string }{{"pass", "Passed"}, {"fail", "Failed"}, {"could_not_run", "Could not run"}}

// alive7d is a launch's 7-day state at the $5,000 floor: 1 alive, 0 dead,
// -1 not known (too young or unread).
func (r *Result) alive7d(l lifetable.Launch) int {
	d, _ := lifetable.DefinitionByKey("liquid_5k")
	switch lifetable.States(l, d, r.AsOf)[4] {
	case lifetable.Alive:
		return 1
	case lifetable.Died, lifetable.Dead:
		return 0
	}
	return -1
}

func (r *Result) computeChecks() {
	scopes := append([]string{All}, padIDs(r.Pads)...)
	from := time.Time{}
	if len(r.Weeks) > 0 {
		from = r.Weeks[0].From
	}
	type kn struct{ k, n, all int }
	for _, s := range scopes {
		var splits []CheckSplit
		for _, c := range CheckLabels {
			cnt := map[string]*kn{}
			for _, o := range outcomeLabels {
				cnt[o.id] = &kn{}
			}
			for _, l := range r.Data.Launches {
				if s != All && l.Launchpad != s {
					continue
				}
				for _, ch := range r.Data.Checks[l.ID] {
					if ch.CheckID != c.ID || cnt[ch.Outcome] == nil {
						continue
					}
					cnt[ch.Outcome].all++
					switch r.alive7d(l) {
					case 1:
						cnt[ch.Outcome].k++
						cnt[ch.Outcome].n++
					case 0:
						cnt[ch.Outcome].n++
					}
				}
			}
			sp := CheckSplit{CheckID: c.ID, Label: c.Label, Term: c.Term}
			var ids []string
			for _, o := range outcomeLabels {
				id := fmt.Sprintf("check.%s.%s.%s", s, c.ID, o.id)
				sh := lifetable.NewShare(cnt[o.id].k, cnt[o.id].n)
				sp.Rows = append(sp.Rows, CheckRow{Outcome: o.id, Label: o.label, N: cnt[o.id].all, Survival7d: sh, FigureID: id})
				f := figures.FromShare(id, fmt.Sprintf("Alive at 7 days when “%s” %s, %s", c.Label, map[string]string{"pass": "passed", "fail": "failed", "could_not_run": "could not run"}[o.id], r.PadName(s)), sh,
					figures.Scope{Launchpad: s, Definition: "liquid_5k", From: from, To: r.AsOf, Age: "7d", Split: "check:" + c.ID + ":" + o.id}, r.AsOf)
				f.Source = "birth_checks"
				f.Definition = "Safety checks are read once, when a launch is sampled (ten minutes to two hours after its birth, not at birth), on a subsample of launches. A check with no reading is “could not run”, never a pass. Alive means the pool held $5,000 or more at the 7-day reading; launches not yet 7 days old are left out. Holder figures from CoinGecko are in beta."
				f.Counts["checked"] = cnt[o.id].all
				r.Figures[id] = f
				ids = append(ids, id)
			}
			sp.Sentence = note.Check(c.Label, sp.Rows[0].Survival7d, sp.Rows[1].Survival7d, r.AsOf, r.Kind, ids[:2])
			splits = append(splits, sp)
		}
		r.Checks[s] = splits
	}
}

func (r *Result) computeSectors() {
	type kn struct{ k, n, all int }
	by := map[string]*kn{}
	none := &kn{}
	for _, l := range r.Data.Launches {
		ss := r.Data.Sectors[l.ID]
		targets := []*kn{}
		if len(ss) == 0 {
			targets = append(targets, none)
		}
		for _, s := range ss {
			if by[s] == nil {
				by[s] = &kn{}
			}
			targets = append(targets, by[s])
		}
		st := r.alive7d(l)
		for _, t := range targets {
			t.all++
			if st >= 0 {
				t.n++
				t.k += st
			}
		}
	}
	from := time.Time{}
	if len(r.Weeks) > 0 {
		from = r.Weeks[0].From
	}
	mk := func(id string, c *kn) SectorRow {
		fid := "sector." + id + ".surv7d"
		sh := lifetable.NewShare(c.k, c.n)
		f := figures.FromShare(fid, "Alive at 7 days, launches in the sector "+id, sh,
			figures.Scope{Launchpad: All, Definition: "liquid_5k", From: from, To: r.AsOf, Age: "7d", Split: "sector:" + id}, r.AsOf)
		f.Definition = "A launch's sectors are its CoinGecko categories as read when it was sampled (a later read reaches only survivors, so it is not used here), mapped to Half-Life's kept list of Solana sectors. A launch with no sector is counted under No sector, not dropped. Alive means the pool held $5,000 or more at the 7-day reading."
		f.Counts["launches"] = c.all
		r.Figures[fid] = f
		return SectorRow{ID: id, Launches: c.all, Survival7d: sh, FigureID: fid}
	}
	ids := make([]string, 0, len(by))
	for id := range by {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		r.Sectors = append(r.Sectors, mk(id, by[id]))
	}
	r.NoSector = mk("none", none)
}

// BuyerMin is the fewest early buys a wallet needs to be listed.
const BuyerMin = 30

// BuyerK is the pull toward the average for small samples, carried from
// the harness wallet scores (ShrunkScore, k = 20).
const BuyerK = 20.0

// ShrunkScore is (n·mean + k·base)/(n+k), carried from
// meme/core/internal/model/wallet.go.
func ShrunkScore(n int, mean, base, k float64) float64 {
	if n <= 0 {
		return base
	}
	return (float64(n)*mean + k*base) / (float64(n) + k)
}

func (r *Result) computeBuyers() {
	type acc struct {
		buys, known, alive int
		pads               map[string]bool
		last               time.Time
		seen               map[int64]bool
	}
	by := map[string]*acc{}
	var bk, bn int
	counted := map[int64]bool{}
	for _, b := range r.Data.Buys {
		l, ok := r.Data.Launch(b.Launch)
		if !ok {
			continue
		}
		a := by[b.Wallet]
		if a == nil {
			a = &acc{pads: map[string]bool{}, seen: map[int64]bool{}}
			by[b.Wallet] = a
		}
		if a.seen[b.Launch] {
			continue
		}
		a.seen[b.Launch] = true
		a.buys++
		a.pads[l.Launchpad] = true
		if b.At.After(a.last) {
			a.last = b.At
		}
		st := r.alive7d(l)
		if st >= 0 {
			a.known++
			a.alive += st
			if !counted[l.ID] {
				counted[l.ID] = true
				bn++
				bk += st
			}
		}
	}
	if bn == 0 {
		return
	}
	base := float64(bk) / float64(bn)
	for w, a := range by {
		if a.buys < BuyerMin || a.known < BuyerMin {
			continue
		}
		lo, hi := lifetable.Wilson(a.alive, a.known, lifetable.Z90)
		var pads []string
		for p := range a.pads {
			pads = append(pads, p)
		}
		sort.Strings(pads)
		r.Buyers = append(r.Buyers, Buyer{Wallet: w, EarlyBuys: a.buys, Known: a.known, Alive7d: a.alive,
			Share: ShrunkScore(a.known, float64(a.alive)/float64(a.known), base, BuyerK), Lo: lo, Hi: hi, Launchpads: pads, LastSeen: a.last})
	}
	sort.Slice(r.Buyers, func(i, j int) bool {
		if r.Buyers[i].Share != r.Buyers[j].Share {
			return r.Buyers[i].Share > r.Buyers[j].Share
		}
		return r.Buyers[i].Wallet < r.Buyers[j].Wallet
	})
	r.computeBands()
}

// computeBands ranks wallets on launches born before the cohort week and
// reports each tenth on launches born from it on (review finding 17): the
// top of a ranking always beats the average of what it was ranked on, so
// the bands are tested on launches the ranking never saw. The base is the
// later launches with a recorded early buy, not all launches.
func (r *Result) computeBands() {
	cut := r.Cohort.From
	type rec struct{ rk, rn, tk, tn int }
	by := map[string]*rec{}
	seen := map[string]bool{}
	tested := map[int64]int{}
	var bk, bn int
	for _, b := range r.Data.Buys {
		l, ok := r.Data.Launch(b.Launch)
		if !ok {
			continue
		}
		key := b.Wallet + "|" + fmt.Sprint(b.Launch)
		if seen[key] {
			continue
		}
		seen[key] = true
		st := r.alive7d(l)
		if st < 0 {
			continue
		}
		x := by[b.Wallet]
		if x == nil {
			x = &rec{}
			by[b.Wallet] = x
		}
		if l.BornAt.Before(cut) {
			x.rn++
			x.rk += st
			bk, bn = bk+st, bn+1
			continue
		}
		x.tn++
		x.tk += st
		tested[l.ID] = st
	}
	r.BandsRankedBefore = &cut
	if bn == 0 || len(tested) == 0 {
		return
	}
	rankBase := float64(bk) / float64(bn)
	var tk int
	for _, st := range tested {
		tk += st
	}
	base := float64(tk) / float64(len(tested))
	r.BaseShare = &base
	type ranked struct {
		wallet string
		score  float64
		r      *rec
	}
	var rs []ranked
	for w, x := range by {
		if x.rn < BuyerMin || x.tn == 0 {
			continue
		}
		rs = append(rs, ranked{w, ShrunkScore(x.rn, float64(x.rk)/float64(x.rn), rankBase, BuyerK), x})
	}
	sort.Slice(rs, func(i, j int) bool {
		if rs[i].score != rs[j].score {
			return rs[i].score > rs[j].score
		}
		return rs[i].wallet < rs[j].wallet
	})
	bs := make([]Buyer, len(rs))
	for i, x := range rs {
		bs[i] = Buyer{Wallet: x.wallet, Known: x.r.tn, Alive7d: x.r.tk}
	}
	r.BuyerBands = bands(bs, base, cut)
}

// BuyerBand is one group of qualifying wallets, published without their
// addresses: the top tenth by share, the middle, the bottom tenth.
type BuyerBand struct {
	Band     string   `json:"band"`
	Label    string   `json:"label"`
	Wallets  int      `json:"wallets"`
	Buys     int      `json:"early_buys_known"`
	Alive    int      `json:"alive_7d"`
	Share    *float64 `json:"share"`
	Lo       *float64 `json:"lo"`
	Hi       *float64 `json:"hi"`
	VsBase   *float64 `json:"times_base"` // share over the base share
	Sentence string   `json:"sentence"`
}

// bands pools the later record (Known, Alive7d) of each tenth of wallets
// ranked best first on the earlier one. Fewer than 10 wallets give no
// bands: a tenth would be one wallet.
func bands(bs []Buyer, base float64, cut time.Time) []BuyerBand {
	n := len(bs)
	if n < 10 {
		return nil
	}
	tenth := (n + 9) / 10
	parts := []struct {
		id, label string
		rows      []Buyer
	}{
		{"top", "Top tenth", bs[:tenth]},
		{"middle", "Middle", bs[tenth : n-tenth]},
		{"bottom", "Bottom tenth", bs[n-tenth:]},
	}
	var out []BuyerBand
	for _, p := range parts {
		b := BuyerBand{Band: p.id, Label: p.label, Wallets: len(p.rows)}
		for _, x := range p.rows {
			b.Buys += x.Known
			b.Alive += x.Alive7d
		}
		if b.Buys > 0 {
			sh := float64(b.Alive) / float64(b.Buys)
			lo, hi := lifetable.Wilson(b.Alive, b.Buys, lifetable.Z90)
			b.Share, b.Lo, b.Hi = &sh, &lo, &hi
			if base > 0 {
				v := sh / base
				b.VsBase = &v
				b.Sentence = fmt.Sprintf("%s of early buyers (%d wallets, ranked on launches born before %s): the later launches they bought early were alive at 7 days %s often as all early-bought later launches.",
					p.label, b.Wallets, note.DayMonth(cut), timesWord(v))
			}
		}
		out = append(out, b)
	}
	return out
}

func timesWord(v float64) string {
	if v >= 0.95 && v <= 1.05 {
		return "about as"
	}
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.1f", v), "0"), ".") + " times as"
}
