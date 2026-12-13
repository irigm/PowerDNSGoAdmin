package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"pdns-panel/database"
	"pdns-panel/dnsvalidate"
)

// templateBody — тело запроса для создания/изменения шаблона.
type templateBody struct {
	Name        string                    `json:"name"`
	Description string                    `json:"description"`
	Kind        string                    `json:"kind"`
	DefaultTTL  int                       `json:"default_ttl"`
	Nameservers []string                  `json:"nameservers"`
	Masters     []string                  `json:"masters"`
	Records     []database.TemplateRecord `json:"records"`
}

// buildTemplate проверяет тело запроса и собирает шаблон.
func (s *Server) buildTemplate(body templateBody) (database.ZoneTemplate, error) {
	name := strings.TrimSpace(body.Name)
	if name == "" || len(name) > 64 {
		return database.ZoneTemplate{}, errStatus(http.StatusUnprocessableEntity,
			"имя шаблона: от 1 до 64 символов", map[string]any{"field": "name"})
	}
	kind, err := dnsvalidate.ValidateKind(body.Kind)
	if err != nil {
		return database.ZoneTemplate{}, errStatus(http.StatusUnprocessableEntity,
			err.Error(), map[string]any{"field": "kind"})
	}
	ttl, err := dnsvalidate.ValidateTTL(body.DefaultTTL, s.cfg.Defaults.RecordTTL)
	if err != nil {
		return database.ZoneTemplate{}, errStatus(http.StatusUnprocessableEntity,
			"некорректный TTL по умолчанию", map[string]any{"field": "default_ttl"})
	}
	nameservers, err := normalizeNameservers(body.Nameservers)
	if err != nil {
		return database.ZoneTemplate{}, err
	}
	masters, err := normalizeMasters(body.Masters)
	if err != nil {
		return database.ZoneTemplate{}, err
	}

	records := make([]database.TemplateRecord, 0, len(body.Records))
	for i, rec := range body.Records {
		typ, err := dnsvalidate.NormalizeType(rec.Type)
		if err != nil {
			return database.ZoneTemplate{}, errStatus(http.StatusUnprocessableEntity,
				"запись "+(strconv.Itoa(i+1))+": "+err.Error(), map[string]any{"field": "records"})
		}
		// Имя в шаблоне относительное, проверяем только формат.
		rawName := strings.TrimSpace(rec.Name)
		if rawName != "" && rawName != "@" && rawName != "*" {
			if _, err := dnsvalidate.NormalizeDNSName(rawName); err != nil {
				return database.ZoneTemplate{}, errStatus(http.StatusUnprocessableEntity,
					"запись "+strconv.Itoa(i+1)+": некорректное имя "+rawName,
					map[string]any{"field": "records"})
			}
		}
		content, err := dnsvalidate.ValidateContent(typ, rec.Content)
		if err != nil {
			return database.ZoneTemplate{}, errStatus(http.StatusUnprocessableEntity,
				"запись "+strconv.Itoa(i+1)+": "+err.Error(), map[string]any{"field": "records"})
		}
		recTTL, err := dnsvalidate.ValidateTTL(rec.TTL, ttl)
		if err != nil {
			return database.ZoneTemplate{}, errStatus(http.StatusUnprocessableEntity,
				"запись "+strconv.Itoa(i+1)+": некорректный TTL", map[string]any{"field": "records"})
		}
		records = append(records, database.TemplateRecord{
			Name: rawName, Type: typ, TTL: recTTL, Content: content, Disabled: rec.Disabled,
		})
	}

	return database.ZoneTemplate{
		Name:        name,
		Description: strings.TrimSpace(body.Description),
		Kind:        kind,
		DefaultTTL:  ttl,
		Nameservers: nameservers,
		Masters:     masters,
		Records:     records,
	}, nil
}

// HandleListZoneTemplates возвращает все шаблоны.
func (s *Server) HandleListZoneTemplates(w http.ResponseWriter, r *http.Request) {
	templates, err := database.ListZoneTemplates(s.db)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, templates)
}

// HandleCreateZoneTemplate создаёт шаблон.
func (s *Server) HandleCreateZoneTemplate(w http.ResponseWriter, r *http.Request) {
	var body templateBody
	if !decodeBody(w, r, &body) {
		return
	}
	tpl, err := s.buildTemplate(body)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	tpl.CreatedBy = currentUsername(r)

	created, err := database.CreateZoneTemplate(s.db, tpl)
	if errors.Is(err, database.ErrConflict) {
		s.fail(w, r, errConflict("шаблон с таким именем уже существует"))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionTemplateCreate, NewValue: created,
		Details: created.Name})
	writeJSON(w, http.StatusCreated, created)
}

