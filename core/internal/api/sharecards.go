package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/mide-clp/longtail-platform/go/sharecard"
	"github.com/mide-clp/longtail-platform/go/sharecard/themes/reckoner"
	"github.com/mide-clp/reckoner/core/internal/app"
	"github.com/mide-clp/reckoner/core/internal/reportcard"
)

// Share cards: one number as a picture, for a list row or a named narrative.
// Fixed text gets the same numbers that the pages show. A card exists only
// when its number exists: a list with a day-later average from enough tokens,
// or a narrative with a line since it was named.

// listNames are the lists' names as the pages print them (web/src/lib/copy/lists.ts).
var listNames = map[string]string{
	"trending_pools": "Trending on Solana", "trending_search_pools": "Most searched", "search_trending": "Trending on CoinGecko",
	"gainers": "Biggest gainers", "losers": "Biggest losers", "new_pools": "Newly launched",
}

var errNoCard = errors.New("no card yet")

var cards struct {
	once sync.Once
	r    *sharecard.Renderer
	err  error
}

// renderer is the theme drawn with the app's mark under its current name.
func (s *Server) renderer() (*sharecard.Renderer, error) {
	cards.once.Do(func() {
		t := reckoner.Theme()
		t.Name = app.Name
		cards.r, cards.err = sharecard.New(t, sharecard.Options{})
	})
	return cards.r, cards.err
}

const cardPromise = "What happened next, on Solana."

// pctSay is a change in words: "12%", "8.1%", "0.42%".
func pctSay(v float64) string {
	a := math.Abs(v) * 100
	switch {
	case math.Round(a*10)/10 >= 10:
		return fmt.Sprintf("%.0f%%", a)
	case math.Round(a*100)/100 >= 1:
		return fmt.Sprintf("%.1f%%", a)
	}
	return fmt.Sprintf("%.2f%%", a)
}

func trendSay(v float64) (string, string) {
	if v < 0 {
		return "down " + pctSay(v), "down"
	}
	return "up " + pctSay(v), "up"
}

func sizeSay(v float64) string {
	if v < 0 {
		return pctSay(v) + " down"
	}
	return pctSay(v) + " up"
}

func longDay(t time.Time) string { return fmt.Sprintf("%d %s %d", t.Day(), t.Month(), t.Year()) }

// period is "4 to 13 December 2026", or with both months when they differ.
func period(a, b time.Time) string {
	if a.Year() == b.Year() && a.Month() == b.Month() {
		if a.Day() == b.Day() {
			return longDay(a)
		}
		return fmt.Sprintf("%d to %s", a.Day(), longDay(b))
	}
	return fmt.Sprintf("%d %s to %s", a.Day(), a.Month(), longDay(b))
}

func (s *Server) chip() string { return "" }

// listCard is a list's day-later average against its random tokens.
func (s *Server) listCard(ctx context.Context, id string) (sharecard.Card, error) {
	name, ok := listNames[id]
	if !ok {
		return sharecard.Card{}, errNoCard
	}
	out, cmps, from, err := s.reportCard(ctx)
	if err != nil {
		return sharecard.Card{}, err
	}
	c, ok := cmps[id]
	h := c.List.At["24h"]
	// a list whose range is too wide to read is said by its middle token on
	// its page; it has no average to put on a card
	if !ok || from == nil || h.TooFew || h.N < reportcard.MinTokens || !c.List.HasRange || c.List.Wide() {
		return sharecard.Card{}, errNoCard
	}
	// the last day with a day-later reading: the card's end, less a day
	last := time.Now().UTC()
	if to, ok := s.cardEnd(ctx); ok {
		last = to
	}
	last = last.AddDate(0, 0, -1)
	if last.Before(*from) {
		last = *from
	}
	say, trend := trendSay(h.Mean)
	clear := c.List.Lo24 > 0 || c.List.Hi24 < 0
	headline := fmt.Sprintf("A token bought when it hit this list was %s a day later, on average.", say)
	if !clear {
		headline, say, trend = "A token bought when it hit this list was about level a day later. Some days up, some days down.", "about level", ""
	}
	sub := fmt.Sprintf("From %s tokens. The true average is probably between %s and %s.", commas(h.N), sizeSay(c.List.Lo24), sizeSay(c.List.Hi24))
	made := madeSay(h, c.List.GoneOf > 0)
	sub += made
	rows := []sharecard.Range{{Label: name, Value: h.Mean, Lo: c.List.Lo24, Hi: c.List.Hi24}}
	// the random tokens stand beside the list only when most of the list
	// got one: otherwise they are like a part of the list, not all of it
	like := c.Matched.Tokens*5 >= c.List.Tokens*4
	if ch := c.Control.At["24h"]; like && id != "new_pools" && !ch.TooFew && ch.N >= reportcard.MinTokens && c.Control.HasRange {
		r, _ := trendSay(ch.Mean)
		// the random tokens are drawn below; they are said in words only when there is room
		if made == "" {
			sub += " Random tokens: " + r + "."
		}
		rows = append(rows, sharecard.Range{Label: "Random tokens", Value: ch.Mean, Lo: c.Control.Lo24, Hi: c.Control.Hi24, Hollow: true})
	}
	lo, hi := 0.0, 0.0
	for _, r := range rows {
		lo, hi = math.Min(lo, r.Lo), math.Max(hi, r.Hi)
	}
	pad := math.Max(0.05, (hi-lo)*0.15)
	return sharecard.Card{
		Layout: sharecard.Statement, Promise: cardPromise, Chip: s.chip(),
		Kicker:   fmt.Sprintf("%s, %s", name, period(from.UTC(), last)),
		Headline: headline, Emphasis: say, Trend: trend, Sub: sub,
		Chart:  &sharecard.Chart{Kind: sharecard.RangesChart, Min: lo - pad, Max: hi + pad, Zero: "no change", Rows: rows},
		Source: listSource(out),
		Alt:    headline + " " + sub,
	}, nil
}

