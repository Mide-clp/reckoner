package app

import (
	"testing"
	"time"
)

// Days sealed before the rename keep their label, so their memos still
// match; every day after carries the new one.
func TestSlugOn(t *testing.T) {
	d := func(s string) time.Time { v, _ := time.Parse("2006-01-02 15:04", s); return v }
	for at, want := range map[string]string{
		"2026-12-04 00:00": "half-life", "2026-12-06 23:59": "half-life",
		"2026-12-07 00:00": "reckoner", "2026-12-07 12:00": "reckoner", "2027-01-01 00:00": "reckoner",
	} {
		if got := SlugOn(d(at)); got != want {
			t.Errorf("%s: %s, want %s", at, got, want)
		}
	}
}
