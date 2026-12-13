package handlers

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"

	"pdns-panel/auth"
	"pdns-panel/database"
	"pdns-panel/dnsutil"
	"pdns-panel/dnsvalidate"
	"pdns-panel/pdns"
)

// ---------------------------------------------------------------------------
// Управление токенами DynDNS
// ---------------------------------------------------------------------------

// HandleListDynDNSTokens возвращает токены DynDNS пользователя.
func (s *Server) HandleListDynDNSTokens(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "требуется аутентификация", nil)
		return
	}
	tokens, err := database.ListDynDNSTokens(s.db, user.ID, user.IsAdmin())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, dynDNSViews(tokens))
}

// HandleCreateDynDNSToken создаёт токен; значение показывается один раз.
func (s *Server) HandleCreateDynDNSToken(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "требуется аутентификация", nil)
		return
	}
	var body struct {
		Label        string `json:"label"`
		Zone         string `json:"zone"`
		RecordName   string `json:"record_name"`
		AllowedTypes string `json:"allowed_types"`
		AllowOffline *bool  `json:"allow_offline"`
		UpdatePTR    *bool  `json:"update_ptr"`
	}
	if !decodeBody(w, r, &body) {
		return
	}

	zone, err := dnsvalidate.NormalizeZoneName(body.Zone)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error(), map[string]any{"field": "zone"})
		return
	}
	// Зона должна быть доступна пользователю на запись.
	if policy := policyFromRequest(r); policy == nil || !policy.Can(zone, writeAccess) {
		writeErr(w, http.StatusForbidden, "нет доступа к зоне "+zone, map[string]any{"field": "zone"})
		return
	}

	var recordName *string
	if raw := strings.TrimSpace(body.RecordName); raw != "" {
		full, err := dnsvalidate.NormalizeRecordName(raw, zone)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, err.Error(), map[string]any{"field": "record_name"})
			return
		}
		recordName = &full
	}

	allowed := "A,AAAA"
	if raw := strings.ToUpper(strings.TrimSpace(body.AllowedTypes)); raw != "" {
		parts := strings.Split(raw, ",")
		clean := make([]string, 0, len(parts))
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part != "A" && part != "AAAA" {
				writeErr(w, http.StatusUnprocessableEntity,
					"допустимы только типы A и AAAA", map[string]any{"field": "allowed_types"})
				return
			}
			clean = append(clean, part)
		}
		if len(clean) == 0 {
			writeErr(w, http.StatusUnprocessableEntity,
				"укажите хотя бы один тип записи", map[string]any{"field": "allowed_types"})
			return
		}
		allowed = strings.Join(clean, ",")
	}

	raw, err := randomToken(24)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	record := database.DynDNSToken{
		UserID:       user.ID,
		Label:        strings.TrimSpace(body.Label),
		TokenHash:    auth.HashToken(raw),
		Zone:         zone,
		RecordName:   recordName,
		AllowedTypes: allowed,
		AllowOffline: body.AllowOffline == nil || *body.AllowOffline,
		UpdatePTR:    body.UpdatePTR == nil || *body.UpdatePTR,
	}
	created, err := database.CreateDynDNSToken(s.db, record)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.audit(r, auditInput{Action: database.ActionDynDNSTokenAdd,
		Details: fmt.Sprintf("токен %q для зоны %s", created.Label, created.Zone)})
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":            created.ID,
		"label":         created.Label,
		"zone":          created.Zone,
		"record_name":   created.RecordName,
		"allowed_types": created.AllowedTypes,
		"allow_offline": created.AllowOffline,
		"update_ptr":    created.UpdatePTR,
		"last_ip":       created.LastIP,
		"last_used_at":  created.LastUsedAt,
		"created_at":    created.CreatedAt,
		"token":         raw,
	})
}

// HandleDeleteDynDNSToken удаляет токен.
func (s *Server) HandleDeleteDynDNSToken(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "требуется аутентификация", nil)
		return
	}
	id, err := strconv.ParseInt(strings.TrimSpace(urlParam(r, "id")), 10, 64)
	if err != nil || id <= 0 {
		s.fail(w, r, errBadRequest("некорректный идентификатор токена"))
		return
	}
	token, err := database.GetDynDNSToken(s.db, id)
	if errors.Is(err, database.ErrNotFound) {
		s.fail(w, r, errNotFound("токен не найден"))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if token.UserID != user.ID && !user.IsAdmin() {
		s.fail(w, r, errStatus(http.StatusForbidden, "нельзя удалить чужой токен", nil))
		return
	}
	if err := database.DeleteDynDNSToken(s.db, id); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionDynDNSTokenDel, Details: "токен " + token.Label})
	w.WriteHeader(http.StatusNoContent)
}

