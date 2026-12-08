package collect

import (
	"testing"
	"time"
)

// A reader with no session is held to 3 checks a day and shares 5 with
// everyone at the same network address; a signed-in reader gets 25.
func TestWalletCheckCounters(t *testing.T) {
	b := &Bags{Salt: "test"}
	a := b.checks("t", SignedOut("203.0.113.9", "cookie one"))
	c := b.checks("t", SignedOut("203.0.113.9", "cookie two"))
	if len(a) != 2 || a[0].max != ChecksVisitor || a[1].max != ChecksAddress || a[0].full != ErrChecksSignedOut {
		t.Fatalf("signed out: %+v", a)
	}
	if a[0].host == c[0].host || a[1].host != c[1].host {
		t.Errorf("two browsers at one address: own counters %v, shared counter %v", a[0].host != c[0].host, a[1].host == c[1].host)
	}
	in := b.checks("t", SignedIn("wallet", "browser one"))
	if len(in) != 1 || in[0].max != ChecksSignedIn || in[0].full != ErrChecksSignedIn {
		t.Fatalf("signed in: %+v", in)
	}
	if in2 := b.checks("t", SignedIn("wallet", "browser two")); in2[0].host == in[0].host {
		t.Error("one wallet in two browsers shares a counter")
	}
	if h := b.checks("h", SignedOut("203.0.113.9", "cookie one")); h[0].host == a[0].host {
		t.Error("holdings and trades share a counter")
	}
}

func TestSecondTabTakesNoCheck(t *testing.T) {
	b := &Bags{Salt: "test"}
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	v := SignedOut("203.0.113.9", "0123456789abcdef0123456789abcdef")
	if len(b.visitorChecks("t", v, "W1", now)) == 0 {
		t.Fatal("a first check must take a check of the day")
	}
	b.recent(v, "W1", now, true)
	if c := b.visitorChecks("h", v, "W1", now.Add(9*time.Minute)); c != nil {
		t.Fatalf("the second tab within 10 minutes took %d counters", len(c))
	}
	if len(b.visitorChecks("h", v, "W2", now.Add(time.Minute))) == 0 {
		t.Fatal("another wallet must take a check")
	}
	if len(b.visitorChecks("h", v, "W1", now.Add(11*time.Minute))) == 0 {
		t.Fatal("after 10 minutes a check is taken again")
	}
}
