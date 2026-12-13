package handlers

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"pdns-panel/authz"
	"pdns-panel/database"
	"pdns-panel/dnsvalidate"
	"pdns-panel/pdns"
)

// recordCountConcurrency ограничивает параллельные запросы счётчиков записей.
const recordCountConcurrency = 8

// zoneDTO — представление зоны в API панели.
type zoneDTO struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Kind         string   `json:"kind"`
	Account      string   `json:"account"`
	Serial       uint32   `json:"serial"`
	EditedSerial uint32   `json:"edited_serial"`
	RecordCount  int      `json:"record_count"`
	Masters      []string `json:"masters"`
	DNSSEC       bool     `json:"dnssec"`
	SoaEditAPI   string   `json:"soa_edit_api,omitempty"`
}

// recordDTO — плоское представление записи для фронтенда.
type recordDTO struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	TTL      int    `json:"ttl"`
	Content  string `json:"content"`
	Disabled bool   `json:"disabled"`
}

// recordCountUnknown помечает неизвестное число записей (фронтенд показывает «—»).
const recordCountUnknown = -1

// maxEnrichZones ограничивает число зон, для которых считается счётчик записей:
// на больших установках список должен открываться мгновенно.
const maxEnrichZones = 200

func toZoneDTO(z pdns.Zone) zoneDTO {
	masters := z.Masters
	if masters == nil {
		masters = []string{}
	}
	count := z.RecordCount
	if len(z.RRsets) > 0 {
		// record_count PowerDNS отсутствует в 4.8.x — считаем сами.
		count = 0
		for _, rr := range z.RRsets {
			count += len(rr.Records)
		}
	}
	return zoneDTO{
		ID:           z.ID,
		Name:         z.Name,
		Kind:         z.Kind,
		Account:      z.Account,
		Serial:       z.Serial,
		EditedSerial: z.EditedSerial,
		RecordCount:  count,
		Masters:      masters,
		DNSSEC:       z.DNSSEC,
		SoaEditAPI:   z.SoaEditAPI,
	}
}

// flattenRecords разворачивает RRSet в плоский список записей.
func flattenRecords(zone *pdns.Zone) []recordDTO {
	out := make([]recordDTO, 0, len(zone.RRsets))
	for _, rr := range zone.RRsets {
		for _, rec := range rr.Records {
			out = append(out, recordDTO{
				Name:     rr.Name,
				Type:     rr.Type,
				TTL:      rr.TTL,
				Content:  rec.Content,
				Disabled: rec.Disabled,
			})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		return out[i].Content < out[j].Content
	})
	return out
}

// zoneIDFromURL извлекает и валидирует идентификатор зоны из пути.
func zoneIDFromURL(r *http.Request) (string, error) {
	raw := chi.URLParam(r, "zoneID")
	if decoded, err := url.PathUnescape(raw); err == nil {
		raw = decoded
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errBadRequest("не указан идентификатор зоны")
	}
	if !strings.HasSuffix(raw, ".") {
		raw += "."
	}
	if _, err := dnsvalidate.NormalizeZoneName(raw); err != nil {
		return "", errBadRequest(err.Error())
	}
	return raw, nil
}

// HandleListZones возвращает список зон с фильтром по подстроке.
func (s *Server) HandleListZones(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	zones, err := s.pdns.ListZones(ctx)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}

	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))
	out := make([]zoneDTO, 0, len(zones))
	for _, z := range zones {
		if search != "" &&
			!strings.Contains(strings.ToLower(z.Name), search) &&
			!strings.Contains(strings.ToLower(z.Kind), search) &&
			!strings.Contains(strings.ToLower(z.Account), search) {
			continue
		}
		out = append(out, toZoneDTO(z))
	}

	// Права на зоны: пользователь видит только доступные ему зоны.
	out = filterZonesByPolicy(out, authz.FromContext(r.Context()))
	if out == nil {
		out = []zoneDTO{}
	}

	s.enrichRecordCounts(ctx, out)
	writeJSON(w, http.StatusOK, out)
}

