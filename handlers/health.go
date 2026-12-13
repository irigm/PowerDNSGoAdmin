package handlers

import (
	"context"
	"net/http"
	"time"
)

// HandleHealth — публичная проба живости панели.
func (s *Server) HandleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "ok",
		"version":    s.version,
		"build_date": s.buildDate,
	})
}

// HandlePDNSHealth проверяет доступность PowerDNS API.
func (s *Server) HandlePDNSHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	info, err := s.pdns.ServerInfo(ctx)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":      "ok",
		"version":     info.Version,
		"daemon_type": info.DaemonType,
		"url":         s.cfg.PowerDNS.APIURL,
		"server_id":   s.cfg.PowerDNS.ServerID,
	})
}
