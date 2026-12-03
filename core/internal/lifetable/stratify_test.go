package lifetable

import (
	"math"
	"testing"
)

// TestStratifyWeighsByBirths: a launchpad with nine in ten births but a
// third of the sample decides nine tenths of the all-launchpads figure.
func TestStratifyWeighsByBirths(t *testing.T) {
	d, _ := DefinitionByKey("liquid_5k")
	mk := func(alive, atRisk int) Table {
		rows := make([]Row, len(Ages))
		for i := range rows {
			rows[i] = Row{Age: Ages[i].Key, Alive: alive, AtRisk: atRisk, Dead: atRisk - alive}
		}
		return Table{N: atRisk, Rows: rows}
	}
	big := mk(10, 100)   // 10% survive, 9 of 10 births
	small := mk(60, 200) // 30% survive, 1 of 10 births
	got := Stratify([]Table{big, small}, []float64{900, 100}, d)
	v := got.Rows[0].Survival
	if v == nil || math.Abs(*v-0.12) > 1e-9 {
		t.Fatalf("survival %v, want 0.12 (pooled would be %.3f)", v, 70.0/300)
	}
	if got.N != 300 || got.Rows[0].AtRisk != 300 || !got.Weighted {
		t.Errorf("counts %d %d weighted %v", got.N, got.Rows[0].AtRisk, got.Weighted)
	}
	if *got.Rows[0].Lo >= 0.12 || *got.Rows[0].Hi <= 0.12 {
		t.Errorf("range %.3f-%.3f", *got.Rows[0].Lo, *got.Rows[0].Hi)
	}
	if few := Stratify([]Table{mk(1, 10)}, []float64{1}, d); few.Rows[0].Survival != nil {
		t.Error("ten launches made a figure")
	}
}
