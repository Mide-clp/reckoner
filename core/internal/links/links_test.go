package links

import "testing"

func TestCleanURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://solscan.io/token/abc?utm_source=x": "https://solscan.io/token/abc",
		"https://www.coingecko.com/en/coins/x":      "https://www.coingecko.com/en/coins/x",
	} {
		if got, ok := CleanURL(in); !ok || got != want {
			t.Errorf("%s: got %q %v", in, got, ok)
		}
	}
	for _, bad := range []string{"javascript:alert(1)", "https://user:pw@x.io/", "ftp://x.io", "https://localhost/"} {
		if _, ok := CleanURL(bad); ok {
			t.Errorf("%s passed", bad)
		}
	}
}

func TestNoTradingLinks(t *testing.T) {
	for _, l := range append(TokenLinks("Mint111"), PairLinks("Pool111")...) {
		if l.Label == "Jupiter" || l.Label == "RugCheck" || l.Label == "Birdeye" {
			t.Fatalf("trading or rating link %s", l.Label)
		}
	}
	if TxLink("abc", "devnet") != "https://solscan.io/tx/abc?cluster=devnet" {
		t.Fatal("devnet tx link")
	}
}
