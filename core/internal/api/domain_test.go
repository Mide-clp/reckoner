package api_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/half-life/core/internal/api"
	"github.com/mide-clp/half-life/core/internal/testdb"
)

// TestSignInDomain covers review finding 11: the message names
// HALFLIFE_DOMAIN, or this machine's own name; a Host header naming any
// other site gets no sign-in.
func TestSignInDomain(t *testing.T) {
	db := testdb.Open(t)
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	var pk wallet.PublicKey
	copy(pk[:], pub)
	addr := pk.String() // made in memory
	ask := func(domain, host string) (int, string) {
		srv := api.New(db, api.Settings{Mode: "replay", Kind: "synthetic", Domain: domain}, api.Hooks{})
		req := httptest.NewRequest(http.MethodGet, "/api/auth/nonce?address="+addr, nil)
		req.Host = host
		req.RemoteAddr = "127.0.0.1:5000"
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, req)
		var body map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		msg, _ := body["message"].(string)
		return w.Code, msg
	}
	if code, _ := ask("", "evil.example"); code != http.StatusServiceUnavailable {
		t.Errorf("a foreign Host with no domain set: %d, want 503", code)
	}
	if code, msg := ask("", "localhost:8802"); code != 200 || !strings.HasPrefix(msg, "localhost:8802 ") {
		t.Errorf("localhost: %d %q", code, msg)
	}
	if code, msg := ask("halflife.example", "evil.example"); code != 200 || !strings.HasPrefix(msg, "halflife.example ") {
		t.Errorf("with the domain set: %d %q", code, msg)
	}
}
