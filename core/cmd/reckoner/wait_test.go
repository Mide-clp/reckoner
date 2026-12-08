package main

import (
	"testing"
	"time"
)

// A restart does not bring a run forward, so a day with restarts spends no
// more calls than a day without.
func TestFirstWait(t *testing.T) {
	now := time.Date(2026, 12, 5, 20, 0, 0, 0, time.UTC)
	d := 15 * time.Minute
	for _, c := range []struct {
		ago   time.Duration
		known bool
		want  time.Duration
	}{
		{4 * time.Minute, true, 11 * time.Minute}, // restarted 4 minutes after a run
		{15 * time.Minute, true, 0},               // its turn has come
		{3 * time.Hour, true, 0},                  // long overdue
		{4 * time.Minute, false, 0},               // never ran
		{-time.Minute, true, 0},                   // a clock set back
	} {
		if got := firstWait(now.Add(-c.ago), c.known, d, now); got != c.want {
			t.Errorf("last run %v ago (known %v): wait %v, want %v", c.ago, c.known, got, c.want)
		}
	}
}
