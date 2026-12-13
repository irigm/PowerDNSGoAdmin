package handlers

import (
	"net"
	"net/http"
	"strings"

	"pdns-panel/dnsutil"
)

// HandleToolsReverse вычисляет PTR-имя для адреса.
func (s *Server) HandleToolsReverse(w http.ResponseWriter, r *http.Request) {
	ip := net.ParseIP(strings.TrimSpace(r.URL.Query().Get("ip")))
	if ip == nil {
		writeErr(w, http.StatusUnprocessableEntity, "некорректный IP-адрес", nil)
		return
	}
	ptr, err := dnsutil.ReverseName(ip)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error(), nil)
		return
	}
	family := "ipv4"
	if ip.To4() == nil {
		family = "ipv6"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ip":       ip.String(),
		"ptr_name": ptr,
		"family":   family,
	})
}

// HandleToolsPrefix подсказывает подсеть для адреса.
func (s *Server) HandleToolsPrefix(w http.ResponseWriter, r *http.Request) {
	ip := net.ParseIP(strings.TrimSpace(r.URL.Query().Get("ip")))
	if ip == nil {
		writeErr(w, http.StatusUnprocessableEntity, "некорректный IP-адрес", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ip":             ip.String(),
		"suggested_cidr": dnsutil.SuggestedPrefix(ip),
	})
}

// HandleToolsReverseZone вычисляет имя обратной зоны для подсети.
func (s *Server) HandleToolsReverseZone(w http.ResponseWriter, r *http.Request) {
	cidr := strings.TrimSpace(r.URL.Query().Get("cidr"))
	// Разрешаем передать и одиночный адрес — тогда берём типовую подсеть.
	if _, _, err := net.ParseCIDR(cidr); err != nil {
		if ip := net.ParseIP(cidr); ip != nil {
			cidr = dnsutil.SuggestedPrefix(ip)
		}
	}
	zone, err := dnsutil.ReverseZoneFromPrefix(cidr)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error(), map[string]any{"field": "cidr"})
		return
	}
	family := "ipv4"
	if strings.Contains(zone, "ip6.arpa") {
		family = "ipv6"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"cidr":   cidr,
		"zone":   zone,
		"family": family,
	})
}
