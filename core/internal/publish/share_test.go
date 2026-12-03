package publish

import (
	"math"
	"testing"
	"time"

	"github.com/mide-clp/half-life/core/internal/model"
)

// TestWeekShareCountsGapsAndUsesTheWeek: the share is over the week's own
// slots, and a half-hour with no slot read counts as none covered.
func TestWeekShareCountsGapsAndUsesTheWeek(t *testing.T) {
	week := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	asOf := week.Add(time.Hour) // two half-hours of the week so far
	est := 400
	d := &model.Data{AsOf: asOf, Slots: []model.Slot{
		// the week before: read to the end, must not count
		{Pad: "pump-fun", Start: week.Add(-time.Hour), Minutes: 30, Taken: 10, ReadToEnd: true},
		// one slot of the two in the week, 50 of 400 taken; the other is a gap
		{Pad: "pump-fun", Start: week, Minutes: 30, Taken: 50, Estimated: &est},
	}}
	r := &Result{AsOf: asOf, Data: d}
	s, births := r.WeekShare("pump-fun", week)
	if s == nil || math.Abs(*s-0.0625) > 1e-9 {
		t.Fatalf("share %v, want 50/400 over half the time = 0.0625", s)
	}
	if births != 800 {
		t.Errorf("births %v, want 400 a half-hour over the hour = 800", births)
	}
	if all, _ := r.WeekShare(All, week); all == nil || math.Abs(*all-0.0625) > 1e-9 {
		t.Errorf("all share %v", all)
	}
}
