package api

import "net/http"

// Share cards (F11) are drawn once the new design arrives.

func (s *Server) cardLaunchpad(w http.ResponseWriter, r *http.Request) {
	writeErr(w, http.StatusNotFound, "Share cards are not drawn in this build yet.")
}

func (s *Server) cardEdition(w http.ResponseWriter, r *http.Request) {
	writeErr(w, http.StatusNotFound, "Share cards are not drawn in this build yet.")
}
