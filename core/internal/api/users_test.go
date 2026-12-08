package api_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/half-life/core/internal/api"
	"github.com/mide-clp/half-life/core/internal/model"
	"github.com/mide-clp/half-life/core/internal/publish"
	"github.com/mide-clp/half-life/core/internal/testdb"
	"github.com/mide-clp/half-life/core/internal/testdb/synthset"
)

// TestWalletSignInPrivacyAndDelete: a wallet signs in, sees that it is
// signed in, then deletes its data.
func TestWalletSignInPrivacyAndDelete(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	set, err := synthset.Find()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := synthset.Ensure(ctx, db, set); err != nil {
		t.Fatal(err)
	}
	// the reader's own wallet, made in memory, made a qualifying buyer by
	// taking over an existing qualifying wallet's early buys
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	var pk wallet.PublicKey
	copy(pk[:], pub)
	me := pk.String()
	d, _ := model.Load(ctx, db, set.Manifest.AsOf)
	r0 := publish.Compute(d, set.Manifest.Kind)
	if len(r0.Buyers) < 10 {
		t.Fatalf("the synthetic set has %d qualifying wallets", len(r0.Buyers))
	}
	other := r0.Buyers[0].Wallet
	if _, err := db.Exec(ctx, `update early_buys set wallet = $1 where wallet = $2`, me, other); err != nil {
		t.Fatal(err)
	}
	d, _ = model.Load(ctx, db, set.Manifest.AsOf)
	mc, _ := model.LoadContext(ctx, db, set.Manifest.AsOf)
	res := publish.Compute(d, set.Manifest.Kind)
	srv := api.New(db, api.Settings{}, api.Hooks{})
	srv.SetResult(res, mc)
	hs := httptest.NewServer(srv.Handler())
	defer hs.Close()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Transport: &http.Transport{}, Jar: jar}
	host := strings.TrimPrefix(hs.URL, "http://")

	do := func(method, path string, body any) (int, map[string]any, string) {
		var rd io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, hs.URL+path, rd)
		if body != nil || method != http.MethodGet {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		var out map[string]any
		_ = json.Unmarshal(raw, &out)
		return resp.StatusCode, out, string(raw)
	}

	// signed out: nothing private
	if _, out, _ := do("GET", "/api/me", nil); out["signed_in"] != false {
		t.Errorf("me signed out = %v", out)
	}
	// sign in
	_, ch, _ := do("GET", "/api/auth/nonce?address="+me, nil)
	msg := ch["message"].(string)
	if !strings.Contains(msg, host) || !strings.Contains(msg, "not a transaction") {
		t.Errorf("message: %q", msg)
	}
	sig := ed25519.Sign(priv, []byte(msg))
	// a signature by another key is refused
	_, other2, _ := ed25519.GenerateKey(rand.Reader)
	if code, _, _ := do("POST", "/api/auth/verify", map[string]string{"address": me, "message": msg, "signature": wallet.Base58Encode(ed25519.Sign(other2, []byte(msg)))}); code != 401 {
		t.Errorf("a wrong signature: %d", code)
	}
	if code, _, raw := do("POST", "/api/auth/verify", map[string]string{"address": me, "message": msg, "signature": wallet.Base58Encode(sig)}); code != 200 {
		t.Fatalf("verify: %d %s", code, raw)
	}
	// the nonce is single use
	if code, _, _ := do("POST", "/api/auth/verify", map[string]string{"address": me, "message": msg, "signature": wallet.Base58Encode(sig)}); code != 401 {
		t.Errorf("a replayed sign-in: %d", code)
	}
	// only the cookie's hash is stored
	var stored []byte
	var sessions int
	_ = db.QueryRow(ctx, `select count(*) from wallet_sessions where wallet = $1`, me).Scan(&sessions)
	_ = db.QueryRow(ctx, `select token_hash from wallet_sessions where wallet = $1 limit 1`, me).Scan(&stored)
	u, _ := http.NewRequest("GET", hs.URL, nil)
	for _, ck := range jar.Cookies(u.URL) {
		if ck.Name == "hl_session" && bytes.Contains(stored, []byte(ck.Value)) {
			t.Error("the raw cookie value is stored")
		}
	}
	if sessions < 1 || len(stored) != 32 {
		t.Errorf("sessions = %d, hash bytes = %d", sessions, len(stored))
	}

	_, out, _ := do("GET", "/api/me", nil)
	if out["signed_in"] != true || out["wallet"] != me {
		t.Fatalf("me = %v", out)
	}
	// a sign-in opens none of the operator's routes: they answer 404 to
	// anyone without the token
	if _, ok := out["admin"]; ok {
		t.Errorf("a reader's own answer carries an operator mark: %v", out)
	}
	for _, p := range [][2]string{{"POST", "/api/collect/resume"}, {"POST", "/api/collect/pause"}, {"GET", "/api/ops"}, {"GET", "/api/pipeline"}} {
		if code, _, _ := do(p[0], p[1], map[string]string{}); code != 404 {
			t.Errorf("%s %s for a signed-in reader: %d, want 404", p[0], p[1], code)
		}
	}
	// account routes that nothing uses answer 404 or 405
	if code, _, _ := do("GET", "/api/me/bags", nil); code != 404 && code != 405 {
		t.Errorf("bags: %d", code)
	}
	// a cross-site change is refused
	req, _ := http.NewRequest("DELETE", hs.URL+"/api/me", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")
	if resp, err := c.Do(req); err == nil {
		resp.Body.Close()
		if resp.StatusCode != 403 {
			t.Errorf("cross-site change: %d", resp.StatusCode)
		}
	}

	// following: a launchpad that exists is kept, shown to the reader only,
	// and something that does not exist is not
	var padID string
	_ = db.QueryRow(ctx, `select id from launchpads order by id limit 1`).Scan(&padID)
	if code, o, raw := do("PUT", "/api/me/following/launchpad/"+padID, map[string]string{}); code != 200 || o["following"] != true {
		t.Fatalf("follow a launchpad: %d %s", code, raw)
	}
	if code, _, _ := do("PUT", "/api/me/following/wallet/not-an-address", map[string]string{}); code != 404 {
		t.Errorf("follow a wallet that is not an address: %d, want 404", code)
	}
	if _, o, raw := do("GET", "/api/me", nil); !strings.Contains(raw, padID) || o["following"] == nil {
		t.Errorf("me does not list what is followed: %s", raw)
	}
	if code, o, raw := do("GET", "/api/me/since", nil); code != 200 || o["first_visit"] != true {
		t.Errorf("since, on a first visit: %d %s", code, raw)
	}
	if code, o, raw := do("GET", "/api/me/editions", nil); code != 200 || o["follows"] != true {
		t.Errorf("my editions: %d %s", code, raw)
	}
	if code, _, raw := do("GET", "/api/me/editions/2026-12-05", nil); code != 200 || !strings.Contains(raw, "mine") {
		t.Errorf("my edition: %d %s", code, raw)
	}
	if code, _, raw := do("GET", "/api/me/lists/trending_pools.csv", nil); code != 200 || !strings.HasPrefix(raw, "day,tokens_that_appeared") {
		t.Errorf("a list's history as CSV: %d %.80s", code, raw)
	}
	// a note on a share card: checked and saved only when signed in, refused with its reason
	if code, _, raw := do("POST", "/api/me/notes", map[string]string{"kind": "list", "id": "trending_pools", "note": "see pump.fun"}); code != 422 || !strings.Contains(raw, "link") {
		t.Errorf("a note with a link: %d %s", code, raw)
	}
	if code, _, raw := do("GET", "/api/me/notes/check?note=Fine", nil); code != 200 {
		t.Errorf("check a note: %d %s", code, raw)
	}
	if _, err := db.Exec(ctx, `insert into card_notes (id, wallet, kind, target, note, created_at) values ('n1', $1, 'list', 'trending_pools', 'Mine', now())`, me); err != nil {
		t.Fatal(err)
	}
	var kept int
	_ = db.QueryRow(ctx, `select count(*) from following where wallet = $1`, me).Scan(&kept)
	if kept != 1 {
		t.Errorf("following rows = %d, want 1", kept)
	}

	// delete my data
	if code, _, raw := do("DELETE", "/api/me", nil); code != 200 {
		t.Fatalf("delete: %d %s", code, raw)
	}
	var left, dnc int
	_ = db.QueryRow(ctx, `select (select count(*) from early_buys where wallet = $1) + (select count(*) from wallet_prefs where wallet = $1)
		+ (select count(*) from follows where wallet = $1) + (select count(*) from wallet_sessions where wallet = $1)
		+ (select count(*) from following where wallet = $1) + (select count(*) from reader_visits where wallet = $1)
		+ (select count(*) from card_notes where wallet = $1)`, me).Scan(&left)
	_ = db.QueryRow(ctx, `select count(*) from do_not_collect where wallet = $1`, me).Scan(&dnc)
	if left != 0 || dnc != 1 {
		t.Errorf("after delete: %d rows left, do-not-collect %d", left, dnc)
	}
	if _, out, _ := do("GET", "/api/me", nil); out["signed_in"] != false {
		t.Error("still signed in after delete")
	}
}

func TestFairUseLimitsOneVisitorOnly(t *testing.T) {
	l := api.NewLimiter(true)
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	api.SetLimiterClock(l, func() time.Time { return now })
	req := func(ip string) *http.Request {
		r := httptest.NewRequest("GET", "/api/meta", nil)
		r.Header.Set("X-Forwarded-For", "203.0.113.9, "+ip)
		return r
	}
	burst := int(api.Rates["read"].Burst)
	for i := 0; i < burst; i++ {
		if ok, _ := l.Take(req("198.51.100.1"), "read"); !ok {
			t.Fatalf("request %d of the burst refused", i)
		}
	}
	ok, wait := l.Take(req("198.51.100.1"), "read")
	if ok || wait <= 0 {
		t.Errorf("over the burst: ok=%v wait=%v", ok, wait)
	}
	if ok, _ := l.Take(req("198.51.100.2"), "read"); !ok {
		t.Error("another visitor was limited")
	}
	now = now.Add(time.Second)
	if ok, _ := l.Take(req("198.51.100.1"), "read"); !ok {
		t.Error("the bucket does not refill")
	}
}
