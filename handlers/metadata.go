package handlers

import (
	"net/http"
	"strings"

	"pdns-panel/database"
	"pdns-panel/pdns"
)

// metadataKinds — подсказки по видам метаданных зоны PowerDNS.
var metadataKinds = []map[string]string{
	{"kind": "ALLOW-AXFR-FROM", "description": "Кто может забирать зону по AXFR (IP, CIDR или AUTO-NS)"},
	{"kind": "AXFR-SOURCE", "description": "Адрес источника для AXFR"},
	{"kind": "ALLOW-DNSUPDATE-FROM", "description": "Сети, которым разрешён DNS UPDATE"},
	{"kind": "TSIG-ALLOW-AXFR", "description": "Имена TSIG-ключей, допущенных к AXFR"},
	{"kind": "TSIG-ALLOW-DNSUPDATE", "description": "Имена TSIG-ключей, допущенных к DNS UPDATE"},
	{"kind": "SOA-EDIT", "description": "Как изменять SOA при обновлении зоны"},
	{"kind": "SOA-EDIT-API", "description": "Режим автоинкремента serial через API (по умолчанию DEFAULT)"},
	{"kind": "SOA-EDIT-DNSUPDATE", "description": "Как изменять SOA при DNS UPDATE"},
	{"kind": "NOTIFY-DNSUPDATE", "description": "Отправлять NOTIFY после DNS UPDATE (yes/no)"},
	{"kind": "FORWARD-DNSUPDATE", "description": "Пересылать DNS UPDATE на мастер (yes/no)"},
	{"kind": "PUBLISH-CDNSKEY", "description": "Публиковать CDNSKEY (yes/no)"},
	{"kind": "PUBLISH-CDS", "description": "Публиковать CDS (yes/no)"},
	{"kind": "AXFR-MASTER-TSIG", "description": "TSIG-ключ для AXFR с мастера"},
	{"kind": "LUA-AXFR-SCRIPT", "description": "Lua-скрипт обработки AXFR"},
	{"kind": "API-RECTIFY", "description": "Автоматически выполнять rectify после изменений (yes/no)"},
}

// HandleZoneMetadata возвращает заданные метаданные зоны.
func (s *Server) HandleZoneMetadata(w http.ResponseWriter, r *http.Request) {
	if !s.requireFeature(w, r, s.capabilities(r.Context()).Metadata, "Metadata зоны") {
		return
	}
	zoneID, err := zoneIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	items, err := s.pdns.ListZoneMetadata(r.Context(), zoneID)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		values := item.Value
		if values == nil {
			values = []string{}
		}
		out = append(out, map[string]any{"kind": item.Kind, "values": values})
	}
	writeJSON(w, http.StatusOK, out)
}

// HandleZoneMetadataKinds отдаёт подсказки по видам метаданных.
func (s *Server) HandleZoneMetadataKinds(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"kinds": metadataKinds})
}

// HandleSetZoneMetadata заменяет значения указанного вида метаданных.
func (s *Server) HandleSetZoneMetadata(w http.ResponseWriter, r *http.Request) {
	if !s.requireFeature(w, r, s.capabilities(r.Context()).Metadata, "Metadata зоны") {
		return
	}
	zoneID, err := zoneIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	kind := strings.ToUpper(strings.TrimSpace(urlParam(r, "kind")))
	if kind == "" {
		s.fail(w, r, errBadRequest("не указан вид метаданных"))
		return
	}

	var body struct {
		Values []string `json:"values"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	values := make([]string, 0, len(body.Values))
	for _, v := range body.Values {
		if v = strings.TrimSpace(v); v != "" {
			values = append(values, v)
		}
	}
	if len(values) == 0 {
		s.fail(w, r, errUnprocessable("нужно указать хотя бы одно значение"))
		return
	}

	zone, err := s.pdns.GetZone(r.Context(), zoneID)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}
	before, _ := s.pdns.ListZoneMetadata(r.Context(), zoneID)

	if err := s.pdns.SetZoneMetadata(r.Context(), zoneID, kind, values); err != nil {
		s.audit(r, auditInput{Action: database.ActionZoneMetadataSet, Status: database.StatusFailure,
			Zone: &zone.Name, NewValue: values, Details: kind + ": " + err.Error()})
		s.failUpstream(w, r, err)
		return
	}

	s.audit(r, auditInput{
		Action:   database.ActionZoneMetadataSet,
		Zone:     &zone.Name,
		OldValue: metadataValue(before, kind),
		NewValue: values,
		Details:  kind,
	})
	writeJSON(w, http.StatusOK, map[string]any{"kind": kind, "values": values})
}

// HandleDeleteZoneMetadata удаляет вид метаданных целиком.
func (s *Server) HandleDeleteZoneMetadata(w http.ResponseWriter, r *http.Request) {
	if !s.requireFeature(w, r, s.capabilities(r.Context()).Metadata, "Metadata зоны") {
		return
	}
	zoneID, err := zoneIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	kind := strings.ToUpper(strings.TrimSpace(urlParam(r, "kind")))
	if kind == "" {
		s.fail(w, r, errBadRequest("не указан вид метаданных"))
		return
	}
	zone, err := s.pdns.GetZone(r.Context(), zoneID)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}
	before, _ := s.pdns.ListZoneMetadata(r.Context(), zoneID)

	if err := s.pdns.DeleteZoneMetadata(r.Context(), zoneID, kind); err != nil {
		s.audit(r, auditInput{Action: database.ActionZoneMetadataDel, Status: database.StatusFailure,
			Zone: &zone.Name, Details: kind + ": " + err.Error()})
		s.failUpstream(w, r, err)
		return
	}
	s.audit(r, auditInput{
		Action:   database.ActionZoneMetadataDel,
		Zone:     &zone.Name,
		OldValue: metadataValue(before, kind),
		Details:  kind,
	})
	w.WriteHeader(http.StatusNoContent)
}

func metadataValue(items []pdns.ZoneMetadata, kind string) any {
	for _, item := range items {
		if strings.EqualFold(item.Kind, kind) {
			return item.Value
		}
	}
	return nil
}
