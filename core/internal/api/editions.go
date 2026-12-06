package api

import (
	"net/http"
)

func (s *Server) pause(on bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var err error
		if on {
			_, err = s.DB.Exec(r.Context(), `update collect_state set paused = true, paused_at = now(), paused_by = 'admin'`)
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
