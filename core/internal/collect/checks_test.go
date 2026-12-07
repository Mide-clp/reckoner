package collect

import "testing"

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
