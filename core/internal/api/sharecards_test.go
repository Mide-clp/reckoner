package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/mide-clp/half-life/core/internal/testdb"
)

// A narrative with two days of prices gets a card without a line; its share link carries the
// preview tags and the sentence; one named today gets none yet.
func TestNarrativeShareCard(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	for _, q := range []string{
		`insert into narrative_calls (id, category_id, name, day, made_at, stage, current, measures) values (1, 'ai', 'AI', '2026-12-05', now(), 'emerging', 'emerging', '{}'),
			(2, 'zk', 'ZK', '2026-12-06', now(), 'emerging', 'emerging', '{}')`,
		`insert into narrative_call_members (call_id, rank, coin_id) values (1, 1, 'a'), (1, 2, 'b'), (2, 1, 'a')`,
		`insert into coin_days (coin_id, day, price_usd, source) values ('bitcoin', '2026-12-05', 100, 't'), ('bitcoin', '2026-12-06', 100, 't'),
			('a', '2026-12-05', 1, 't'), ('a', '2026-12-06', 0.9, 't'), ('b', '2026-12-05', 2, 't'), ('b', '2026-12-06', 1.8, 't')`,
	} {
		if _, err := db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	s := &Server{DB: db}
	c, _, err := s.narrativeCard(ctx, 1)
	if err != nil || c.Headline != "Since it was named, its coins are down 10% against Bitcoin." || c.Kicker != "AI, named on 5 December 2026" || c.Chart != nil { // two points: the figure stands alone, with no line
		t.Fatalf("%+v %v", c, err)
	}
	if _, _, err := s.narrativeCard(ctx, 2); err != errNoCard {
		t.Errorf("a narrative with one day of prices has a card: %v", err)
	}
	req := httptest.NewRequest("GET", "/api/cards/narrative/1.png?size=wide", nil)
	req.SetPathValue("kind", "narrative")
	req.SetPathValue("id", "1.png")
	rec := httptest.NewRecorder()
	s.cardPNG(rec, req)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" || rec.Body.Len() < 1000 {
		t.Errorf("png %d %s %d", rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
	}
	if out := os.Getenv("CARD_OUT"); out != "" { // to look at the card: CARD_OUT=/tmp/card.png
		_ = os.WriteFile(out, rec.Body.Bytes(), 0o644)
	}
	req = httptest.NewRequest("GET", "/s/narrative/1", nil)
	req.SetPathValue("kind", "narrative")
	req.SetPathValue("id", "1")
	rec = httptest.NewRecorder()
	s.sharePage(rec, req)
	b := rec.Body.String()
	if !strings.Contains(b, `og:image`) || !strings.Contains(b, "/api/cards/narrative/1.png?size=wide") || !strings.Contains(b, "url=/narratives/1") {
		t.Errorf("share page:\n%s", b)
	}
	// a reader's note: drawn on the picture and named in its description; one the card can't take is
	// refused on the picture and left off the link
	note := func(path, kind, id string, h func(http.ResponseWriter, *http.Request)) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		req.SetPathValue("kind", kind)
		req.SetPathValue("id", id)
		rec := httptest.NewRecorder()
		h(rec, req)
		return rec
	}
	if rec := note("/api/cards/narrative/1.png?note=Called+it+early", "narrative", "1.png", s.cardPNG); rec.Code != 200 || rec.Body.Len() < 1000 {
		t.Errorf("note png %d", rec.Code)
	}
	if b := note("/s/narrative/1?note=Called+it+early", "narrative", "1", s.sharePage).Body.String(); !strings.Contains(b, "note=Called+it+early") || !strings.Contains(b, "added: \u201cCalled it early\u201d") {
		t.Errorf("share page with a note:\n%s", b)
	}
	if b := note("/s/narrative/1?note=see+pump.fun", "narrative", "1", s.sharePage).Body.String(); strings.Contains(b, "note=") || strings.Contains(b, "pump.fun") {
		t.Errorf("a link in the note reached the share page:\n%s", b)
	}
	for q, want := range map[string]string{
		strings.Repeat("a", 121):                      "up to 120 characters. This one has 121.",
		"see pump.fun":                                "link",
		"So11111111111111111111111111111111111111112": "address",
	} {
		rec := note("/api/cards/note?note="+url.QueryEscape(q), "", "", s.checkNote)
		if rec.Code != 422 || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%q: %d %s", q, rec.Code, rec.Body.String())
		}
	}
	if rec := note("/api/cards/note?note=Called+it", "", "", s.checkNote); rec.Code != 200 {
		t.Errorf("a plain note: %d", rec.Code)
	}
}
