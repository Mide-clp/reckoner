package collect

import (
	"context"
	"sync"
	"time"
)

// SolanaPerSecond is the most Solana reads the loops make in one second,
// together: 80% of the smallest plan's 10 a second, so a burst never meets
// the provider's limit.
const SolanaPerSecond = 8

// pacer lets calls through at most perSecond a second, evenly spaced.
type pacer struct {
	mu   sync.Mutex
	gap  time.Duration
	next time.Time
}

var solana = &pacer{gap: time.Second / SolanaPerSecond}

// wait blocks until the next call may go, or ctx ends.
func (p *pacer) wait(ctx context.Context) error {
	p.mu.Lock()
	now := time.Now()
	at := p.next
	if at.Before(now) {
		at = now
	}
	p.next = at.Add(p.gap)
	p.mu.Unlock()
	if d := time.Until(at); d > 0 {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	}
	return nil
}
