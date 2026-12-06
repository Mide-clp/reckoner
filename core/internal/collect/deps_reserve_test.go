package collect

import (
	"testing"
	"time"
)

func TestAppCeiling(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 12, 5, h, m, 0, 0, time.UTC) }
	// the whole day is ahead at midnight; four hours are at 20:00; the floor holds at the end
	if Reserve(at(0, 0)) != 1440 || Reserve(at(20, 0)) != 240 || Reserve(at(23, 50)) != ReserveFloor {
		t.Fatalf("reserve: %d %d %d", Reserve(at(0, 0)), Reserve(at(20, 0)), Reserve(at(23, 50)))
	}
	if AppCeiling("lists", 7300, at(12, 0)) != 7300 || AppCeiling("followups", 7300, at(12, 0)) != 7300 ||
		AppCeiling("birth", 7300, at(12, 0)) != 6580 || AppCeiling("reader", 7300, at(20, 0)) != 7060 || AppCeiling("discovery", 90, at(20, 0)) != 90 {
		t.Fatal("ceiling")
	}
	for name := range reserved {
		if Ceiling(name) == 0 && name != "narratives.detect" {
			t.Errorf("%s is reserved but is no loop with calls", name)
		}
	}
}
