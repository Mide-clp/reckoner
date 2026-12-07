package collect

import (
	"context"
	"testing"
	"time"
)

// 17 calls through an 8-a-second pacer take at least two seconds.
func TestPacer(t *testing.T) {
	p := &pacer{gap: time.Second / SolanaPerSecond}
	start := time.Now()
	for i := 0; i < 2*SolanaPerSecond+1; i++ {
		if err := p.wait(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if d := time.Since(start); d < 2*time.Second-20*time.Millisecond {
		t.Errorf("17 calls in %v", d)
	}
}
