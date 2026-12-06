package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/half-life/core/internal/editions"
	"github.com/mide-clp/half-life/core/internal/links"
)

type editionRow struct {
	ID         int        `json:"id"`
	WeekOf     string     `json:"week_of"`
	WeekTo     *string    `json:"week_to,omitempty"` // a range edition's last day; weekly editions have none
	Label      string     `json:"label"`
	FrozenAt   time.Time  `json:"frozen_at"`
	AsOf       time.Time  `json:"as_of"`
	Method     int        `json:"method_version"`
	SHA256     string     `json:"dataset_sha256"`
	Note       []string   `json:"note"`
	Publisher  *string    `json:"publisher"`
	Memo       string     `json:"memo"`
	MemoStatus string     `json:"memo_status"`
	MemoSig    *string    `json:"memo_signature"`
	MemoSlot   *int64     `json:"memo_slot"`
	MemoTime   *time.Time `json:"memo_block_time"`
	MemoTxURL  string     `json:"memo_tx_url,omitempty"`
	Proof      string     `json:"proof"`
	dataset    string
}

const editionCols = `id, week_of, week_to, frozen_at, as_of, method_version, dataset_sha256, note, publisher, memo_signature, memo_slot, memo_block_time, memo_status, dataset_path`

func (s *Server) scanEdition(row interface{ Scan(...any) error }) (editionRow, error) {
	var e editionRow
	var week time.Time
	var to *time.Time
	var note string
	if err := row.Scan(&e.ID, &week, &to, &e.FrozenAt, &e.AsOf, &e.Method, &e.SHA256, &note, &e.Publisher, &e.MemoSig, &e.MemoSlot, &e.MemoTime, &e.MemoStatus, &e.dataset); err != nil {
		return e, err
	}
	e.WeekOf, e.Label = week.Format("2006-01-02"), editions.Label(week)
	if to != nil {
		t := to.Format("2006-01-02")
		e.WeekTo, e.Label = &t, editions.RangeLabel(week, *to)
	}
	if note != "" {
		e.Note = strings.Split(note, "\n")
	}
	e.Memo = editions.Memo(e.ID, e.SHA256)
	e.MemoTxURL = links.TxLink(deref(e.MemoSig), s.S.Cluster)
	switch e.MemoStatus {
	case "confirmed":
		e.Proof = "Proof on Solana"
	case "sending", "sent":
		e.Proof = "Memo sent, not yet confirmed"
	case "failed":
		e.Proof = "The memo failed. The edition is published without proof on Solana"
	default:
		e.Proof = "No proof on Solana"
	}
	return e, nil
}

func (s *Server) readDataset(e editionRow) (*editions.Dataset, []byte, error) {
	b, err := os.ReadFile(filepath.Join(s.S.EditionsDir, filepath.Clean("/"+e.dataset)))
	if err != nil {
		return nil, nil, err
	}
	var ds editions.Dataset
	if err := json.Unmarshal(b, &ds); err != nil {
		return nil, b, err
	}
	return &ds, b, nil
}

func (s *Server) editions(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(r.Context(), `select `+editionCols+` from editions order by week_of desc`)
	if err != nil {
		writeErr(w, 500, "The edition list could not be read.")
		return
	}
	defer rows.Close()
	type item struct {
		editionRow
		Headline any `json:"headline"`
		Launches int `json:"launches"`
	}
	out := []item{}
	for rows.Next() {
		e, err := s.scanEdition(rows)
		if err != nil {
			continue
		}
		it := item{editionRow: e}
		if ds, _, err := s.readDataset(e); err == nil {
			it.Headline, it.Launches = ds.Headline, ds.Launches
		}
		out = append(out, it)
	}
	s.writeJSON(w, 200, map[string]any{"editions": out, "cluster": s.S.Cluster})
}

func (s *Server) editionByID(w http.ResponseWriter, r *http.Request) (editionRow, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeErr(w, 404, "There is no edition with that number.")
		return editionRow{}, false
	}
	e, err := s.scanEdition(s.DB.QueryRow(r.Context(), `select `+editionCols+` from editions where id = $1`, id))
	if err != nil {
		writeErr(w, 404, "There is no edition with that number.")
		return e, false
	}
	return e, true
}

func (s *Server) edition(w http.ResponseWriter, r *http.Request) {
	e, ok := s.editionByID(w, r)
	if !ok {
		return
	}
	type file struct {
		Name   string `json:"name"`
		Rows   *int   `json:"rows"`
		Bytes  int    `json:"bytes"`
		SHA256 string `json:"sha256"`
		Href   string `json:"href"`
	}
	files := []file{}
	rows, err := s.DB.Query(r.Context(), `select name, rows, bytes, sha256 from edition_files where edition_id = $1 order by name`, e.ID)
	if err == nil {
		for rows.Next() {
			var f file
			if rows.Scan(&f.Name, &f.Rows, &f.Bytes, &f.SHA256) == nil {
				f.Href = "/api/editions/" + strconv.Itoa(e.ID) + "/files/" + f.Name
				files = append(files, f)
			}
		}
		rows.Close()
	}
	ds, _, err := s.readDataset(e)
	out := map[string]any{"edition": e, "files": files, "cluster": s.S.Cluster, "rpc_url": s.S.SolanaRPC,
		"dataset_href": "/api/editions/" + strconv.Itoa(e.ID) + "/dataset.json", "card_url": "/card/edition/" + strconv.Itoa(e.ID) + ".png"}
	if err == nil {
		out["dataset"] = ds
	} else {
		out["dataset"] = nil
		out["dataset_error"] = "This edition's file is not available right now. Try again later."
	}
	s.writeJSON(w, 200, out)
}

