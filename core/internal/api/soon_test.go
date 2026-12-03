package api

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// Until the web app is built in, every screen's route is a plain Coming
// soon page, and an address that is no screen is a 404, never a broken page.
func TestComingSoon(t *testing.T) {
	h := spa(t.TempDir())
	for _, c := range []struct {
		path, want string
		code       int
	}{
		{"/", "This week", 200},
		{"/launchpad/pump-fun", "Launchpad", 200},
		{"/editions", "Editions", 200},
		{"/editions/3", "Edition", 200},
		{"/guide", "How it works", 200},
		{"/operator", "Operator", 200},
		{"/nowhere", "No such page", 404},
		{"/launchpad/", "No such page", 404},
		{"/guide<script>", "No such page", 404},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "http://x"+strings.ReplaceAll(c.path, "<", "%3C"), nil))
		body := rec.Body.String()
		if rec.Code != c.code || !strings.Contains(body, "<h1>"+c.want+"</h1>") {
			t.Errorf("%s: %d, want %d and %q", c.path, rec.Code, c.code, c.want)
		}
		if strings.Contains(body, "<script") || !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
			t.Errorf("%s: unsafe or not html", c.path)
		}
	}
}
