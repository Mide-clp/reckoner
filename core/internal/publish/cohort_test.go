package publish

import (
	"testing"
	"time"

	"github.com/mide-clp/half-life/core/internal/lifetable"
	"github.com/mide-clp/half-life/core/internal/model"
)

// Sampling began again on Wednesday 2 Dec 2026 with nothing before it. On
// Saturday 5 Dec the last full week (23 to 29 Nov) is empty, so the cohort
// is the week in progress, marked partial. A week later the full week has
// tokens and is the cohort again.
func TestCohortSkipsAnEmptyWeek(t *testing.T) {
	born := time.Date(2026, 12, 2, 20, 0, 0, 0, time.UTC)
	d := &model.Data{AsOf: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC), ByID: map[int64]int{}}
	for i := 0; i < 3; i++ {
		d.ByID[int64(i+1)] = i
		d.Launches = append(d.Launches, lifetable.Launch{ID: int64(i + 1), BornAt: born.Add(time.Duration(i) * time.Hour), Readings: map[string]lifetable.Reading{}})
	}
	r := Compute(d, "live")
	if r.Cohort.Key() != "2026-11-30" || r.Cohort.N != 3 || !r.Cohort.Partial {
		t.Errorf("5 Dec: %+v", r.Cohort)
	}
	d.AsOf = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	r = Compute(d, "live")
	if r.Cohort.Key() != "2026-11-30" || r.Cohort.N != 3 || r.Cohort.Partial {
		t.Errorf("8 Dec: %+v", r.Cohort)
	}
}