// filterZonesByPolicy оставляет только зоны, доступные пользователю (per-zone ACL).
func filterZonesByPolicy(zones []zoneDTO, policy *authz.Policy) []zoneDTO {
	if policy == nil || policy.AllZones() {
		return zones
	}
	out := make([]zoneDTO, 0, len(zones))
	for _, zone := range zones {
		if policy.Can(zone.ID, authz.Read) {
			out = append(out, zone)
		}
	}
	return out
}

// enrichRecordCounts догружает количество записей для каждой зоны.
// PowerDNS 4.8.x не отдаёт record_count, поэтому счётчик считается по rrsets.
// При большом числе зон (или ошибке) значение помечается как неизвестное.
func (s *Server) enrichRecordCounts(ctx context.Context, zones []zoneDTO) {
	if len(zones) == 0 {
		return
	}
	if len(zones) > maxEnrichZones {
		s.log.Warn("too many zones to count records, column will show unknown",
			"zones", len(zones), "limit", maxEnrichZones)
		for i := range zones {
			zones[i].RecordCount = recordCountUnknown
		}
		return
	}

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	sem := make(chan struct{}, recordCountConcurrency)
	var wg sync.WaitGroup
	for i := range zones {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int) {
			defer wg.Done()
			defer func() { <-sem }()
			count, err := s.pdns.GetZoneRecordCount(ctx, zones[idx].ID)
			if err != nil {
				zones[idx].RecordCount = recordCountUnknown
				return
			}
			zones[idx].RecordCount = count
		}(i)
	}
	wg.Wait()
}

// HandleCreateZone создаёт зону.
func (s *Server) HandleCreateZone(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string   `json:"name"`
		Kind        string   `json:"kind"`
		Nameservers []string `json:"nameservers"`
		Masters     []string `json:"masters"`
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

	nameservers, err := normalizeNameservers(body.Nameservers)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	masters, err := normalizeMasters(body.Masters)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	req := pdns.ZoneCreateRequest{Name: name, Kind: kind, Masters: masters}
	switch kind {
	case "Slave":
		if len(masters) == 0 {
			writeErr(w, http.StatusUnprocessableEntity,
				"для зоны типа Slave укажите хотя бы один master", map[string]any{"field": "masters"})
			return
		}
	default:
		if len(nameservers) == 0 {
			nameservers = append([]string{}, s.cfg.Defaults.Nameservers...)
		}
		if len(nameservers) == 0 {
			writeErr(w, http.StatusUnprocessableEntity,
				"укажите хотя бы один NS-сервер", map[string]any{"field": "nameservers"})
			return
		}
		req.Nameservers = nameservers
	}

	zone, err := s.pdns.CreateZone(r.Context(), req)
	if err != nil {
		s.audit(r, auditInput{
			Action:   database.ActionZoneCreate,
			Status:   database.StatusFailure,
			Zone:     &name,
			NewValue: req,
			Details:  err.Error(),
		})
		s.failUpstream(w, r, err)
		return
	}

	s.audit(r, auditInput{
		Action:   database.ActionZoneCreate,
		Zone:     &name,
		NewValue: toZoneDTO(*zone),
	})
	writeJSON(w, http.StatusCreated, toZoneDTO(*zone))
}

// HandleGetZone возвращает зону и плоский список её записей.
func (s *Server) HandleGetZone(w http.ResponseWriter, r *http.Request) {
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
	writeJSON(w, http.StatusOK, map[string]any{
		"zone":     toZoneDTO(*zone),
		"records":  flattenRecords(zone),
		"comments": flattenComments(zone),
	})
}