// cardDays is the fewest days after the naming a narrative card's line is
// drawn across.
const cardDays = 30

// narrativeCard is a named narrative's coins against Bitcoin since the naming.
func (s *Server) narrativeCard(ctx context.Context, id int64) (sharecard.Card, string, error) {
	var name, stage string
	var day time.Time
	var signs, hit, coins int
	err := s.DB.QueryRow(ctx, `select c.name, c.current, c.day,
		(select count(*) from narrative_call_conditions k where k.call_id = c.id),
		(select count(*) from narrative_call_conditions k where k.call_id = c.id and exists (select 1 from narrative_checks x where x.call_id = k.call_id and x.key = k.key
			and x.day = (select max(day) from narrative_checks y where y.call_id = k.call_id and y.key = k.key) and x.read and not x.holds)),
		(select count(*) from narrative_call_members m where m.call_id = c.id)
		from narrative_calls c where c.id = $1`, id).Scan(&name, &stage, &day, &signs, &hit, &coins)
	if err != nil {
		return sharecard.Card{}, "", errNoCard
	}
	rows, err := s.DB.Query(ctx, `with b as (select day, price_usd::float8 p from coin_days where coin_id = 'bitcoin' and price_usd > 0)
		select avg((d.price_usd::float8 / d0.price_usd::float8) / (b.p / b0.p)) - 1
		from narrative_call_members m join narrative_calls c on c.id = m.call_id
		join coin_days d0 on d0.coin_id = m.coin_id and d0.day = c.day and d0.price_usd > 0
		join coin_days d on d.coin_id = m.coin_id and d.day >= c.day and d.price_usd > 0
		join b on b.day = d.day join b b0 on b0.day = c.day
		where c.id = $1 group by d.day order by d.day`, id)
	if err != nil {
		return sharecard.Card{}, "", err
	}
	var pts []float64
	for rows.Next() {
		var v float64
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return sharecard.Card{}, "", err
		}
		pts = append(pts, v)
	}
	rows.Close()
	if len(pts) < 2 {
		return sharecard.Card{}, "", errNoCard
	}
	now := pts[len(pts)-1]
	say, trend := trendSay(now)
	stageSay := map[string]string{"emerging": "It is emerging.", "building": "It is building.", "fading": "It is fading.", "ended": "It has ended."}[stage]
	headline := fmt.Sprintf("Since it was named, its coins are %s against Bitcoin.", say)
	sub := strings.TrimSpace(fmt.Sprintf("%d of %d warning signs hit. %s Counted on the %d coins it had that day.", hit, signs, stageSay, coins))
	// the line keeps a scale of at least 30 days after the naming, so its
	// first days are never stretched across the card
	chart := &sharecard.Chart{Kind: sharecard.LineChart, Points: pts, Span: cardDays, Start: fmt.Sprintf("Named %d %s", day.Day(), day.Month().String()[:3]), Ref: "Bitcoin"}
	return sharecard.Card{
		Layout: sharecard.Statement, Promise: cardPromise, Chip: s.chip(),
		Kicker:   fmt.Sprintf("%s, named on %s", name, longDay(day)),
		Headline: headline, Emphasis: say, Trend: trend, Sub: sub,
		Chart:  chart,
		Source: sharecard.CreditCoinGeckoPrice,
		Alt:    name + ". " + headline + " " + sub,
	}, name, nil
}