// editionDataset serves the exact bytes that were fingerprinted.
func (s *Server) editionDataset(w http.ResponseWriter, r *http.Request) {
	e, ok := s.editionByID(w, r)
	if !ok {
		return
	}
	_, b, _ := s.readDataset(e)
	if b == nil {
		writeErr(w, 404, "This edition's file is not available right now. Try again later.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(b)
}

func (s *Server) editionFile(w http.ResponseWriter, r *http.Request) {
	e, ok := s.editionByID(w, r)
	if !ok {
		return
	}
	name := r.PathValue("name")
	var n int
	if err := s.DB.QueryRow(r.Context(), `select count(*) from edition_files where edition_id = $1 and name = $2`, e.ID, name).Scan(&n); err != nil || n == 0 {
		writeErr(w, 404, "This edition has no file by that name.")
		return
	}
	b, err := os.ReadFile(filepath.Join(s.S.EditionsDir, strconv.Itoa(e.ID), filepath.Base(name)))
	if err != nil {
		writeErr(w, 404, "This file is not available right now. Try again later.")
		return
	}
	switch {
	case strings.HasSuffix(name, ".json"):
		w.Header().Set("Content-Type", "application/json")
	case strings.HasSuffix(name, ".csv"):
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	case strings.HasSuffix(name, ".gz"):
		w.Header().Set("Content-Type", "application/gzip")
	}
	w.Header().Set("Content-Disposition", `attachment; filename="half-life-`+strconv.Itoa(e.ID)+`-`+filepath.Base(name)+`"`)
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_, _ = w.Write(b)
}

// editionMemo is the memo as the core reads it; the browser's Verify reads
// Solana itself and uses this only as a fallback.
func (s *Server) editionMemo(w http.ResponseWriter, r *http.Request) {
	e, ok := s.editionByID(w, r)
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

func (s *Server) freeze(w http.ResponseWriter, r *http.Request) {
	if s.Hooks.Freeze == nil {
		writeErr(w, 409, "Editions cannot be frozen on this copy.")
		return
	}
	id, err := s.Hooks.Freeze(r.Context())
	if errors.Is(err, editions.ErrExists) {
		s.writeJSON(w, 200, map[string]any{"id": id, "created": false, "message": "This week already has an edition. It is not rebuilt."})
		return
	}
	if err != nil {
		writeErr(w, 500, "The edition could not be frozen: "+err.Error())
		return
	}
	s.writeJSON(w, 201, map[string]any{"id": id, "created": true})
}

func (s *Server) anchor(w http.ResponseWriter, r *http.Request) {
	e, ok := s.editionByID(w, r)
	if !ok {
		return
	}
	if s.Hooks.Anchor == nil {
		writeErr(w, 409, "No publisher key is loaded, so editions carry no proof on Solana.")
		return
	}
	if err := s.Hooks.Anchor(r.Context(), e.ID); err != nil {
		switch {
		case errors.Is(err, editions.ErrAnchored):
			writeErr(w, 409, "This edition's memo is already on Solana.")
		case errors.Is(err, editions.ErrInFlight):
			writeErr(w, 409, "This edition's memo was sent and has not settled yet; it is not sent twice. Try again after its blockhash expires (about two minutes).")
		default:
			writeErr(w, 502, "The memo was not sent: "+err.Error())
		}
		return
	}
	s.writeJSON(w, 200, map[string]any{"id": e.ID, "sent": true})
}

func (s *Server) pause(on bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var err error
		if on {
			_, err = s.DB.Exec(r.Context(), `update collect_state set paused = true, paused_at = now(), paused_by = 'admin token'`)
		} else {
			_, err = s.DB.Exec(r.Context(), `update collect_state set paused = false, paused_at = null, paused_by = null`)
		}
		if err != nil {
			writeErr(w, 500, "The switch could not be saved.")
			return
		}
		p := s.pausedState(r.Context())
		s.writeJSON(w, 200, map[string]any{"paused": p.Paused, "paused_at": p.At, "strip": s.strip(p)})
	}
}

func (s *Server) ops(w http.ResponseWriter, r *http.Request) {
	if s.Hooks.Ops == nil {
		writeErr(w, 503, "Collection status is not available.")
		return
	}
	admin := s.isAdmin(r)
	v, err := s.Hooks.Ops(r.Context(), admin)
	if err != nil {
		writeErr(w, 500, "Collection status could not be read.")
		return
	}
	// the key's plan and credits are the service operator's business
	if m, ok := v.(map[string]any); ok && !admin {
		if _, has := m["key"]; has {
			m["key"] = nil
			m["key_note"] = "Key usage is shown to the service operator only."
		}
	}
	s.writeJSON(w, 200, v)
}
