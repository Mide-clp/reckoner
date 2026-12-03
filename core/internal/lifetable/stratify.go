package lifetable

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
)

// Stratify makes the all-launchpads table from the launchpads' tables of
// the same cohort and definition. Each launchpad's survival is weighted by
// its share of the cohort's estimated births (weights), not by how many of
// its launches the sample took: the sample takes up to 100 an hour from
// each launchpad whatever its volume, so a pooled table would speak for
// the sample, not for Solana's launches. The range is the normal
// approximation over the strata at 90%; counts stay the sample's.
func Stratify(parts []Table, weights []float64, d Definition) Table {
	t := Table{Launchpad: "", Definition: d.Key, Rows: make([]Row, len(Ages)), Weighted: true}
	h := sha256.New()
	for i, p := range parts {
		t.N += p.N
		fmt.Fprintf(h, "%s|%.6f|", p.InputHash, weights[i])
	}
	for i, a := range Ages {
		r := &t.Rows[i]
		r.Age = a.Key
		var w, sum, variance float64
		for j, p := range parts {
			pr := p.Rows[i]
			r.AtRisk += pr.AtRisk
			r.Deaths += pr.Deaths
			r.DeathsMissing += pr.DeathsMissing
			r.Dead += pr.Dead
			r.Revived += pr.Revived
			r.Alive += pr.Alive
			r.NotYet += pr.NotYet
			r.Unread += pr.Unread
			if pr.AtRisk == 0 || weights[j] <= 0 {
				continue
			}
			s := float64(pr.Alive) / float64(pr.AtRisk)
			w += weights[j]
			sum += weights[j] * s
			variance += weights[j] * weights[j] * s * (1 - s) / float64(pr.AtRisk)
		}
		if r.AtRisk < MinSample || w == 0 {
			r.Reason = TooFew
			if r.AtRisk == 0 && r.NotYet > 0 {
				r.Reason = ReasonNotYet
			}
			continue
		}
		v := sum / w
		se := math.Sqrt(variance) / w
		lo, hi := max(0, v-Z90*se), min(1, v+Z90*se)
		r.Survival, r.Lo, r.Hi = &v, &lo, &hi
	}
	t.HalfLife, t.HalfLifeHours = HalfLife(t.Rows)
	t.InputHash = hex.EncodeToString(h.Sum(nil))
	return t
}
