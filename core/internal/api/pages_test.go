package api

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// An address with a page gets the app with 200; any other gets the same app
// with 404, so the reader sees the not-found page at the address they typed.
func TestPagesStatus(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "200.html"), []byte("<html>app</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := spa(dir)
	for p, want := range map[string]int{
		"/": 200, "/launchpads": 200, "/narratives": 200, "/narratives/ai-agents-2026-12-05": 200, "/list/most-traded": 200,
		"/launchpad/pump-fun": 200, "/editions/1": 200, "/wallet/abc": 200, "/method": 200, "/guide": 200, "/following": 200,
		"/nothing": 404, "/list": 404, "/list/a/b": 404, "/launchpad": 404, "/you": 404,
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", p, nil))
		if w.Code != want {
			t.Errorf("%s: %d, want %d", p, w.Code, want)
		}
		if w.Body.String() != "<html>app</html>" {
			t.Errorf("%s: the app was not served", p)
		}
	}
	// there is no operator page, for anyone
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/admin", nil))
	if w.Code != 404 {
		t.Errorf("/admin: %d, want 404", w.Code)
	}
}
