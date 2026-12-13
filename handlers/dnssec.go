package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"pdns-panel/database"
	"pdns-panel/pdns"
)

// dnssecKeyTypes — допустимые типы DNSSEC-ключей.
var dnssecKeyTypes = map[string]bool{"ksk": true, "zsk": true, "csk": true}

// dnssecAlgorithms — известные алгоритмы PowerDNS.
var dnssecAlgorithms = map[string]bool{
	"rsasha1": true, "rsasha1-nsec3-sha1": true, "rsasha256": true,
	"rsasha512": true, "ecdsap256sha256": true, "ecdsap384sha384": true,
	"ed25519": true, "ed448": true,
}

// dnssecKeyDTO — ключ в представлении панели (закрытый ключ отсутствует всегда).
type dnssecKeyDTO struct {
	ID        int      `json:"id"`
	KeyType   string   `json:"keytype"`
	Active    bool     `json:"active"`
	Published bool     `json:"published"`
	Algorithm string   `json:"algorithm"`
	Bits      int      `json:"bits"`
	DNSKEY    string   `json:"dnskey"`
	DS        []string `json:"ds"`
	CDS       []string `json:"cds"`
}

func toCryptoKeyDTO(k pdns.CryptoKey) dnssecKeyDTO {
	published := false
	if k.Published != nil {
		published = *k.Published
	}
	ds := k.DS
	if ds == nil {
		ds = []string{}
	}
	cds := k.CDS
	if cds == nil {
		cds = []string{}
	}
	return dnssecKeyDTO{
		ID:        k.ID,
		KeyType:   strings.ToLower(k.KeyType),
		Active:    k.Active,
		Published: published,
		Algorithm: k.Algorithm,
		Bits:      k.Bits,
		DNSKEY:    k.DNSKEY,
		DS:        ds,
		CDS:       cds,
	}
}

// HandleZoneDnssec возвращает состояние DNSSEC зоны.
func (s *Server) HandleZoneDnssec(w http.ResponseWriter, r *http.Request) {
	caps := s.capabilities(r.Context())
	if !s.requireFeature(w, r, caps.DNSSEC, "DNSSEC") {
		return
	}
	zoneID, err := zoneIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	keys, err := s.pdns.ListCryptoKeys(r.Context(), zoneID)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}

	out := make([]dnssecKeyDTO, 0, len(keys))
	ds := make([]string, 0, len(keys))
	cds := make([]string, 0, len(keys))
	publishedSupported := caps.DNSSECPublished
	cdsSupported := caps.DNSSECCDS

	for _, key := range keys {
		if key.Published != nil {
			publishedSupported = true
		}
		if len(key.CDS) > 0 {
			cdsSupported = true
		}
		dto := toCryptoKeyDTO(key)
		out = append(out, dto)
		ds = append(ds, dto.DS...)
		cds = append(cds, dto.CDS...)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":               len(keys) > 0,
		"published_supported":   publishedSupported,
		"cds_supported":         cdsSupported,
		"server_dnssec_enabled": caps.DNSSECServerEnabled,
		"keys":                  out,
		"ds":                    ds,
		"cds":                   cds,
	})
}

// HandleCreateDnssecKey создаёт ключ зоны.
func (s *Server) HandleCreateDnssecKey(w http.ResponseWriter, r *http.Request) {
	caps := s.capabilities(r.Context())
	if !s.requireFeature(w, r, caps.DNSSEC, "DNSSEC") {
		return
	}
	zoneID, err := zoneIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var body struct {
		KeyType   string `json:"keytype"`
		Algorithm string `json:"algorithm"`
		Bits      int    `json:"bits"`
		Active    *bool  `json:"active"`
	}
	if !decodeBody(w, r, &body) {
		return
	}

	// PowerDNS без dnssec=yes отвечает на создание ключа пустым 422 —
	// объясняем причину до обращения к API.
	if !caps.DNSSECServerEnabled {
		writeErr(w, http.StatusUnprocessableEntity,
			"DNSSEC выключен на сервере PowerDNS: включите dnssec=yes (для gsqlite3 — gsqlite3-dnssec=yes) "+
				"в pdns.conf, обновите схему БД (pdnsutil) и перезапустите сервис",
			map[string]any{"field": "server"})
		return
	}

	keyType := strings.ToLower(strings.TrimSpace(body.KeyType))
	if !dnssecKeyTypes[keyType] {
		writeErr(w, http.StatusUnprocessableEntity,
			"тип ключа должен быть ksk, zsk или csk", map[string]any{"field": "keytype"})
		return
	}
	algorithm := strings.ToLower(strings.TrimSpace(body.Algorithm))
	if algorithm != "" && !dnssecAlgorithms[algorithm] {
		writeErr(w, http.StatusUnprocessableEntity,
			"неизвестный алгоритм "+algorithm, map[string]any{"field": "algorithm"})
		return
	}
	if body.Bits < 0 || body.Bits > 8192 {
		writeErr(w, http.StatusUnprocessableEntity,
			"некорректный размер ключа", map[string]any{"field": "bits"})
		return
	}

	zone, err := s.pdns.GetZone(r.Context(), zoneID)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}

	active := true
	if body.Active != nil {
		active = *body.Active
	}
	req := pdns.CryptoKeyRequest{KeyType: keyType, Active: &active}
	if algorithm != "" {
		req.Algorithm = algorithm
	}
	if body.Bits > 0 {
		req.Bits = body.Bits
	}

	key, err := s.pdns.CreateCryptoKey(r.Context(), zoneID, req)
	if err != nil {
		s.audit(r, auditInput{Action: database.ActionDNSSECKeyCreate, Status: database.StatusFailure,
			Zone: &zone.Name, NewValue: req, Details: err.Error()})
		s.failUpstream(w, r, err)
		return
	}

	dto := toCryptoKeyDTO(*key)
	s.audit(r, auditInput{Action: database.ActionDNSSECKeyCreate, Zone: &zone.Name, NewValue: dto})

	// После появления первого ключа зону нужно пересчитать.
	if err := s.pdns.RectifyZone(r.Context(), zoneID); err != nil {
		s.log.Warn("rectify after key creation failed", "zone", zone.Name, "error", err.Error())
	}
	writeJSON(w, http.StatusCreated, dto)
}

