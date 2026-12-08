package collect

import "testing"

// TestNoSharedBirthVenue: a capped launchpad on a shared birth venue would
// keep only its newest pools of the slot and lose the spread across it. Every
// launchpad has a birth venue of its own. This test fails if a map change
// brings sharing back, so that the cap gets a new check.
func TestNoSharedBirthVenue(t *testing.T) {
	for _, v := range Venues() {
		if len(v.Pads) > 1 {
			t.Errorf("venue %s is shared by %d launchpads: spread the per-pad cap across the slot first", v.Dex, len(v.Pads))
		}
	}
}