// editionCard is one day's edition as a picture: how the lists of the day
// before stood a day later, then the day's launches.
func (s *Server) editionCard(ctx context.Context, id string) (sharecard.Card, error) {
	day, err := time.Parse("2006-01-02", id)
	if err != nil {
		return sharecard.Card{}, errNoCard
	}
	e, err := s.scanDayEdition(s.DB.QueryRow(ctx, `select `+dayEditionCols+` from day_records where kind = 'edition' and day = $1`, day))
	if err != nil {
		return sharecard.Card{}, errNoCard
	}
	ed, err := s.readDay(e)
	if err != nil {
		return sharecard.Card{}, errNoCard
	}
	all := ed.Launchpads.All
	// the lead is the day-later result of the lists of the day before, as
	// on the Editions page; the lists whose range can be read are drawn below
	before := longDay(day.AddDate(0, 0, -1))
	var headline, say, trend, made string
	var rows []sharecard.Range
	for _, r := range ed.Lists.Before {
		a := r.After24h
		if a == nil || a.Mean == nil || a.Lo == nil || a.Hi == nil || a.N < reportcard.MinTokens || a.Middle || *a.Hi-*a.Lo > reportcard.WideRange {
			continue
		}
		rows = append(rows, sharecard.Range{Label: listNames[r.List], Value: *a.Mean, Lo: *a.Lo, Hi: *a.Hi})
		if headline == "" || r.List == "trending_pools" {
			say, trend = trendSay(*a.Mean)
			headline = fmt.Sprintf("Tokens that hit %s on %s were %s a day later, on average.", listNames[r.List], before, say)
			made = ""
			// the share the average counts as total losses: the tokens with a
			// day-later reading whose market was no longer there
			if a.Trading != nil && a.N > *a.Trading {
				made = fmt.Sprintf("That counts the %s whose market vanished as total losses.", pctSay(float64(a.N-*a.Trading)/float64(a.N)))
				if a.MedianTrading != nil {
					typical := "about flat"
					if math.Abs(*a.MedianTrading) >= 0.01 {
						typical, _ = trendSay(*a.MedianTrading)
					}
					made += " Of those still trading, the typical token was " + typical + "."
				}
			}
		}
	}
	var subs []string
	if made != "" {
		subs = append(subs, made)
	}
	launched := fmt.Sprintf("%s tokens launched on Solana launchpads that day.", commas(all.Launches))
	if !ed.Launchpads.EveryRead {
		launched = fmt.Sprintf("%s tokens launched that day were checked.", commas(all.Launches))
	}
	if headline == "" {
		say = commas(all.Launches) + " tokens"
		headline, launched = launched, ""
	}
	if launched != "" {
		subs = append(subs, launched)
	}
	for _, t := range all.Trading {
		if t.Age == "24h" && t.Of >= reportcard.MinTokens {
			subs = append(subs, fmt.Sprintf("Of %s launched the day before, %s were still trading a day later.", commas(t.Of), commas(t.Alive)))
		}
	}
	if n := len(ed.Narratives.Named); n > 0 {
		subs = append(subs, fmt.Sprintf("Narratives named: %d.", n))
	}
	source := sharecard.CreditCoinGecko + " · " + sharecard.CreditGeckoTerminal
	if e.MemoStatus == "confirmed" {
		source = "Fingerprint written to Solana · " + source
	}
	sub := strings.Join(subs, " ")
	card := sharecard.Card{Layout: sharecard.Statement, Promise: cardPromise, Chip: s.chip(), Kicker: "Daily edition, " + longDay(day),
		Headline: headline, Emphasis: say, Trend: trend, Sub: sub, Source: source, Alt: headline + " " + sub}
	if len(rows) > 0 {
		lo, hi := 0.0, 0.0
		for _, r := range rows {
			lo, hi = math.Min(lo, r.Lo), math.Max(hi, r.Hi)
		}
		pad := math.Max(0.05, (hi-lo)*0.15)
		card.Chart = &sharecard.Chart{Kind: sharecard.RangesChart, Min: lo - pad, Max: hi + pad, Zero: "no change", Rows: rows}
	}
	return card, nil
}

