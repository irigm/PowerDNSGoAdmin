package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"pdns-panel/database"
	"pdns-panel/dnsvalidate"
	"pdns-panel/pdns"
)

// maxZoneImportBytes — лимит размера импортируемого файла зоны.
const maxZoneImportBytes = 5 << 20

// HandleZoneNotify отправляет DNS NOTIFY подчинённым серверам.
func (s *Server) HandleZoneNotify(w http.ResponseWriter, r *http.Request) {
	zoneID, err := zoneIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	zone, err := s.pdns.GetZone(r.Context(), zoneID)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}
	if err := s.pdns.NotifyZone(r.Context(), zoneID); err != nil {
		s.audit(r, auditInput{Action: database.ActionZoneNotify, Status: database.StatusFailure,
			Zone: &zone.Name, Details: err.Error()})
		s.failUpstream(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionZoneNotify, Zone: &zone.Name})
	w.WriteHeader(http.StatusNoContent)
}

// HandleZoneRetrieveAXFR запускает получение slave-зоны с мастера.
func (s *Server) HandleZoneRetrieveAXFR(w http.ResponseWriter, r *http.Request) {
	zoneID, err := zoneIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var body struct {
		Primary string `json:"primary"`
	}
	if r.ContentLength != 0 {
		if !decodeBody(w, r, &body) {
			return
		}
	}
	zone, err := s.pdns.GetZone(r.Context(), zoneID)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}
	if err := s.pdns.RetrieveAXFR(r.Context(), zoneID, strings.TrimSpace(body.Primary)); err != nil {
		s.audit(r, auditInput{Action: database.ActionZoneRetrieve, Status: database.StatusFailure,
			Zone: &zone.Name, Details: err.Error()})
		s.failUpstream(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionZoneRetrieve, Zone: &zone.Name,
		Details: strings.TrimSpace(body.Primary)})
	w.WriteHeader(http.StatusNoContent)
}

// HandleZoneRectify пересчитывает DNSSEC-порядок зоны.
func (s *Server) HandleZoneRectify(w http.ResponseWriter, r *http.Request) {
	zoneID, err := zoneIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	zone, err := s.pdns.GetZone(r.Context(), zoneID)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}
	if err := s.pdns.RectifyZone(r.Context(), zoneID); err != nil {
		s.audit(r, auditInput{Action: database.ActionZoneRectify, Status: database.StatusFailure,
			Zone: &zone.Name, Details: err.Error()})
		s.failUpstream(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionZoneRectify, Zone: &zone.Name})
	w.WriteHeader(http.StatusNoContent)
}

// HandleZoneExport отдаёт зону в формате AXFR.
func (s *Server) HandleZoneExport(w http.ResponseWriter, r *http.Request) {
	zoneID, err := zoneIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	zone, err := s.pdns.GetZone(r.Context(), zoneID)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}
	text, err := s.pdns.ExportZone(r.Context(), zoneID)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}
	filename := strings.TrimSuffix(zone.Name, ".") + ".zone"
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(text))
}

// HandleZoneImport создаёт зону из текста в формате AXFR.
func (s *Server) HandleZoneImport(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string   `json:"name"`
		Kind        string   `json:"kind"`
		ZoneText    string   `json:"zone_text"`
		Nameservers []string `json:"nameservers"`
	}
	if !decodeBody(w, r, &body) {
		return
	}

	name, err := dnsvalidate.NormalizeZoneName(body.Name)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error(), map[string]any{"field": "name"})
		return
	}
	kind, err := dnsvalidate.ValidateKind(body.Kind)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error(), map[string]any{"field": "kind"})
		return
	}
	if strings.EqualFold(kind, "Slave") {
		writeErr(w, http.StatusUnprocessableEntity,
			"зона типа Slave не импортируется из файла — используйте Retrieve AXFR",
			map[string]any{"field": "kind"})
		return
	}
	zoneText := strings.TrimSpace(body.ZoneText)
	if zoneText == "" {
		writeErr(w, http.StatusUnprocessableEntity, "файл зоны пуст", map[string]any{"field": "zone_text"})
		return
	}
	if len(zoneText) > maxZoneImportBytes {
		writeErr(w, http.StatusRequestEntityTooLarge, "файл зоны слишком большой (максимум 5 МиБ)", nil)
		return
	}
	recordCount, err := validateZoneText(zoneText, name)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error(), map[string]any{"field": "zone_text"})
		return
	}

	req := pdns.ZoneCreateRequest{Name: name, Kind: kind, Zone: zoneText}
	zone, err := s.pdns.CreateZone(r.Context(), req)
	if err != nil {
		s.audit(r, auditInput{Action: database.ActionZoneImport, Status: database.StatusFailure,
			Zone: &name, Details: err.Error()})
		s.failUpstream(w, r, err)
		return
	}

	dto := toZoneDTO(*zone)
	s.audit(r, auditInput{
		Action:   database.ActionZoneImport,
		Zone:     &name,
		NewValue: dto,
		Details:  "импорт зоны из файла, записей в файле: " + strconv.Itoa(recordCount),
	})
	writeJSON(w, http.StatusCreated, map[string]any{"zone": dto, "record_count": dto.RecordCount})
}

// validateZoneText проверяет, что владельцы записей принадлежат зоне,
// и возвращает число записей в файле.
func validateZoneText(text, zone string) (int, error) {
	if !strings.HasSuffix(zone, ".") {
		zone += "."
	}
	origin := zone
	count := 0

	for _, rawLine := range strings.Split(text, "\n") {
		line := rawLine
		if i := strings.IndexByte(line, ';'); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)

		switch strings.ToUpper(fields[0]) {
		case "$ORIGIN":
			if len(fields) < 2 {
				return 0, errUnprocessable("некорректная директива $ORIGIN")
			}
			value, err := dnsvalidate.NormalizeDNSName(fields[1])
			if err != nil {
				return 0, errUnprocessable("некорректный $ORIGIN: " + err.Error())
			}
			if !dnsvalidate.InZone(value, zone) {
				return 0, errUnprocessable("$ORIGIN " + value + " находится вне зоны " + zone)
			}
			origin = value
			continue
		case "$TTL", "$INCLUDE", "$GENERATE":
			continue
		}

		owner := fields[0]
		var fqdn string
		switch {
		case owner == "@":
			fqdn = origin
		case strings.HasSuffix(owner, "."):
			fqdn = owner
		default:
			fqdn = owner + "." + strings.TrimSuffix(origin, ".")
		}
		resolved, err := dnsvalidate.NormalizeDNSName(fqdn)
		if err != nil {
			return 0, errUnprocessable("некорректное имя записи " + owner + ": " + err.Error())
		}
		if !dnsvalidate.InZone(resolved, zone) {
			return 0, errUnprocessable("имя " + resolved + " находится вне зоны " + zone)
		}
		count++
	}
	if count == 0 {
		return 0, errUnprocessable("в файле не найдено ни одной записи")
	}
	return count, nil
}
