package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/half-life/core/internal/account"
	"github.com/mide-clp/half-life/core/internal/publish"
)

type walletKey struct{}

// domain is the site named in the sign-in message: HALFLIFE_DOMAIN, or,
// when it is not set, the request's Host only if that names this machine
// (localhost, 127.0.0.1, ::1). A copy served under any other name without
// HALFLIFE_DOMAIN has no sign-in: a Host header is the caller's to choose,
// and a message signed for another site must never be accepted here
// (review finding 11).
func (s *Server) domain(r *http.Request) (string, bool) {
	if s.S.Domain != "" {
		return s.S.Domain, true
	}
	if loopback(r.Host) {
		return r.Host, true
	}
	return "", false
}

// loopback says whether a Host header names this machine.
func loopback(host string) bool {
	h := host
	if hh, _, err := net.SplitHostPort(host); err == nil {
		h = hh
	}
	h = strings.Trim(h, "[]")
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

const noDomain = "Sign-in is off on this copy: it is served under a public name, and HALFLIFE_DOMAIN does not name it."

// user guards a reader's own change: JSON only, and from this site (the
// cookie is SameSite=Strict as well).
func (s *Server) user(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			writeErr(w, http.StatusUnsupportedMediaType, "Send this as JSON.")
			return
		}
		if o := r.Header.Get("Origin"); o != "" {
			d, ok := s.domain(r)
			if u, err := url.Parse(o); err != nil || !ok || u.Host != d {
				writeErr(w, http.StatusForbidden, "This change must come from the Half-Life site itself.")
				return
			}
		}
		h(w, r)
	}
}

// signedIn needs a wallet session.
func (s *Server) signedIn(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		wa := s.acct.Wallet(r)
		if wa == "" {
			writeErr(w, http.StatusUnauthorized, "Sign in with your wallet to do this.")
			return
		}
		h(w, r.WithContext(context.WithValue(r.Context(), walletKey{}, wa)))
	}
}

func walletOf(r *http.Request) string { w, _ := r.Context().Value(walletKey{}).(string); return w }

func (s *Server) authNonce(w http.ResponseWriter, r *http.Request) {
	d, ok := s.domain(r)
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, noDomain)
		return
	}
	c, err := s.acct.Begin(r.Context(), d, r.URL.Query().Get("address"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Give the Solana address you will sign with.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.writeJSON(w, 200, c)
}

// decodeSig reads a signature sent as base58 or base64.
func decodeSig(s string) []byte {
	if b, err := wallet.Base58Decode(s); err == nil && len(b) == 64 {
		return b
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b
	}
	return nil
}

func (s *Server) authVerify(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Address   string `json:"address"`
		Message   string `json:"message"`
		Signature string `json:"signature"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "The sign-in could not be read.")
		return
	}
	d, ok := s.domain(r)
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, noDomain)
		return
	}
	tok, err := s.acct.Finish(r.Context(), d, in.Address, in.Message, decodeSig(in.Signature))
	switch {
	case errors.Is(err, account.ErrMessage), errors.Is(err, account.ErrNonce), errors.Is(err, account.ErrSignature):
		writeErr(w, http.StatusUnauthorized, err.Error())
		return
	case err != nil:
		writeErr(w, http.StatusInternalServerError, "The sign-in could not be saved.")
		return
	}
	account.SetCookie(w, r, tok, int(account.SessionTTL/time.Second))
	s.writeJSON(w, 200, map[string]any{"wallet": in.Address})
}

func (s *Server) authSignOut(w http.ResponseWriter, r *http.Request) {
	_ = s.acct.SignOut(r.Context(), r)
	account.SetCookie(w, r, "", -1)
	s.writeJSON(w, 200, map[string]any{"signed_in": false})
}

// me is the reader's own view: shown only to the wallet that signed in.
func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	wa := s.acct.Wallet(r)
	if wa == "" {
		s.writeJSON(w, 200, map[string]any{"signed_in": false})
		return
	}
	out := map[string]any{"signed_in": true, "wallet": wa, "buyer": nil, "buyer_public": false, "follows": []string{}}
	if res, _ := s.result(); res != nil {
		for _, b := range res.Buyers {
			if b.Wallet == wa {
				out["buyer"] = b
			}
		}
		if out["buyer"] == nil {
			out["buyer_note"] = "This wallet has fewer than " + strconv.Itoa(publish.BuyerMin) + " early buys among the tokens followed, or none."
		}
	}
	var pub bool
	if s.DB.QueryRow(r.Context(), `select buyer_public from wallet_prefs where wallet = $1`, wa).Scan(&pub) == nil {
		out["buyer_public"] = pub
	}
	rows, err := s.DB.Query(r.Context(), `select launchpad_id from follows where wallet = $1 order by launchpad_id`, wa)
	if err == nil {
		var fs []string
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				fs = append(fs, id)
			}
		}
		rows.Close()
		if fs != nil {
			out["follows"] = fs
		}
	}
	s.writeJSON(w, 200, out)
}

func (s *Server) setBuyerPublic(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Public bool `json:"public"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "Send {\"public\": true} or false.")
		return
	}
	if _, err := s.DB.Exec(r.Context(), `insert into wallet_prefs (wallet, buyer_public, updated_at) values ($1, $2, now())
		on conflict (wallet) do update set buyer_public = excluded.buyer_public, updated_at = now()`, walletOf(r), in.Public); err != nil {
		writeErr(w, http.StatusInternalServerError, "The choice could not be saved.")
		return
	}
	s.writeJSON(w, 200, map[string]any{"buyer_public": in.Public})
}