// madeSay says how a day-later average is made, after a space: for a list
// whose tokens' markets can vanish, the share counted as total losses and
// the typical token of the rest; for a list of coins, the typical move and
// how many went up. "" when there is nothing to say.
func madeSay(h reportcard.Horizon, pools bool) string {
	if h.Trading == 0 {
		return ""
	}
	// the share said is the one the average counts at -100%: the tokens with
	// a day-later reading whose market was no longer there. The gone share
	// is another count (it adds pools that lost 90% of their money).
	if pools && h.N > h.Trading {
		typical := "about flat"
		if math.Abs(h.MedianTrading) >= 0.01 {
			typical, _ = trendSay(h.MedianTrading)
		}
		return fmt.Sprintf(" That counts the %s whose market vanished as total losses. Of those still trading, the typical token was %s.",
			pctSay(float64(h.N-h.Trading)/float64(h.N)), typical)
	}
	return fmt.Sprintf(" The typical move was %s, up or down: %s went up.", pctSay(h.Typical), pctSay(float64(h.Up)/float64(h.Trading)))
}

// commas prints a count with thousands separators.
func commas(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// cardFor resolves a share link's kind and id to its card and the page it stands for.
func (s *Server) cardFor(ctx context.Context, kind, id string) (sharecard.Card, string, string, error) {
	switch kind {
	case "list":
		c, err := s.listCard(ctx, id)
		return c, "/list/" + id, listNames[id], err
	case "edition":
		c, err := s.editionCard(ctx, id)
		return c, "/editions/" + id, "Edition of " + id, err
	case "narrative":
		var n int64
		if _, err := fmt.Sscan(id, &n); err != nil {
			return sharecard.Card{}, "", "", errNoCard
		}
		c, name, err := s.narrativeCard(ctx, n)
		return c, fmt.Sprintf("/narratives/%d", n), name, err
	}
	return sharecard.Card{}, "", "", errNoCard
}

// cardPNG serves GET /api/cards/{kind}/{id}.png?size=wide|square.
func (s *Server) cardPNG(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(r.PathValue("id"), ".png")
	kind := r.PathValue("kind")
	c, _, _, err := s.cardFor(r.Context(), kind, id)
	if err != nil {
		writeErr(w, 404, "There is no card for this yet.")
		return
	}
	n := r.URL.Query().Get("n")
	withNote(&c, s.savedNote(r.Context(), n, kind, id))
	rd, err := s.renderer()
	if err != nil {
		writeErr(w, 500, "The share image could not be drawn.")
		return
	}
	rd.Serve(w, r, c, sharecard.ParseSize(r.URL.Query().Get("size")))
}

// sharePage serves GET /s/{kind}/{id}: the share link. Link-preview crawlers
// read its tags and the wide card; a person is sent on to the page itself.
func (s *Server) sharePage(w http.ResponseWriter, r *http.Request) {
	kind, id := r.PathValue("kind"), r.PathValue("id")
	c, page, name, err := s.cardFor(r.Context(), kind, id)
	if err != nil {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	// a reader's saved note, when the link names one for this card; any
	// other id is left off, never shown as an error to whoever opens it
	n := r.URL.Query().Get("n")
	note := s.savedNote(r.Context(), n, kind, id)
	withNote(&c, note)
	img := fmt.Sprintf("/api/cards/%s/%s.png?size=wide", kind, id)
	if note != "" {
		img += "&n=" + url.QueryEscape(n)
	}
	host := s.S.Domain
	if host == "" {
		host = r.Host
	}
	scheme := "https"
	if r.TLS == nil && (strings.HasPrefix(host, "127.0.0.1") || strings.HasPrefix(host, "localhost")) {
		scheme = "http"
	}
	base := scheme + "://" + host
	m := sharecard.Meta{SiteName: app.Name, Title: name + " · " + app.Name, Description: c.Headline + " " + c.Sub,
		PageURL: base + r.URL.Path, ImageURL: base + img, ImageAlt: c.Alt}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// short, so a shared picture never lags the page it came from
	w.Header().Set("Cache-Control", "public, max-age=60")
	fmt.Fprintf(w, "<!doctype html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><title>%s</title>\n%s<meta http-equiv=\"refresh\" content=\"0; url=%s\"></head>\n<body><p><a href=\"%s\">%s</a></p></body></html>\n",
		html.EscapeString(m.Title), m.Tags(), html.EscapeString(page), html.EscapeString(page), html.EscapeString(c.Headline))
}

// cardEnd is where the report card's range ends (its "to").
func (s *Server) cardEnd(ctx context.Context) (time.Time, bool) {
	out, _, _, err := s.reportCard(ctx)
	if err != nil {
		return time.Time{}, false
	}
	t, ok := out["to"].(time.Time)
	return t, ok
}

// listSource says the lists are on Solana only once a daily record is
// (the page says the same).
func listSource(card map[string]any) string {
	credit := sharecard.CreditCoinGecko + " · " + sharecard.CreditGeckoTerminal
	if r, ok := card["records"].(map[string]int); ok && r["on_solana"] > 0 {
		return "Each day's list written to Solana · " + credit
	}
	return credit
}

// noteSay is a reader's note as drawn (one line), and, when the card can't
// take it, the sentence that says why.
func noteSay(raw string) (string, string) {
	note := strings.Join(strings.Fields(raw), " ")
	if note == "" {
		return "", ""
	}
	if sharecard.CheckNote(note) == nil {
		return note, ""
	}
	switch {
	case utf8.RuneCountInString(note) > sharecard.NoteMax:
		return "", fmt.Sprintf("A note can be up to %d characters. This one has %d.", sharecard.NoteMax, utf8.RuneCountInString(note))
	case sharecard.HasAddress(note):
		return "", "A note can't hold a wallet or token address."
	default:
		return "", "A note can't hold a link or a web address."
	}
}

// withNote puts the reader's note on the card, and says so in its
// description for people who can't see the picture.
func withNote(c *sharecard.Card, note string) {
	if note == "" {
		return
	}
	c.Note = note
	c.Alt += " The person who shared it added: \u201c" + note + "\u201d"
}

// checkNote answers GET /api/me/notes/check?note=: whether a note can go
// on a card, so the page says so as the reader types.
func (s *Server) checkNote(w http.ResponseWriter, r *http.Request) {
	if _, bad := noteSay(r.URL.Query().Get("note")); bad != "" {
		writeErr(w, http.StatusUnprocessableEntity, bad)
		return
	}
	s.writeJSON(w, 200, map[string]bool{"ok": true})
}

// saveNote answers POST /api/me/notes {kind, id, note}: a signed-in
// reader's note for one card, kept under an id the share link names.
func (s *Server) saveNote(w http.ResponseWriter, r *http.Request) {
	var in struct{ Kind, ID, Note string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "That note could not be read.")
		return
	}
	note, bad := noteSay(in.Note)
	if bad != "" || note == "" {
		if bad == "" {
			bad = "Write a note first."
		}
		writeErr(w, http.StatusUnprocessableEntity, bad)
		return
	}
	if _, _, _, err := s.cardFor(r.Context(), in.Kind, in.ID); err != nil {
		writeErr(w, 404, "There is no card for this yet.")
		return
	}
	wa := walletOf(r)
	var id string
	// the same note on the same card keeps its id, so a link shared twice is one link
	if err := s.DB.QueryRow(r.Context(), `select id from card_notes where wallet = $1 and kind = $2 and target = $3 and note = $4`, wa, in.Kind, in.ID, note).Scan(&id); err != nil {
		b := make([]byte, 6)
		_, _ = rand.Read(b)
		id = hex.EncodeToString(b)
		if _, err := s.DB.Exec(r.Context(), `insert into card_notes (id, wallet, kind, target, note, created_at) values ($1, $2, $3, $4, $5, $6)`,
			id, wa, in.Kind, in.ID, note, time.Now().UTC()); err != nil {
			writeErr(w, http.StatusInternalServerError, msgLater)
			return
		}
	}
	s.writeJSON(w, 200, map[string]string{"n": id, "note": note})
}

// savedNote is the note saved under id for this card, or "".
func (s *Server) savedNote(ctx context.Context, id, kind, target string) string {
	if id == "" || len(id) > 32 {
		return ""
	}
	var note string
	if err := s.DB.QueryRow(ctx, `select note from card_notes where id = $1 and kind = $2 and target = $3`, id, kind, target).Scan(&note); err != nil {
		return ""
	}
	return note
}
