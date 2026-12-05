package api

import (
	"html"
	"net/http"
	"strings"

	"github.com/mide-clp/half-life/core/internal/app"
)

// Setup is all a copy serves until it has its CoinGecko key: one plain page
// naming the keys, /healthz, and a short refusal under /api/. The app has
// no sample data; it starts by itself once the key is there.
func Setup() http.Handler {
	n := html.EscapeString(app.Name)
	page := `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Set up ` + n + `</title>
<style>body{font:16px/1.55 system-ui,sans-serif;max-width:38rem;margin:4rem auto;padding:0 1rem;color:#1d1d1b;background:#fbfaf7}h1{font-size:1.6rem;margin:0 0 .75rem}h2{font-size:1rem;margin:1.5rem 0 .25rem}p{margin:.5rem 0}code{font:14px ui-monospace,monospace;background:#efece5;padding:1px 4px;border-radius:3px}small{color:#6b6862}</style>
</head><body><main>
<h1>` + n + ` needs a key to start</h1>
<p>Add the key below and ` + n + ` starts on its own within a minute. There is nothing else to run.</p>
<h2>CoinGecko API key (needed)</h2>
<p>A CoinGecko Pro API key, Analyst plan or above. Put it in the file <code>data/keys/coingecko_api_key</code>, or set <code>COINGECKO_API_KEY</code> in <code>.env</code>.</p>
<h2>Solana RPC address (optional)</h2>
<p>Put it in <code>data/keys/solana_rpc_url</code>, or set <code>SOLANA_RPC_URL</code>. Without one, the public Solana address is used.</p>
<p><small>Data by CoinGecko API.</small></p>
</main></body></html>
`
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/healthz":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte("ok\n"))
		case strings.HasPrefix(r.URL.Path, "/api/"):
			writeErr(w, http.StatusServiceUnavailable, app.Name+" is not set up yet.")
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'")
			w.Header().Set("Cache-Control", "no-store")
			if r.URL.Path != "/" {
				w.WriteHeader(http.StatusNotFound)
			}
			_, _ = w.Write([]byte(page))
		}
	})
}
