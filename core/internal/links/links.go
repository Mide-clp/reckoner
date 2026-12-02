// Package links builds the outside links on a pool page.
//
// Carried from crypto-research-harness core/internal/identity/links.go
// (Link, the chain table's Solana row, TokenLinks, PairLinks, CoinLinks,
// CleanURL), cut to Solana and to Solscan, GeckoTerminal and CoinGecko:
// Half-Life does not rate or trade, so the RugCheck, Jupiter, Birdeye and
// DexScreener links are left out, as are CoinMarketCap, stocks and DefiLlama.
package links

import (
	"net/url"
	"strings"
	"unicode"
)

// Link is one place to look.
type Link struct {
	Kind  string `json:"kind"` // explorer, chart, data
	Label string `json:"label"`
	URL   string `json:"url"`
}

// TokenLinks are a mint's pages.
func TokenLinks(mint string) []Link {
	mint = strings.TrimSpace(mint)
	if mint == "" {
		return nil
	}
	p := url.PathEscape(mint)
	return keep([]Link{
		{Kind: "explorer", Label: "Solscan token", URL: "https://solscan.io/token/" + p},
		{Kind: "chart", Label: "GeckoTerminal token", URL: "https://www.geckoterminal.com/solana/tokens/" + p},
	})
}

// PairLinks are a pool's pages.
func PairLinks(pool string) []Link {
	pool = strings.TrimSpace(pool)
	if pool == "" {
		return nil
	}
	p := url.PathEscape(pool)
	return keep([]Link{
		{Kind: "explorer", Label: "Solscan pool", URL: "https://solscan.io/account/" + p},
		{Kind: "chart", Label: "GeckoTerminal pool", URL: "https://www.geckoterminal.com/solana/pools/" + p},
	})
}

// TxLink is a transaction on Solscan.
func TxLink(sig, cluster string) string {
	if sig == "" {
		return ""
	}
	u := "https://solscan.io/tx/" + url.PathEscape(sig)
	if cluster == "devnet" {
		u += "?cluster=devnet"
	}
	return u
}

// CoinLinks are the CoinGecko coin page for a listed token.
func CoinLinks(id string) []Link {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	return keep([]Link{{Kind: "data", Label: "CoinGecko: listed", URL: "https://www.coingecko.com/en/coins/" + url.PathEscape(strings.ToLower(id))}})
}

func keep(ls []Link) []Link {
	var out []Link
	for _, l := range ls {
		if u, ok := CleanURL(l.URL); ok {
			l.URL = u
			out = append(out, l)
		}
	}
	return out
}

// CleanURL validates a URL for serving: http or https only, a host with a
// dot, no credentials, no whitespace or control characters, at most 2048
// characters, and no tracking parameters.
func CleanURL(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 2048 {
		return "", false
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f || unicode.IsSpace(r) {
			return "", false
		}
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if u.User != nil || host == "" || !strings.Contains(host, ".") || strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") {
		return "", false
	}
	q := u.Query()
	for k := range q {
		lk := strings.ToLower(k)
		if strings.HasPrefix(lk, "utm_") || lk == "ref" || lk == "fbclid" || lk == "gclid" {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	u.Scheme, u.Host = scheme, strings.ToLower(u.Host)
	return u.String(), true
}
