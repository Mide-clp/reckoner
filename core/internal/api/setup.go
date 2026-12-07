package api

import (
	"html"
	"net/http"
	"strings"

	"github.com/mide-clp/half-life/core/internal/app"
)

// Setup states: no key yet; a key was
// found and is being tried; the key was not accepted.
const (
	SetupMissing  = "missing"
	SetupChecking = "checking"
	SetupRefused  = "refused"
)

// Setup is all a copy serves until its CoinGecko key works: one page on
// every address, /healthz, and a short refusal under /api/. The page never
// shows, asks for or stores a key. state says which of the three to show.
func Setup(state func() string) http.Handler {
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
			_, _ = w.Write([]byte(setupPage(state())))
		}
	})
}

func setupPage(state string) string {
	n := html.EscapeString(app.Name)
	steps := `<ol class="do">
<li><b>Get a CoinGecko API key</b><p>From <a href="https://www.coingecko.com/en/api">CoinGecko's API page</a>. ` + n + ` needs a key that includes onchain data.</p></li>
<li><b>Add it to ` + n + `'s settings file</b><p>Open the file named <code>.env</code> in the folder you installed ` + n + ` in, and put your key after the equals sign on this line:</p><pre>COINGECKO_API_KEY=</pre></li>
<li><b>Restart ` + n + `</b><p>In that folder, run:</p><pre>docker compose up -d</pre><p>This page changes by itself once the key works.</p></li></ol>
<p class="safe"><b>Your key stays in that file.</b> ` + n + ` never asks for it on a page. Never paste it into a chat, an issue or a screenshot.</p>`
	next := `<h2>What happens next</h2><ul class="next">
<li><b>Right away</b> ` + n + ` starts saving six token lists from CoinGecko and GeckoTerminal every 15 minutes, and checking new tokens on every Solana launchpad it finds.</li>
<li><b>One day later</b> First results on Lists: what happened to each list's tokens a day after they appeared.</li>
<li><b>The first daily check</b> Narratives: the first groups of coins beating Bitcoin, if any are.</li>
<li><b>Tomorrow, at 00:20 UTC</b> The first daily edition, sealed on Solana.</li></ul>`
	var body string
	switch state {
	case SetupChecking:
		body = `<h1>Trying your key. <span>This takes a few seconds.</span></h1>
<p class="st" role="status"><b>A key was found in the settings file.</b> ` + n + ` is checking that it works.</p>` + next
	case SetupRefused:
		body = `<h1>That key did not work. <span>Nothing has started yet.</span></h1>
<p class="st bad" role="alert"><b>✕ Not accepted.</b> Check that the whole key was copied, with no space before or after it, and that it includes onchain data. Then restart ` + n + `.</p>` + steps
	default:
		body = `<h1>` + n + ` needs a CoinGecko API key to start. <span>Three steps, about five minutes.</span></h1>
<p class="lead">` + n + ` counts what happened next to tokens that were listed, launched or named. It reads all of it from CoinGecko, so it begins with your key. Every number it shows is its own, from the moment it starts.</p>` + steps + next
	}
	refresh := ""
	if state != SetupRefused {
		refresh = `<meta http-equiv="refresh" content="20">`
	}
	return `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">` + refresh + `
<title>Set up ` + n + `</title>
<style>
body{font:16px/1.55 system-ui,sans-serif;max-width:40rem;margin:0 auto;padding:0 1.25rem 4rem;color:#1d1d1b;background:#fbfaf7}
@media (prefers-color-scheme:dark){body{color:#ecebe6;background:#141413}code,pre{background:#262624!important}.st{background:#1f1f1d!important}a{color:inherit}}
header{padding:1.25rem 0 2.5rem;font-weight:600}
.lab{font-size:.8rem;letter-spacing:.06em;text-transform:uppercase;color:#a0461f}
h1{font:600 1.9rem/1.25 Georgia,serif;margin:.35rem 0 1rem}h1 span{color:#6b6862}h2{font:600 1.15rem/1.4 Georgia,serif;margin:2.25rem 0 .5rem}
p{margin:.5rem 0}.lead{color:#4a4844}ol.do{padding-left:1.25rem}ol.do li{margin:0 0 1rem}ol.do b{display:block}
code,pre{font:14px ui-monospace,monospace;background:#efece5;border-radius:4px}code{padding:1px 4px}pre{padding:.5rem .75rem;margin:.4rem 0}
.safe{border-left:3px solid #a0461f;padding:.25rem 0 .25rem .75rem;color:#4a4844}.st{background:#f1efe9;border-radius:8px;padding:.75rem 1rem}.st.bad b{color:#a3241b}
ul.next{list-style:none;padding:0}ul.next li{padding:.4rem 0;border-top:1px solid #e3e0d8}ul.next b{display:block}
small{color:#6b6862}
</style>
</head><body><header>` + n + `</header><main><span class="lab">Setup</span>
` + body + `
<p><small>Data provided by CoinGecko. On-chain data provided by GeckoTerminal.</small></p>
</main></body></html>
`
}