// HandleUpdateDnssecKey активирует/деактивирует ключ.
func (s *Server) HandleUpdateDnssecKey(w http.ResponseWriter, r *http.Request) {
	caps := s.capabilities(r.Context())
	if !s.requireFeature(w, r, caps.DNSSEC, "DNSSEC") {
		return
	}
	zoneID, err := zoneIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	keyID, err := strconv.Atoi(urlParam(r, "keyID"))
	if err != nil || keyID <= 0 {
		s.fail(w, r, errBadRequest("некорректный идентификатор ключа"))
		return
	}
	var body struct {
		Active    *bool `json:"active"`
		Published *bool `json:"published"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.Active == nil && body.Published == nil {
		s.fail(w, r, errBadRequest("не передано ни одного изменяемого поля"))
		return
	}
	if body.Published != nil && !caps.DNSSECPublished {
		s.fail(w, r, errUnprocessable("управление публикацией ключей не поддерживается этой версией PowerDNS"))
		return
	}

	zone, err := s.pdns.GetZone(r.Context(), zoneID)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}
	before, err := s.pdns.GetCryptoKey(r.Context(), zoneID, keyID)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}

	req := pdns.CryptoKeyRequest{Active: body.Active, Published: body.Published}
	after, err := s.pdns.SetCryptoKey(r.Context(), zoneID, keyID, req)
	if err != nil {
		s.audit(r, auditInput{Action: database.ActionDNSSECKeyUpdate, Status: database.StatusFailure,
			Zone: &zone.Name, OldValue: toCryptoKeyDTO(*before), Details: err.Error()})
		s.failUpstream(w, r, err)
		return
	}

	s.audit(r, auditInput{
		Action:   database.ActionDNSSECKeyUpdate,
		Zone:     &zone.Name,
		OldValue: toCryptoKeyDTO(*before),
		NewValue: toCryptoKeyDTO(*after),
	})
	writeJSON(w, http.StatusOK, toCryptoKeyDTO(*after))
}

// HandleDeleteDnssecKey удаляет ключ зоны.
func (s *Server) HandleDeleteDnssecKey(w http.ResponseWriter, r *http.Request) {
	caps := s.capabilities(r.Context())
	if !s.requireFeature(w, r, caps.DNSSEC, "DNSSEC") {
		return
	}
	zoneID, err := zoneIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	keyID, err := strconv.Atoi(urlParam(r, "keyID"))
	if err != nil || keyID <= 0 {
		s.fail(w, r, errBadRequest("некорректный идентификатор ключа"))
		return
	}
	zone, err := s.pdns.GetZone(r.Context(), zoneID)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}
	var before any
	if key, err := s.pdns.GetCryptoKey(r.Context(), zoneID, keyID); err == nil {
		before = toCryptoKeyDTO(*key)
	}

	if err := s.pdns.DeleteCryptoKey(r.Context(), zoneID, keyID); err != nil {
		s.audit(r, auditInput{Action: database.ActionDNSSECKeyDelete, Status: database.StatusFailure,
			Zone: &zone.Name, OldValue: before, Details: err.Error()})
		s.failUpstream(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionDNSSECKeyDelete, Zone: &zone.Name, OldValue: before})

	// Пересчёт зоны после удаления ключа.
	if err := s.pdns.RectifyZone(r.Context(), zoneID); err != nil {
		s.log.Warn("rectify after key deletion failed", "zone", zone.Name, "error", err.Error())
	}
	w.WriteHeader(http.StatusNoContent)
}
