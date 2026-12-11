package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/mide-clp/reckoner/core/internal/reportcard"
	"github.com/mide-clp/reckoner/core/internal/testdb"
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
	if err != nil || c.Headline != "Since it was named, its coins are down 10% against Bitcoin." || c.Kicker != "AI, named on 5 December 2026" || c.Chart == nil || c.Chart.Span != 30 { // two points: a line on the 30-day scale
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
	// a reader's note: saved by a signed-in reader under an id; the link and the picture name the id; an
	// id for another card, or a note typed into the link, draws nothing
	if _, err := db.Exec(ctx, `insert into card_notes (id, wallet, kind, target, note, created_at) values ('abc123', 'reader', 'narrative', '1', 'Called it early', now())`); err != nil {
		t.Fatal(err)
	}
	get := func(path, kind, id string, h func(http.ResponseWriter, *http.Request)) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		req.SetPathValue("kind", kind)
		req.SetPathValue("id", id)
		rec := httptest.NewRecorder()
		h(rec, req)
		return rec
	}
	if rec := get("/api/cards/narrative/1.png?n=abc123", "narrative", "1.png", s.cardPNG); rec.Code != 200 || rec.Body.Len() < 1000 {
		t.Errorf("note png %d", rec.Code)
	}
	if b := get("/s/narrative/1?n=abc123", "narrative", "1", s.sharePage).Body.String(); !strings.Contains(b, "n=abc123") || !strings.Contains(b, "added: \u201cCalled it early\u201d") {
		t.Errorf("share page with a note:\n%s", b)
	}
	if b := get("/s/narrative/2?n=abc123&note=see+pump.fun", "narrative", "1", s.sharePage).Body.String(); strings.Contains(b, "pump.fun") {
		t.Errorf("a note typed into the link reached the share page:\n%s", b)
	}
	if s.savedNote(ctx, "abc123", "edition", "2026-12-06") != "" {
		t.Error("a note shows on another card")
	}
	for q, want := range map[string]string{
		strings.Repeat("a", 121):                      "up to 120 characters. This one has 121.",
		"see pump.fun":                                "link",
		"So11111111111111111111111111111111111111112": "address",
	} {
		if _, bad := noteSay(q); !strings.Contains(bad, want) {
			t.Errorf("%q: %q", q, bad)
		}
	}
	if n, bad := noteSay("  Called\n it "); n != "Called it" || bad != "" {
		t.Errorf("a plain note: %q %q", n, bad)
	}
}

// The share said to be counted as total losses is the share of the tokens
// with a day-later price whose market was no longer there: here 40 of 100
// counted, 60 still trading -> 40%. The gone share is another count.
func TestMadeSaySaysTheShareCountedAsLost(t *testing.T) {
	h := reportcard.Horizon{N: 100, Trading: 60, MedianTrading: -0.08, Typical: 0.2, Up: 20, Down: 40}
	got := madeSay(h, true)
	want := " That counts the 40% whose market vanished as total losses. Of those still trading, the typical token was down 8.0%."
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// a list of coins has no market that can vanish
	if got := madeSay(reportcard.Horizon{N: 50, Trading: 50, Typical: 0.04, Up: 20}, false); got != " The typical move was 4.0%, up or down: 40% went up." {
		t.Errorf("coins: got %q", got)
	}
}
