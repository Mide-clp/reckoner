package api

import (
	"context"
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
