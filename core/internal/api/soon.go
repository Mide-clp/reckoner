package api

import (
	"fmt"
	"html"
	"net/http"

	"github.com/mide-clp/half-life/core/internal/app"
)

// The web app is built into the image. When a copy runs without it (a core
// started on its own), every address answers a plain page instead of a
// broken one: the home address says the pages are missing, any other is a
// 404. The API still answers under /api/.
const plainPage = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s · %s</title>
<style>body{font:16px/1.5 system-ui,sans-serif;max-width:36rem;margin:4rem auto;padding:0 1rem;color:#1d1d1b;background:#fbfaf7}h1{font-size:1.5rem;margin:0 0 .5rem}p{margin:.5rem 0}a{color:inherit}small{color:#6b6862}</style>
</head><body><main>
<p><small>%s</small></p>
<h1>%s</h1>
<p>%s</p>
<p><small>Data provided by CoinGecko. On-chain data provided by GeckoTerminal.</small></p>
</main></body></html>
`

// soon writes the page for an address when the web app is not built in.
func soon(w http.ResponseWriter, p string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'")
	w.Header().Set("Cache-Control", "no-store")
	if p == "/" || p == "/index.html" {
		writePlain(w, "Pages not built", "This copy runs without its web pages. Build the image to see them.")
		return
	}
	w.WriteHeader(http.StatusNotFound)
	writePlain(w, "No such page", "There is no page at this address.")
}

func writePlain(w http.ResponseWriter, title, line string) {
	t, n := html.EscapeString(title), html.EscapeString(app.Name)
	_, _ = fmt.Fprintf(w, plainPage, t, n, n, t, html.EscapeString(line))
}
