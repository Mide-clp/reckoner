package collect

import "testing"

// TestNoSharedBirthVenue (review finding 21): a capped launchpad on a
// shared birth venue would keep only its newest pools of the slot and lose
// the spread across it. Today every launchpad has a birth venue of its own;
// this fails if a map change brings sharing back, so the cap is revisited
// then.
func TestNoSharedBirthVenue(t *testing.T) {
	for _, v := range Venues() {
		if len(v.Pads) > 1 {
			t.Errorf("venue %s is shared by %d launchpads: spread the per-pad cap across the slot first", v.Dex, len(v.Pads))
		}
	}
}
