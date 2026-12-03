package editions

import (
	"testing"
	"time"

	"github.com/mide-clp/half-life/core/internal/model"
)

// TestFirstSampled covers review finding 5: a week whose sampling began on
// Thursday is frozen, and says it covers Thursday to Sunday only.
func TestFirstSampled(t *testing.T) {
	week := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	slot := func(d time.Time) model.Slot { return model.Slot{Start: d, Minutes: 30} }
	d := &model.Data{Slots: []model.Slot{
		slot(time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)), // the week before
		slot(time.Date(2026, 12, 3, 9, 30, 0, 0, time.UTC)),
		slot(time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)),
	}}
	if got := FirstSampled(d, week); !got.Equal(time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("first sampled = %v, want 3 December", got)
	}
	if got := FirstSampled(&model.Data{}, week); !got.Equal(week) {
		t.Errorf("no slots: %v, want the week's Monday", got)
	}
	if AsOfFor(week) != time.Date(2026, 12, 14, 0, 30, 0, 0, time.UTC) {
		t.Errorf("the week of 30 November freezes at %v", AsOfFor(week))
	}
}
