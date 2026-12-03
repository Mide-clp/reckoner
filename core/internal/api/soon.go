package api

import (
	"fmt"
	"html"
	"net/http"
	"strings"
)

// screens are the reader's pages (HANDOFF section 1), by route prefix.
// Until the web app is built into this copy, each answers a plain Coming
// soon page instead of a broken one.
var screens = []struct{ prefix, name string }{
	{"/launchpad/", "Launchpad"},
	{"/embed/", "Embed"},
	{"/embed", "Embed"},
	{"/figure/", "Figure"},
	{"/pool/", "Pool"},
	{"/narratives", "Narratives"},
	{"/editions/", "Edition"},
	{"/editions", "Editions"},
	{"/collect", "How we collect"},
	{"/method", "Method"},
	{"/buyers", "Early buyers"},
	{"/guide", "How it works"},
	{"/you", "Your copy"},
	{"/operator", "Operator"},
}

func screenName(p string) (string, bool) {
	if p == "/" || p == "/index.html" {
		return "This week", true
	}
	for _, s := range screens {
		if strings.HasSuffix(s.prefix, "/") {
			if strings.HasPrefix(p, s.prefix) && len(p) > len(s.prefix) {
				return s.name, true
			}
		} else if p == s.prefix {
			return s.name, true
		}
	}
	return "", false
}

const soonPage = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s · Half-Life</title>
<style>body{font:16px/1.5 system-ui,sans-serif;max-width:36rem;margin:4rem auto;padding:0 1rem;color:#1d1d1b;background:#fbfaf7}h1{font-size:1.5rem;margin:0 0 .5rem}p{margin:.5rem 0}a{color:inherit}small{color:#6b6862}</style>
</head><body><main>
<p><small>Half-Life</small></p>
<h1>%s</h1>
<p>%s</p>
<p><a href="/">This week</a> · <a href="/api/meta">The data so far</a></p>
<p><small>Data by CoinGecko API.</small></p>
</main></body></html>
`

// soon writes the Coming soon page for a screen, or a plain not-found page.
func soon(w http.ResponseWriter, p string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'")
	w.Header().Set("Cache-Control", "no-store")
	name, ok := screenName(p)
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		writeSoon(w, "No such page", "There is no page at this address.")
		return
	}
	writeSoon(w, name, "Coming soon. This page is not built into this copy yet.")
}

func writeSoon(w http.ResponseWriter, title, line string) {
	t := html.EscapeString(title)
	_, _ = fmt.Fprintf(w, soonPage, t, t, html.EscapeString(line))
}
