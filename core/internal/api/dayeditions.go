package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mide-clp/reckoner/core/internal/app"

	"github.com/mide-clp/reckoner/core/internal/daybook"
	"github.com/mide-clp/reckoner/core/internal/dayedition"
	"github.com/mide-clp/reckoner/core/internal/lifetable"
	"github.com/mide-clp/reckoner/core/internal/links"
)

// One edition a day: the day's file, its fingerprint and its memo.

type dayEdition struct {
	Day        string     `json:"day"`
	SHA256     string     `json:"sha256"`
	File       string     `json:"file"`
	MadeAt     time.Time  `json:"made_at"`
	Memo       string     `json:"memo"`
	MemoStatus string     `json:"memo_status"`
	MemoSig    *string    `json:"memo_signature"`
	MemoSlot   *int64     `json:"memo_slot"`
	MemoTime   *time.Time `json:"memo_block_time"`
	MemoTxURL  string     `json:"memo_tx_url,omitempty"`
	// Label is the first word of the day's memo. Days sealed before the rename
	// use half-life. Later days use reckoner.
	Label     string  `json:"label"`
	Publisher *string `json:"publisher"`
}

const dayEditionCols = `day, sha256, file, made_at, memo_status, memo_signature, memo_slot, memo_block_time, publisher`

func (s *Server) scanDayEdition(row interface{ Scan(...any) error }) (dayEdition, error) {
	var e dayEdition
	var day time.Time
	if err := row.Scan(&day, &e.SHA256, &e.File, &e.MadeAt, &e.MemoStatus, &e.MemoSig, &e.MemoSlot, &e.MemoTime, &e.Publisher); err != nil {
		return e, err
	}
	e.Day = day.Format("2006-01-02")
	e.Memo = daybook.Memo(dayedition.Name, day, e.SHA256)
	e.Label = app.SlugOn(day)
	if e.MemoSig != nil && *e.MemoSig != "" {
		e.MemoTxURL = links.TxLink(*e.MemoSig, s.S.Cluster)
	}
	return e, nil
}

// readDay reads an edition's file and checks it still has its fingerprint's
// shape (the page verifies the fingerprint itself).
func (s *Server) readDay(e dayEdition) (*dayedition.Edition, error) {
	b, err := os.ReadFile(filepath.Join(s.S.RecordsDir, filepath.Base(e.File)))
	if err != nil {
		return nil, err
	}
	var ed dayedition.Edition
	if err := json.Unmarshal(b, &ed); err != nil {
		return nil, err
	}
	return &ed, nil
}

// editions is GET /api/editions: every day's edition, newest first.
func (s *Server) editions(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(r.Context(), `select `+dayEditionCols+` from day_records where kind = $1 order by day desc`, dayedition.Name)
	if err != nil {
		writeErr(w, 500, "The editions could not be read. Try again later.")
		return
	}
	defer rows.Close()
	type item struct {
		dayEdition
		No       int              `json:"no"`
		Gaps     []dayedition.Gap `json:"gaps"`
		Launches *int             `json:"launches"`
		Listed   *int             `json:"listed"`
		Named    *int             `json:"named"`
		// the numbers that came due: the day before's trending tokens a day
		// later, and the day before's launches still trading after a day
		Trending1d *float64         `json:"trending_1d"`
		Trading1d  *lifetable.Share `json:"trading_1d"`
		Has7d      bool             `json:"has_7d"`
	}
	out := []item{}
	for rows.Next() {
		e, err := s.scanDayEdition(rows)
		if err != nil {
			continue
		}
		it := item{dayEdition: e, Gaps: []dayedition.Gap{}}
		if ed, err := s.readDay(e); err == nil {
			it.Gaps = ed.Gaps
			l, n := ed.Launchpads.All.Launches, len(ed.Narratives.Named)
			t := 0
			for _, row := range ed.Lists.Rows {
				t += row.Tokens
			}
			it.Launches, it.Listed, it.Named = &l, &t, &n
			for _, row := range ed.Lists.Before {
				if row.List == "trending_pools" && row.After24h != nil {
					it.Trending1d = row.After24h.Mean
				}
			}
			for _, tr := range ed.Launchpads.All.Trading {
				switch tr.Age {
				case "24h":
					sh := lifetable.NewShare(tr.Alive, tr.Of)
					it.Trading1d = &sh
				case "7d":
					it.Has7d = tr.Of > 0
				}
			}
		}
		out = append(out, it)
	}
	// editions are numbered from the first day, oldest first
	for i := range out {
		out[i].No = len(out) - i
	}
	s.writeJSON(w, 200, map[string]any{"editions": out, "cluster": s.S.Cluster, "seal_minute": int(dayedition.SealAfter / time.Minute)})
}

func (s *Server) dayEditionOf(w http.ResponseWriter, r *http.Request) (dayEdition, bool) {
	day, err := time.Parse("2006-01-02", r.PathValue("id"))
	if err != nil {
		writeErr(w, 404, "There is no edition for that day.")
		return dayEdition{}, false
	}
	e, err := s.scanDayEdition(s.DB.QueryRow(r.Context(), `select `+dayEditionCols+` from day_records where kind = $1 and day = $2`, dayedition.Name, day))
	if err != nil {
		writeErr(w, 404, "There is no edition for that day.")
		return e, false
	}
	return e, true
}

