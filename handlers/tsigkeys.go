package handlers

import (
	"net"
	"net/http"
	"strings"

	"pdns-panel/database"
	"pdns-panel/dnsvalidate"
	"pdns-panel/pdns"
)

// tsigAlgorithms — поддерживаемые алгоритмы TSIG.
var tsigAlgorithms = map[string]bool{
	"hmac-md5": true, "hmac-sha1": true, "hmac-sha224": true,
	"hmac-sha256": true, "hmac-sha384": true, "hmac-sha512": true,
}

// HandleListTSIGKeys возвращает TSIG-ключи сервера (без значений).
func (s *Server) HandleListTSIGKeys(w http.ResponseWriter, r *http.Request) {
	if !s.requireFeature(w, r, s.capabilities(r.Context()).TSIG, "TSIG-ключи") {
		return
	}
	keys, err := s.pdns.ListTSIGKeys(r.Context())
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(keys))
	for _, key := range keys {
		out = append(out, map[string]any{
			"id":        key.ID,
			"name":      key.Name,
			"algorithm": key.Algorithm,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// HandleCreateTSIGKey создаёт TSIG-ключ. Значение ключа показывается один раз.
func (s *Server) HandleCreateTSIGKey(w http.ResponseWriter, r *http.Request) {
	if !s.requireFeature(w, r, s.capabilities(r.Context()).TSIG, "TSIG-ключи") {
		return
	}
	var body struct {
		Name      string `json:"name"`
		Algorithm string `json:"algorithm"`
		Key       string `json:"key"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || len(name) > 255 {
		writeErr(w, http.StatusUnprocessableEntity, "укажите имя ключа", map[string]any{"field": "name"})
		return
	}
	algorithm := strings.ToLower(strings.TrimSpace(body.Algorithm))
	if !tsigAlgorithms[algorithm] {
		writeErr(w, http.StatusUnprocessableEntity,
			"недопустимый алгоритм TSIG", map[string]any{"field": "algorithm"})
		return
	}

	key, err := s.pdns.CreateTSIGKey(r.Context(), pdns.TSIGKey{
		Name:      name,
		Algorithm: algorithm,
		Key:       strings.TrimSpace(body.Key),
	})
	if err != nil {
		s.audit(r, auditInput{Action: database.ActionTSIGCreate, Status: database.StatusFailure,
			Details: name + "/" + algorithm + ": " + err.Error()})
		s.failUpstream(w, r, err)
		return
	}

	// В аудит попадают только имя и алгоритм — никогда значение ключа.
	s.audit(r, auditInput{Action: database.ActionTSIGCreate, Details: name + "/" + algorithm})
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":        key.ID,
		"name":      key.Name,
		"algorithm": key.Algorithm,
		"key":       key.Key,
	})
}

// HandleUpdateTSIGKey меняет параметры ключа.
func (s *Server) HandleUpdateTSIGKey(w http.ResponseWriter, r *http.Request) {
	if !s.requireFeature(w, r, s.capabilities(r.Context()).TSIG, "TSIG-ключи") {
		return
	}
	id := strings.TrimSpace(urlParam(r, "id"))
	if id == "" {
		s.fail(w, r, errBadRequest("не указан идентификатор ключа"))
		return
	}
	var body struct {
		Name      string `json:"name"`
		Algorithm string `json:"algorithm"`
		Key       string `json:"key"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	req := pdns.TSIGKey{
		Name: strings.TrimSpace(body.Name),
		Key:  strings.TrimSpace(body.Key),
	}
	if algorithm := strings.ToLower(strings.TrimSpace(body.Algorithm)); algorithm != "" {
		if !tsigAlgorithms[algorithm] {
			writeErr(w, http.StatusUnprocessableEntity,
				"недопустимый алгоритм TSIG", map[string]any{"field": "algorithm"})
			return
		}
		req.Algorithm = algorithm
	}
	if req.Name == "" && req.Algorithm == "" && req.Key == "" {
		s.fail(w, r, errBadRequest("не передано ни одного изменяемого поля"))
		return
	}

	key, err := s.pdns.UpdateTSIGKey(r.Context(), id, req)
	if err != nil {
		s.audit(r, auditInput{Action: database.ActionTSIGUpdate, Status: database.StatusFailure,
			Details: id + ": " + err.Error()})
		s.failUpstream(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionTSIGUpdate, Details: key.Name + "/" + key.Algorithm})
	writeJSON(w, http.StatusOK, map[string]any{
		"id":        key.ID,
		"name":      key.Name,
		"algorithm": key.Algorithm,
		"key":       key.Key,
	})
}

// HandleDeleteTSIGKey удаляет ключ.
func (s *Server) HandleDeleteTSIGKey(w http.ResponseWriter, r *http.Request) {
	if !s.requireFeature(w, r, s.capabilities(r.Context()).TSIG, "TSIG-ключи") {
		return
	}
	id := strings.TrimSpace(urlParam(r, "id"))
	if id == "" {
		s.fail(w, r, errBadRequest("не указан идентификатор ключа"))
		return
	}
	if err := s.pdns.DeleteTSIGKey(r.Context(), id); err != nil {
		s.audit(r, auditInput{Action: database.ActionTSIGDelete, Status: database.StatusFailure,
			Details: id + ": " + err.Error()})
		s.failUpstream(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionTSIGDelete, Details: id})
	w.WriteHeader(http.StatusNoContent)
}

// HandleListSupermasters возвращает список supermaster/autoprimary.
func (s *Server) HandleListSupermasters(w http.ResponseWriter, r *http.Request) {
	if !s.requireFeature(w, r, s.capabilities(r.Context()).Supermasters, "Supermasters") {
		return
	}
	items, err := s.pdns.ListAutoprimaries(r.Context())
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// HandleCreateSupermaster добавляет supermaster.
func (s *Server) HandleCreateSupermaster(w http.ResponseWriter, r *http.Request) {
	if !s.requireFeature(w, r, s.capabilities(r.Context()).Supermasters, "Supermasters") {
		return
	}
	var body struct {
		IP         string `json:"ip"`
		Nameserver string `json:"nameserver"`
		Account    string `json:"account"`
	}
	if !decodeBody(w, r, &body) {
		return
	}

	ip := strings.TrimSpace(body.IP)
	if _, network, err := net.ParseCIDR(ip); err == nil {
		ip = network.String()
	} else if parsed := net.ParseIP(ip); parsed != nil {
		ip = parsed.String()
	} else {
		writeErr(w, http.StatusUnprocessableEntity,
			"укажите IP-адрес или подсеть (CIDR)", map[string]any{"field": "ip"})
		return
	}

	nameserver, err := dnsvalidate.NormalizeDNSName(body.Nameserver)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity,
			"некорректное имя nameserver: "+err.Error(), map[string]any{"field": "nameserver"})
		return
	}

	item := pdns.Autoprimary{
		IP:         ip,
		Nameserver: strings.ToLower(nameserver),
		Account:    strings.TrimSpace(body.Account),
	}
	if err := s.pdns.CreateAutoprimary(r.Context(), item); err != nil {
		s.audit(r, auditInput{Action: database.ActionSupermasterAdd, Status: database.StatusFailure,
			NewValue: item, Details: err.Error()})
		s.failUpstream(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionSupermasterAdd, NewValue: item})
	writeJSON(w, http.StatusCreated, item)
}

// HandleDeleteSupermaster удаляет supermaster.
func (s *Server) HandleDeleteSupermaster(w http.ResponseWriter, r *http.Request) {
	if !s.requireFeature(w, r, s.capabilities(r.Context()).Supermasters, "Supermasters") {
		return
	}
	ip := strings.TrimSpace(urlParam(r, "ip"))
	nameserver := strings.TrimSpace(urlParam(r, "nameserver"))
	if ip == "" || nameserver == "" {
		s.fail(w, r, errBadRequest("нужны ip и nameserver"))
		return
	}
	item := pdns.Autoprimary{IP: ip, Nameserver: nameserver}
	if err := s.pdns.DeleteAutoprimary(r.Context(), ip, nameserver); err != nil {
		s.audit(r, auditInput{Action: database.ActionSupermasterDel, Status: database.StatusFailure,
			OldValue: item, Details: err.Error()})
		s.failUpstream(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionSupermasterDel, OldValue: item})
	w.WriteHeader(http.StatusNoContent)
}