func dynDNSViews(tokens []database.DynDNSToken) []map[string]any {
	out := make([]map[string]any, 0, len(tokens))
	for _, token := range tokens {
		out = append(out, map[string]any{
			"id":            token.ID,
			"label":         token.Label,
			"zone":          token.Zone,
			"record_name":   token.RecordName,
			"allowed_types": token.AllowedTypes,
			"allow_offline": token.AllowOffline,
			"update_ptr":    token.UpdatePTR,
			"last_ip":       token.LastIP,
			"last_used_at":  token.LastUsedAt,
			"created_at":    token.CreatedAt,
		})
	}
	return out
}

// ---------------------------------------------------------------------------
// Протокол DynDNS 2: GET|POST /nic/update
// ---------------------------------------------------------------------------

// HandleDynDNSUpdate принимает обновление от роутера или скрипта.
// Ответы соответствуют DynDNS 2: good/nochg/badauth/nohost/notfqdn/abuse/911.
func (s *Server) HandleDynDNSUpdate(w http.ResponseWriter, r *http.Request) {
	username, password, ok := r.BasicAuth()
	if !ok || strings.TrimSpace(password) == "" {
		dynDNSText(w, http.StatusUnauthorized, "badauth")
		return
	}

	token, err := database.GetDynDNSTokenByHash(s.db, auth.HashToken(password))
	if err != nil {
		s.audit(r, auditInput{
			Action: database.ActionDynDNSUpdate, Status: database.StatusFailure,
			Username: strings.TrimSpace(username), Details: "dyndns: неизвестный токен",
		})
		dynDNSText(w, http.StatusUnauthorized, "badauth")
		return
	}

	owner, err := database.GetUserByID(s.db, token.UserID)
	if err != nil || !owner.IsActive || !strings.EqualFold(owner.Username, strings.TrimSpace(username)) {
		s.audit(r, auditInput{
			Action: database.ActionDynDNSUpdate, Status: database.StatusFailure,
			Username: strings.TrimSpace(username), Details: "dyndns: токен не принадлежит пользователю",
		})
		dynDNSText(w, http.StatusUnauthorized, "badauth")
		return
	}

	zoneName := token.Zone
	if !strings.HasSuffix(zoneName, ".") {
		zoneName += "."
	}

	hostname := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("hostname")))
	if hostname == "" {
		dynDNSText(w, http.StatusBadRequest, "notfqdn")
		return
	}
	if !strings.HasSuffix(hostname, ".") {
		hostname += "."
	}
	if _, err := dnsvalidate.NormalizeDNSName(hostname); err != nil {
		dynDNSText(w, http.StatusBadRequest, "notfqdn")
		return
	}
	if !dnsvalidate.InZone(hostname, zoneName) {
		dynDNSText(w, http.StatusBadRequest, "nohost")
		return
	}
	if token.RecordName != nil && *token.RecordName != "" && !strings.EqualFold(*token.RecordName, hostname) {
		dynDNSText(w, http.StatusBadRequest, "nohost")
		return
	}

	// offline=yes — удалить записи.
	if paramBool(r.URL.Query().Get("offline")) {
		if !token.AllowOffline {
			dynDNSText(w, http.StatusForbidden, "abuse")
			return
		}
		if code := s.dynDNSDelete(r.Context(), token, hostname); code != "" {
			dynDNSText(w, http.StatusInternalServerError, code)
			return
		}
		s.auditDynDNS(r, token, owner.Username, hostname, "записи удалены (offline=yes)", database.StatusSuccess, nil)
		dynDNSText(w, http.StatusOK, "good 0.0.0.0")
		return
	}

	ipText := strings.TrimSpace(r.URL.Query().Get("myip"))
	if ipText == "" {
		ipText = auth.ClientIP(r)
	}
	ip := net.ParseIP(ipText)
	if ip == nil {
		dynDNSText(w, http.StatusInternalServerError, "911")
		return
	}
	ip = ip.To16()
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}

	recordType := "AAAA"
	if ip.To4() != nil {
		recordType = "A"
	}
	if !tokenAllowsType(token.AllowedTypes, recordType) {
		dynDNSText(w, http.StatusForbidden, "abuse")
		return
	}
	newContent := ip.String()

	zone, err := s.pdns.GetZone(r.Context(), zoneName)
	if err != nil {
		if pdns.IsNotFound(err) {
			dynDNSText(w, http.StatusNotFound, "nohost")
			return
		}
		s.log.Warn("dyndns: get zone failed", "zone", zoneName, "error", err.Error())
		dynDNSText(w, http.StatusInternalServerError, "911")
		return
	}

	target, _ := findRRSet(zone, hostname, recordType)
	if target != nil && len(target.Records) == 1 && !target.Records[0].Disabled && target.Records[0].Content == newContent {
		if err := database.TouchDynDNSToken(s.db, token.ID, newContent); err != nil {
			s.log.Warn("dyndns: touch token", "error", err.Error())
		}
		dynDNSText(w, http.StatusOK, "nochg "+newContent)
		return
	}

	ttl := 300
	var oldValue any
	if target != nil {
		oldValue = target
		if target.TTL > 0 {
			ttl = target.TTL
		}
	}
	patch := pdns.RRSet{
		Name:       hostname,
		Type:       recordType,
		TTL:        ttl,
		ChangeType: pdns.ChangeTypeReplace,
		Records:    []pdns.Record{{Content: newContent}},
	}
	if err := s.pdns.PatchZone(r.Context(), zoneName, []pdns.RRSet{patch}); err != nil {
		s.auditDynDNS(r, token, owner.Username, hostname, "dyndns: ошибка обновления", database.StatusFailure, err.Error())
		dynDNSText(w, http.StatusInternalServerError, "911")
		return
	}

	if err := database.TouchDynDNSToken(s.db, token.ID, newContent); err != nil {
		s.log.Warn("dyndns: touch token", "error", err.Error())
	}
	s.audit(r, auditInput{
		Action:     database.ActionDynDNSUpdate,
		UserID:     &token.UserID,
		Username:   owner.Username,
		Zone:       &zoneName,
		RecordName: &hostname,
		RecordType: &recordType,
		OldValue:   oldValue,
		NewValue:   patch,
		Details:    "dyndns: " + newContent,
	})

	if token.UpdatePTR {
		s.updatePTR(r.Context(), owner.Username, ip, hostname)
	}
	dynDNSText(w, http.StatusOK, "good "+newContent)
}