// HandleUpdateZone меняет метаданные зоны.
func (s *Server) HandleUpdateZone(w http.ResponseWriter, r *http.Request) {
	zoneID, err := zoneIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var body struct {
		Kind    *string   `json:"kind"`
		Masters *[]string `json:"masters"`
		Account *string   `json:"account"`
	}
	if !decodeBody(w, r, &body) {
		return
	}

	before, err := s.pdns.GetZone(r.Context(), zoneID)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}

	req := pdns.ZoneUpdateRequest{}
	if body.Kind != nil {
		kind, err := dnsvalidate.ValidateKind(*body.Kind)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, err.Error(), map[string]any{"field": "kind"})
			return
		}
		req.Kind = &kind
	}
	if body.Masters != nil {
		masters, err := normalizeMasters(*body.Masters)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		req.Masters = &masters
	}
	if body.Account != nil {
		account := strings.TrimSpace(*body.Account)
		req.Account = &account
	}
	if req.Kind == nil && req.Masters == nil && req.Account == nil {
		writeErr(w, http.StatusBadRequest, "не передано ни одного изменяемого поля", nil)
		return
	}

	// Зона не может стать secondary без хотя бы одного мастера.
	effectiveKind := before.Kind
	if req.Kind != nil {
		effectiveKind = *req.Kind
	}
	if strings.EqualFold(effectiveKind, "Slave") {
		masters := before.Masters
		if req.Masters != nil {
			masters = *req.Masters
		}
		if len(masters) == 0 {
			writeErr(w, http.StatusUnprocessableEntity,
				"для зоны типа Slave укажите хотя бы один master", map[string]any{"field": "masters"})
			return
		}
	}

	after, err := s.pdns.UpdateZone(r.Context(), zoneID, req)
	if err != nil {
		s.audit(r, auditInput{
			Action:   database.ActionZoneUpdate,
			Status:   database.StatusFailure,
			Zone:     &before.Name,
			OldValue: toZoneDTO(*before),
			NewValue: req,
			Details:  err.Error(),
		})
		s.failUpstream(w, r, err)
		return
	}

	s.audit(r, auditInput{
		Action:   database.ActionZoneUpdate,
		Zone:     &before.Name,
		OldValue: toZoneDTO(*before),
		NewValue: toZoneDTO(*after),
	})
	writeJSON(w, http.StatusOK, toZoneDTO(*after))
}

// HandleDeleteZone удаляет зону.
func (s *Server) HandleDeleteZone(w http.ResponseWriter, r *http.Request) {
	zoneID, err := zoneIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	before, err := s.pdns.GetZone(r.Context(), zoneID)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}
	if err := s.pdns.DeleteZone(r.Context(), zoneID); err != nil {
		s.audit(r, auditInput{
			Action:   database.ActionZoneDelete,
			Status:   database.StatusFailure,
			Zone:     &before.Name,
			OldValue: toZoneDTO(*before),
			Details:  err.Error(),
		})
		s.failUpstream(w, r, err)
		return
	}
	s.audit(r, auditInput{
		Action:   database.ActionZoneDelete,
		Zone:     &before.Name,
		OldValue: toZoneDTO(*before),
	})
	w.WriteHeader(http.StatusNoContent)
}

// normalizeNameservers проверяет список NS-серверов.
func normalizeNameservers(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	for _, ns := range in {
		ns = strings.TrimSpace(ns)
		if ns == "" {
			continue
		}
		fqdn, err := dnsvalidate.NormalizeDNSName(ns)
		if err != nil {
			return nil, errUnprocessable("некорректный NS-сервер " + ns + ": " + err.Error())
		}
		out = append(out, strings.ToLower(fqdn))
	}
	return out, nil
}

// normalizeMasters проверяет список master-серверов (IP или FQDN).
func normalizeMasters(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	for _, m := range in {
		m = strings.TrimSpace(m)
		if m == "" {
			continue
		}
		if ip := net.ParseIP(strings.Trim(m, "[]")); ip != nil {
			out = append(out, ip.String())
			continue
		}
		fqdn, err := dnsvalidate.NormalizeDNSName(m)
		if err != nil {
			return nil, errUnprocessable("некорректный master " + m + ": IP-адрес или доменное имя ожидается")
		}
		out = append(out, strings.ToLower(fqdn))
	}
	return out, nil
}
