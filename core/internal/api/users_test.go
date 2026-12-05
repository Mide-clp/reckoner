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
	"github.com/mide-clp/half-life/core/internal/cg"
	"github.com/mide-clp/half-life/core/internal/collect"
	"github.com/mide-clp/half-life/core/internal/model"
	"github.com/mide-clp/half-life/core/internal/publish"
	"github.com/mide-clp/half-life/core/internal/testdb"
	"github.com/mide-clp/half-life/core/internal/testdb/synthset"
)

// TestWalletSignInPrivacyAndDelete: buyers are public only as aggregates;
// a wallet signs in, sees its own row, chooses to show it, then deletes
// its data.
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

	// public buyers: bands, no addresses
	code, out, raw := do("GET", "/api/buyers", nil)
	if code != 200 || len(out["bands"].([]any)) != 3 {
		t.Fatalf("buyers: %d %.300s", code, raw)
	}
	if strings.Contains(raw, me) || strings.Contains(raw, r0.Buyers[1].Wallet) {
		t.Fatal("a wallet address is public without its owner's choice")
	}

	// signed out: nothing private
	if _, out, _ := do("GET", "/api/me", nil); out["signed_in"] != false {
		t.Errorf("me signed out = %v", out)
	}
	if code, _, _ := do("PUT", "/api/me/buyer-public", map[string]bool{"public": true}); code != 401 {
		t.Errorf("a change without sign-in: %d", code)
	}

	if code, _, _ := do("GET", "/api/me/bags", nil); code != 401 {
		t.Errorf("bags without sign-in: %d", code)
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

	_, out, _ = do("GET", "/api/me", nil)
	if out["signed_in"] != true || out["wallet"] != me || out["buyer"] == nil {
		t.Fatalf("me = %v", out)
	}
	// choose to show it: now it is public, under its address
	if code, _, _ := do("PUT", "/api/me/buyer-public", map[string]bool{"public": true}); code != 200 {
		t.Fatal("buyer-public")
	}
	if _, _, raw := do("GET", "/api/buyers", nil); !strings.Contains(raw, me) {
		t.Error("an opted-in wallet is not listed")
	}
	if _, out, _ := do("PUT", "/api/me/follows", map[string][]string{"launchpads": {"pump-fun", "no-such-pad"}}); len(out["follows"].([]any)) != 1 {
		t.Errorf("follows = %v", out["follows"])
	}
	// a cross-site change is refused
	req, _ := http.NewRequest("PUT", hs.URL+"/api/me/buyer-public", strings.NewReader(`{"public":false}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")
	if resp, err := c.Do(req); err == nil {
		resp.Body.Close()
		if resp.StatusCode != 403 {
			t.Errorf("cross-site change: %d", resp.StatusCode)
		}
	}

	// My bags with no balances reader: a short neutral refusal
	if code, out, _ := do("GET", "/api/me/bags", nil); code != 503 || out["error"] != "Try again later." {
		t.Errorf("bags with no reader: %d %v", code, out)
	}
	// with a balances hook, a sampled launch is placed on its table and
	// the hook is asked for this wallet only
	var asked []string
	var mint string
	_ = db.QueryRow(ctx, `select base_mint from launches order by born_at limit 1`).Scan(&mint)
	srv.Hooks.Bags = func(_ context.Context, w, _ string) ([]cg.Holding, time.Time, error) {
		asked = append(asked, w)
		v := 3.0
		return []cg.Holding{{Mint: mint, Symbol: "IN", ValueUSD: &v}, {Mint: "NotSampled111", Symbol: "OUT"}}, time.Now(), nil
	}
	code, out, raw = do("GET", "/api/me/bags", nil)
	if code != 200 || len(out["in_sample"].([]any)) != 1 || len(out["not_in_sample"].([]any)) != 1 {
		t.Fatalf("bags: %d %.400s", code, raw)
	}
	if row := out["in_sample"].([]any)[0].(map[string]any); row["age"] == "" || row["cohort_week"] == "" {
		t.Errorf("bag row = %v", row)
	}
	if len(asked) != 1 || asked[0] != me {
		t.Errorf("balances asked for %v", asked)
	}
	srv.Hooks.Bags = func(context.Context, string, string) ([]cg.Holding, time.Time, error) {
		return nil, time.Time{}, collect.ErrAllowance
	}
	if code, out, _ := do("GET", "/api/me/bags", nil); code != 429 || out["error"] != "Daily limit reached, resets at 00:00 UTC." {
		t.Errorf("over the allowance: %d %v", code, out)
	}

	// delete my data
	if code, _, raw := do("DELETE", "/api/me", nil); code != 200 {
		t.Fatalf("delete: %d %s", code, raw)
	}
	var left, dnc int
	_ = db.QueryRow(ctx, `select (select count(*) from early_buys where wallet = $1) + (select count(*) from wallet_prefs where wallet = $1)
		+ (select count(*) from follows where wallet = $1) + (select count(*) from wallet_sessions where wallet = $1)`, me).Scan(&left)
	_ = db.QueryRow(ctx, `select count(*) from do_not_collect where wallet = $1`, me).Scan(&dnc)
	if left != 0 || dnc != 1 {
		t.Errorf("after delete: %d rows left, do-not-collect %d", left, dnc)
	}
	if _, out, _ := do("GET", "/api/me", nil); out["signed_in"] != false {
		t.Error("still signed in after delete")
	}
	if _, _, raw := do("GET", "/api/buyers", nil); strings.Contains(raw, me) {
		t.Error("a deleted wallet is still listed")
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
