package handlers

import (
	"context"
	"net/http"

	"pdns-panel/pdns"
)

// permissiveCapabilities включает все разделы. Используется, когда PowerDNS
// недоступен: лучше показать раздел и получить внятную ошибку, чем спрятать UI.
func permissiveCapabilities() pdns.Capabilities {
	return pdns.Capabilities{
		DNSSEC:              true,
		DNSSECPublished:     true,
		DNSSECCDS:           true,
		DNSSECServerEnabled: true,
		TSIG:                true,
		Supermasters:        true,
		Metadata:            true,
		Statistics:          true,
		Config:              true,
		CacheFlush:          true,
		ZoneExport:          true,
		ZoneImport:          true,
		Search:              true,
	}
}

// capabilities возвращает возможности PowerDNS, определяя их один раз.
func (s *Server) capabilities(ctx context.Context) pdns.Capabilities {
	s.capsMu.RLock()
	caps, loaded := s.caps, s.capsLoaded
	s.capsMu.RUnlock()
	if loaded {
		return caps
	}

	probed, err := s.pdns.Probe(ctx)
	if err != nil {
		s.log.Warn("powerdns capability probe failed", "error", err.Error())
		probed = permissiveCapabilities()
	} else {
		s.log.Info("powerdns capabilities detected",
			"version", probed.Version,
			"dnssec", probed.DNSSEC, "tsig", probed.TSIG,
			"supermasters", probed.Supermasters, "metadata", probed.Metadata,
			"statistics", probed.Statistics, "search", probed.Search,
			"dnssec_published", probed.DNSSECPublished)
	}

	s.capsMu.Lock()
	s.caps = probed
	s.capsLoaded = true
	s.capsMu.Unlock()
	return probed
}

// SetCapabilities задаёт возможности, определённые при старте.
func (s *Server) SetCapabilities(caps pdns.Capabilities) {
	s.capsMu.Lock()
	s.caps = caps
	s.capsLoaded = true
	s.capsMu.Unlock()
}

// requireFeature отвечает 501, если раздел не поддерживается PowerDNS.
func (s *Server) requireFeature(w http.ResponseWriter, r *http.Request, supported bool, title string) bool {
	if supported {
		return true
	}
	writeErr(w, http.StatusNotImplemented,
		"раздел «"+title+"» не поддерживается этой версией PowerDNS", nil)
	return false
}

// HandleCapabilities отдаёт фронтенду список доступных разделов.
func (s *Server) HandleCapabilities(w http.ResponseWriter, r *http.Request) {
	caps := s.capabilities(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"powerdns": map[string]any{
			"version":     caps.Version,
			"daemon_type": caps.DaemonType,
		},
		"features": map[string]bool{
			"dnssec":                caps.DNSSEC,
			"dnssec_published":      caps.DNSSECPublished,
			"dnssec_cds":            caps.DNSSECCDS,
			"dnssec_server_enabled": caps.DNSSECServerEnabled,
			"tsig":                  caps.TSIG,
			"supermasters":          caps.Supermasters,
			"metadata":              caps.Metadata,
			"statistics":            caps.Statistics,
			"config":                caps.Config,
			"cache_flush":           caps.CacheFlush,
			"zone_export":           caps.ZoneExport,
			"zone_import":           caps.ZoneImport,
			"search":                caps.Search,
			"record_count_field":    caps.RecordCount,
			"smtp":                  s.mailer.Enabled(),
			"metrics":               s.cfg.Metrics.Enabled,
		},
	})
}
