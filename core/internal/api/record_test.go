package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mide-clp/reckoner/core/internal/dayedition"
	"github.com/mide-clp/reckoner/core/internal/testdb"
)

// The app reads a sealed edition's transaction for the browser. A failed
// read answers 502 and is not kept; a good one is kept and not read again.
func TestEditionRecordRelay(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	if _, err := db.Exec(ctx, `insert into day_records (kind, day, sha256, file, items, made_at, memo_status, memo_signature)
		values ($1, '2026-12-07', 'ab', 'edition-2026-12-07.json', 1, now(), 'confirmed', 'SIG1'),
		       ($1, '2026-12-06', 'cd', 'edition-2026-12-06.json', 1, now(), 'unsigned', null)`, dayedition.Name); err != nil {
		t.Fatal(err)
	}
	calls, fail := 0, true
	s := &Server{DB: db, Hooks: Hooks{Tx: func(_ context.Context, sig string) (json.RawMessage, error) {
		calls++
		if sig != "SIG1" {
			t.Errorf("asked for %q", sig)
		}
		if fail {
			return nil, errors.New("rpc getTransaction: 403")
		}
		return json.RawMessage(`{"blockTime":1}`), nil
	}}}
	get := func(day string) (int, string) {
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/editions/"+day+"/record", nil))
		return w.Code, w.Body.String()
	}
	if c, b := get("2026-12-07"); c != http.StatusBadGateway || strings.Contains(b, "403") {
		t.Fatalf("a failed read: %d %s", c, b)
	}
	fail = false
	for range 2 {
		if c, b := get("2026-12-07"); c != 200 || !strings.Contains(b, `"result":{"blockTime":1}`) {
			t.Fatalf("a good read: %d %s", c, b)
		}
	}
	if calls != 2 {
		t.Errorf("Solana was read %d times, want 2 (one failed, one kept)", calls)
	}
	if c, _ := get("2026-12-06"); c != http.StatusNotFound {
		t.Errorf("an edition with no record: %d", c)
	}
}
