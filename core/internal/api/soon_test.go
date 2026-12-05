package api

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// Without the web app, the home address says the pages are missing, any
// other address is a 404, and nothing is a broken page or a script.
func TestNoWebBuild(t *testing.T) {
	h := spa(t.TempDir())
	for _, c := range []struct {
		path, want string
		code       int
	}{
		{"/", "Pages not built", 200},
		{"/launchpad/pump-fun", "No such page", 404},
		{"/operator", "No such page", 404},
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
