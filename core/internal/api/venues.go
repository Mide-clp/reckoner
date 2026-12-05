package api

import (
	"net/http"
	"time"
)

// venues is How it works' list of launchpads: every launchpad Half-Life
// knows, how it was found, whether it is read now, and its tokens so far.
func (s *Server) venues(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(r.Context(), `select p.id, p.name, coalesce(p.venue, p.dex_ids[1]), coalesce(p.origin, 'configured'), p.added_at, coalesce(p.active, true),
			(select count(*) from launches l where l.launchpad_id = p.id),
			(select v.name from venues_seen v where v.dex_id = coalesce(p.venue, p.dex_ids[1]))
		from launchpads p order by coalesce(p.origin, 'configured') <> 'configured', 7 desc, p.name`)
	if err != nil {
		writeErr(w, 500, "The launchpad list could not be read.")
		return
	}
	defer rows.Close()
	type pad struct {
		ID        string     `json:"id"`
		Name      string     `json:"name"`
		Venue     string     `json:"venue"`
		VenueName *string    `json:"venue_name"`
		Origin    string     `json:"origin"`
		AddedAt   *time.Time `json:"added_at"`
		Active    bool       `json:"active"`
		Tokens    int        `json:"tokens"`
	}
	out := []pad{}
	for rows.Next() {
		var p pad
		if rows.Scan(&p.ID, &p.Name, &p.Venue, &p.Origin, &p.AddedAt, &p.Active, &p.Tokens, &p.VenueName) == nil {
			out = append(out, p)
		}
	}
	var read *time.Time
	_ = s.DB.QueryRow(r.Context(), `select max(read_at) from launchpads`).Scan(&read)
	s.writeJSON(w, 200, map[string]any{"launchpads": out, "venues_read": read})
}
