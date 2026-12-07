package api

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/half-life/core/internal/collect"
)

// At a limit a reader is told the day's allowance is reached and when more
// comes, never what they did before it.
func TestLimitWordsAreTheDaysAllowance(t *testing.T) {
	for _, e := range []error{collect.ErrChecksSignedOut, collect.ErrChecksSignedIn, collect.ErrTradesVisitor, collect.ErrHoldingsAllowance, collect.ErrAllowance} {
		w := httptest.NewRecorder()
		limited(w, fmt.Errorf("read: %w", e))
		body := w.Body.String()
		if w.Code != 429 || !strings.Contains(body, "You've reached today's limit") || !strings.Contains(body, `"resets_at":"`) || strings.Contains(body, "UTC") {
			t.Errorf("%v: %d %s", e, w.Code, body)
		}
		for _, bad := range []string{"you have", "You have", "looked up", "checked", "new to you"} {
			if strings.Contains(body, bad) {
				t.Errorf("%v: says %q: %s", e, bad, body)
			}
		}
	}
}

func TestLimitResetsAtNextMidnightUTC(t *testing.T) {
	w := httptest.NewRecorder()
	writeLimit(w, msgDaily, time.Date(2026, 12, 31, 23, 59, 0, 0, time.FixedZone("x", 3600)))
	if !strings.Contains(w.Body.String(), `"resets_at":"2027-01-01T00:00:00Z"`) {
		t.Fatal(w.Body.String())
	}
}