func (s *Server) setFollows(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Launchpads []string `json:"launchpads"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil || len(in.Launchpads) > 50 {
		writeErr(w, http.StatusBadRequest, "Send {\"launchpads\": [ids]}, at most 50.")
		return
	}
	tx, err := s.DB.Begin(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "The list could not be saved.")
		return
	}
	defer tx.Rollback(r.Context())
	wa := walletOf(r)
	if _, err := tx.Exec(r.Context(), `delete from follows where wallet = $1`, wa); err != nil {
		writeErr(w, http.StatusInternalServerError, "The list could not be saved.")
		return
	}
	for _, id := range in.Launchpads {
		// only launchpads that exist
		if _, err := tx.Exec(r.Context(), `insert into follows (wallet, launchpad_id, created_at) select $1, id, now() from launchpads where id = $2
			on conflict do nothing`, wa, id); err != nil {
			writeErr(w, http.StatusInternalServerError, "The list could not be saved.")
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeErr(w, http.StatusInternalServerError, "The list could not be saved.")
		return
	}
	s.me(w, r)
}

// deleteMe removes everything held about the wallet and signs it out.
func (s *Server) deleteMe(w http.ResponseWriter, r *http.Request) {
	wa := walletOf(r)
	if err := s.acct.DeleteData(r.Context(), wa); err != nil {
		writeErr(w, http.StatusInternalServerError, "Your data could not be deleted. Nothing was changed.")
		return
	}
	// a shallow copy of the result with the wallet's row gone, swapped in
	// whole: handlers holding the old result keep reading it unchanged
	s.mu.Lock()
	if s.res != nil {
		cp := *s.res
		cp.Buyers = make([]publish.Buyer, 0, len(s.res.Buyers))
		for _, b := range s.res.Buyers {
			if b.Wallet != wa {
				cp.Buyers = append(cp.Buyers, b)
			}
		}
		s.res = &cp
	}
	s.mu.Unlock()
	account.SetCookie(w, r, "", -1)
	s.writeJSON(w, 200, map[string]any{"deleted": true,
		"message": "Your early buys, preferences, follows and sessions are deleted, and this wallet will not be collected again. Published aggregate figures keep their counts until the next count."})
}