// edition is GET /api/editions/{day}: the day's edition with its file's
// contents and the day's other files.
func (s *Server) edition(w http.ResponseWriter, r *http.Request) {
	e, ok := s.dayEditionOf(w, r)
	if !ok {
		return
	}
	type file struct {
		Name   string `json:"name"`
		What   string `json:"what"`
		SHA256 string `json:"sha256"`
		URL    string `json:"url"`
		Bytes  int64  `json:"bytes"`
	}
	size := func(name string) int64 {
		if st, err := os.Stat(filepath.Join(s.S.RecordsDir, filepath.Base(name))); err == nil {
			return st.Size()
		}
		return 0
	}
	files := []file{{e.File, "edition", e.SHA256, "/api/editions/" + e.Day + "/files/" + e.File, size(e.File)}}
	rows, err := s.DB.Query(r.Context(), `select kind, file, sha256 from day_records where day = $1 and kind <> $2 order by kind`, e.Day, dayedition.Name)
	if err == nil {
		for rows.Next() {
			var f file
			if rows.Scan(&f.What, &f.Name, &f.SHA256) == nil {
				f.URL, f.Bytes = "/api/editions/"+e.Day+"/files/"+f.Name, size(f.Name)
				files = append(files, f)
			}
		}
		rows.Close()
	}
	out := map[string]any{"edition": e, "files": files, "cluster": s.S.Cluster, "rpc_url": s.S.SolanaRPC,
		"memo_prefix": strings.TrimSuffix(e.Memo, e.SHA256)}
	var prev, next *string
	_ = s.DB.QueryRow(r.Context(), `select max(day)::text from day_records where kind = $1 and day < $2`, dayedition.Name, e.Day).Scan(&prev)
	_ = s.DB.QueryRow(r.Context(), `select min(day)::text from day_records where kind = $1 and day > $2`, dayedition.Name, e.Day).Scan(&next)
	out["previous"], out["next"] = prev, next
	if ed, err := s.readDay(e); err == nil {
		out["contents"] = ed
	} else {
		out["contents_error"] = "This edition's file is not available right now. Try again later."
	}
	s.writeJSON(w, 200, out)
}

// editionFile is GET /api/editions/{day}/files/{name}: one of the day's
// files, exactly as fingerprinted.
func (s *Server) editionFile(w http.ResponseWriter, r *http.Request) {
	e, ok := s.dayEditionOf(w, r)
	if !ok {
		return
	}
	name := filepath.Base(r.PathValue("name"))
	var n int
	if err := s.DB.QueryRow(r.Context(), `select count(*) from day_records where day = $1 and file = $2`, e.Day, name).Scan(&n); err != nil || n == 0 {
		writeErr(w, 404, "This edition has no file by that name.")
		return
	}
	b, err := os.ReadFile(filepath.Join(s.S.RecordsDir, name))
	if err != nil {
		writeErr(w, 404, "This file is not available right now. Try again later.")
		return
	}
	if strings.HasSuffix(name, ".json") {
		w.Header().Set("Content-Type", "application/json")
	} else {
		w.Header().Set("Content-Type", "text/tab-separated-values; charset=utf-8")
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_, _ = w.Write(b)
}

// editionMemo is the memo as stored; the page reads Solana itself and uses
// this only as a fallback.
func (s *Server) editionMemo(w http.ResponseWriter, r *http.Request) {
	e, ok := s.dayEditionOf(w, r)
	if !ok {
		return
	}
	if e.MemoSig == nil {
		s.writeJSON(w, 200, map[string]any{"found": false, "reason": "No proof on Solana", "expected_memo": e.Memo})
		return
	}
	s.writeJSON(w, 200, map[string]any{"found": true, "signature": e.MemoSig, "memo": e.Memo, "slot": e.MemoSlot,
		"block_time": e.MemoTime, "status": e.MemoStatus, "cluster": s.S.Cluster, "tx_url": e.MemoTxURL})
}

// editionRecord is the edition's transaction as Solana gives it now, read
// by the app for a browser that cannot reach a Solana node itself. It reads
// only the transaction a sealed edition names, so it is no open relay. A
// read that fails answers 502. The page asks public nodes first and comes
// here only when none answers.
func (s *Server) editionRecord(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	e, ok := s.dayEditionOf(w, r)
	if !ok {
		return
	}
	if e.MemoSig == nil || e.MemoStatus != "confirmed" || s.Hooks.Tx == nil {
		writeErr(w, http.StatusNotFound, "This edition has no record on Solana to read.")
		return
	}
	if b, ok := s.txs.Load(*e.MemoSig); ok {
		s.writeJSON(w, 200, map[string]any{"result": b})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	b, err := s.Hooks.Tx(ctx, *e.MemoSig)
	if err != nil || len(b) == 0 || string(b) == "null" {
		writeErr(w, http.StatusBadGateway, "Solana could not be read just now.")
		return
	}
	s.txs.Store(*e.MemoSig, b)
	s.writeJSON(w, 200, map[string]any{"result": b})
}