// dynDNSDelete удаляет A/AAAA записи имени. Возвращает "" при успехе.
func (s *Server) dynDNSDelete(ctx context.Context, token *database.DynDNSToken, hostname string) string {
	zone, err := s.pdns.GetZone(ctx, token.Zone)
	if err != nil {
		if pdns.IsNotFound(err) {
			return ""
		}
		return "911"
	}
	patches := make([]pdns.RRSet, 0, 2)
	for _, recordType := range strings.Split(token.AllowedTypes, ",") {
		recordType = strings.TrimSpace(recordType)
		if target, _ := findRRSet(zone, hostname, recordType); target != nil {
			patches = append(patches, pdns.RRSet{
				Name: hostname, Type: recordType, ChangeType: pdns.ChangeTypeDelete,
			})
		}
	}
	if len(patches) == 0 {
		return ""
	}
	if err := s.pdns.PatchZone(ctx, token.Zone, patches); err != nil {
		return "911"
	}
	return ""
}

// updatePTR пытается обновить обратную запись, если обратная зона есть в PowerDNS.
// Операция best-effort: любые проблемы только логируются.
func (s *Server) updatePTR(ctx context.Context, username string, ip net.IP, hostname string) {
	ptrName, err := dnsutil.ReverseName(ip)
	if err != nil {
		return
	}
	reverseZone, err := dnsutil.ReverseZoneFromPrefix(dnsutil.SuggestedPrefix(ip))
	if err != nil {
		return
	}
	zone, err := s.pdns.GetZone(ctx, reverseZone)
	if err != nil {
		return // обратной зоны нет — это нормально
	}
	if _, err := dnsvalidate.NormalizeRecordName(ptrName, zone.Name); err != nil {
		return
	}
	ttl := 300
	if existing, _ := findRRSet(zone, ptrName, "PTR"); existing != nil {
		ttl = existing.TTL
	}
	err = s.pdns.PatchZone(ctx, reverseZone, []pdns.RRSet{{
		Name:       ptrName,
		Type:       "PTR",
		TTL:        ttl,
		ChangeType: pdns.ChangeTypeReplace,
		Records:    []pdns.Record{{Content: hostname}},
	}})
	if err != nil {
		s.log.Warn("dyndns: ptr update failed", "ptr", ptrName, "error", err.Error())
		return
	}
	s.log.Info("dyndns: ptr updated", "ptr", ptrName, "target", hostname, "user", username)
}

func (s *Server) auditDynDNS(r *http.Request, token *database.DynDNSToken, username, hostname, message, status string, detail any) {
	s.audit(r, auditInput{
		Action:     database.ActionDynDNSUpdate,
		Status:     status,
		UserID:     &token.UserID,
		Username:   username,
		Zone:       &token.Zone,
		RecordName: &hostname,
		Details:    message,
		NewValue:   detail,
	})
}

// dynDNSText отвечает в формате DynDNS 2 (обычный текст).
func dynDNSText(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(text + "\n"))
}

// tokenAllowsType проверяет тип записи по списку разрешённых (точное совпадение).
func tokenAllowsType(allowed, recordType string) bool {
	for _, item := range strings.Split(allowed, ",") {
		if strings.EqualFold(strings.TrimSpace(item), recordType) {
			return true
		}
	}
	return false
}

func paramBool(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "yes", "true", "1", "on":
		return true
	default:
		return false
	}
}