// HandleGetZoneTemplate возвращает шаблон по идентификатору.
func (s *Server) HandleGetZoneTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := templateIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	tpl, err := database.GetZoneTemplate(s.db, id)
	if errors.Is(err, database.ErrNotFound) {
		s.fail(w, r, errNotFound("шаблон не найден"))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, tpl)
}

// HandleUpdateZoneTemplate изменяет шаблон.
func (s *Server) HandleUpdateZoneTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := templateIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	before, err := database.GetZoneTemplate(s.db, id)
	if errors.Is(err, database.ErrNotFound) {
		s.fail(w, r, errNotFound("шаблон не найден"))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}

	var body templateBody
	if !decodeBody(w, r, &body) {
		return
	}
	tpl, err := s.buildTemplate(body)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if tpl.CreatedBy == "" {
		tpl.CreatedBy = before.CreatedBy
	}

	updated, err := database.UpdateZoneTemplate(s.db, id, tpl)
	if errors.Is(err, database.ErrConflict) {
		s.fail(w, r, errConflict("шаблон с таким именем уже существует"))
		return
	}
	if errors.Is(err, database.ErrNotFound) {
		s.fail(w, r, errNotFound("шаблон не найден"))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionTemplateUpdate, OldValue: before,
		NewValue: updated, Details: updated.Name})
	writeJSON(w, http.StatusOK, updated)
}

// HandleDeleteZoneTemplate удаляет шаблон.
func (s *Server) HandleDeleteZoneTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := templateIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	tpl, err := database.GetZoneTemplate(s.db, id)
	if errors.Is(err, database.ErrNotFound) {
		s.fail(w, r, errNotFound("шаблон не найден"))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := database.DeleteZoneTemplate(s.db, id); err != nil {
		if errors.Is(err, database.ErrNotFound) {
			s.fail(w, r, errNotFound("шаблон не найден"))
			return
		}
		s.fail(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionTemplateDelete, OldValue: tpl, Details: tpl.Name})
	w.WriteHeader(http.StatusNoContent)
}

// HandlePreviewZoneTemplate показывает, как записи шаблона лягут в зону.
func (s *Server) HandlePreviewZoneTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := templateIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	tpl, err := database.GetZoneTemplate(s.db, id)
	if errors.Is(err, database.ErrNotFound) {
		s.fail(w, r, errNotFound("шаблон не найден"))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}

	zoneName := strings.TrimSpace(r.URL.Query().Get("zone"))
	if zoneName == "" {
		s.fail(w, r, errBadRequest("укажите параметр zone"))
		return
	}
	normalized, err := dnsvalidate.NormalizeZoneName(zoneName)
	if err != nil {
		s.fail(w, r, errStatus(http.StatusUnprocessableEntity, err.Error(),
			map[string]any{"field": "zone"}))
		return
	}
	records, err := renderTemplate(*tpl, normalized, tpl.DefaultTTL)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"zone": normalized, "records": records})
}

// renderTemplate превращает шаблон в готовые записи целевой зоны.
func renderTemplate(tpl database.ZoneTemplate, zoneName string, defaultTTL int) ([]dnsvalidate.RecordInput, error) {
	if defaultTTL <= 0 {
		defaultTTL = tpl.DefaultTTL
	}
	out := make([]dnsvalidate.RecordInput, 0, len(tpl.Nameservers)+len(tpl.Records))
	seen := map[string]bool{}

	appendRecord := func(in dnsvalidate.RecordInput) {
		key := in.Name + "|" + in.Type + "|" + in.Content
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, in)
	}

	apex, err := dnsvalidate.NormalizeRecordName("@", zoneName)
	if err != nil {
		return nil, err
	}
	for _, ns := range tpl.Nameservers {
		content, err := dnsvalidate.ValidateContent("NS", ns)
		if err != nil {
			return nil, err
		}
		appendRecord(dnsvalidate.RecordInput{Name: apex, Type: "NS", TTL: defaultTTL, Content: content})
	}

	for _, rec := range tpl.Records {
		in, err := dnsvalidate.ValidateRecord(dnsvalidate.RecordInput{
			Name:     rec.Name,
			Type:     rec.Type,
			TTL:      rec.TTL,
			Content:  rec.Content,
			Disabled: rec.Disabled,
		}, zoneName, defaultTTL)
		if err != nil {
			return nil, err
		}
		appendRecord(in)
	}
	return out, nil
}

func templateIDFromURL(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(urlParam(r, "id")), 10, 64)
	if err != nil || id <= 0 {
		return 0, errBadRequest("некорректный идентификатор шаблона")
	}
	return id, nil
}
