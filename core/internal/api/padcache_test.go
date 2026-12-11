package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A kept launchpad answer is returned without counting, and readers who
// arrive while the first count runs share that one count.
func TestPadAnswerKeptAndShared(t *testing.T) {
	s := &Server{}
	var n atomic.Int32
	count := func(context.Context) (any, error) {
		n.Add(1)
		time.Sleep(50 * time.Millisecond)
		return "page", nil
	}
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if b, err := s.padAnswer(context.Background(), "pad|x|w", count); err != nil || b != "page" {
				t.Errorf("answer %v, %v", b, err)
			}
		}()
	}
	wg.Wait()
	if n.Load() != 1 {
		t.Fatalf("5 readers at once counted %d times, want 1", n.Load())
	}
	t0 := time.Now()
	if _, err := s.padAnswer(context.Background(), "pad|x|w", count); err != nil || time.Since(t0) > 20*time.Millisecond || n.Load() != 1 {
		t.Fatalf("a kept answer was counted again (%d counts, %s)", n.Load(), time.Since(t0))
	}
	// an old answer is still returned at once, and counted again behind the reader
	s.pads.lock()
	s.pads.at["pad|x|w"] = time.Now().Add(-2 * padsTTL)
	s.pads.Unlock()
	t0 = time.Now()
	if _, err := s.padAnswer(context.Background(), "pad|x|w", count); err != nil || time.Since(t0) > 20*time.Millisecond {
		t.Fatalf("an old answer made the reader wait %s", time.Since(t0))
	}
	time.Sleep(150 * time.Millisecond)
	if n.Load() != 2 {
		t.Fatalf("the old answer was counted %d times in all, want 2", n.Load())
	}
}

// The named narratives are answered from the kept answer: a reader does not
// wait for the database (there is none here), and gets what was kept.
func TestNamedNarrativesAnsweredFromKept(t *testing.T) {
	s := &Server{}
	s.pads.lock()
	s.pads.body[namedKey], s.pads.at[namedKey] = map[string]any{"named": []int{7}}, time.Now()
	s.pads.Unlock()
	w := httptest.NewRecorder()
	s.calls(w, httptest.NewRequest("GET", "/api/narratives/named", nil))
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"named":[7]}` {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
}

// Each coin's days are asked for by coin and day, inside the days wanted.
func TestSinceSQLKeepsToTheDaysAsked(t *testing.T) {
	q := sinceSQL(`x.day >= c.day`)
	if !strings.Contains(q, `x.coin_id = c.coin_id and x.day >= c.day and x.price_usd > 0`) {
		t.Fatalf("the days asked for are not in the coin's lookup:\n%s", q)
	}
}
