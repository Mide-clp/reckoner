package collect

import "testing"

func TestAppCeiling(t *testing.T) {
	if AppCeiling("lists", 7300) != 7300 || AppCeiling("followups", 7300) != 7300 || AppCeiling("birth", 7300) != 6300 || AppCeiling("sampler", 500) != 500 {
		t.Fatal("reserve")
	}
	for name := range reserved {
		if Ceiling(name) == 0 && name != "narratives.detect" {
			t.Errorf("%s is reserved but is no loop with calls", name)
		}
	}
}
