package handlers

import (
	"fmt"
	"net/http"
	"strings"

	"pdns-panel/database"
	"pdns-panel/dnsvalidate"
	"pdns-panel/pdns"
)

// maxBulkZoneNames — предел имён за один запрос массового создания.
const maxBulkZoneNames = 50

// HandleApplyTemplate дополняет существующую зону записями шаблона.
func (s *Server) HandleApplyTemplate(w http.ResponseWriter, r *http.Request) {
	zoneID, zone, err := s.loadZoneForWrite(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var body struct {
		TemplateID int64  `json:"template_id"`
		Mode       string `json:"mode"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.TemplateID <= 0 {
		s.fail(w, r, errBadRequest("не указан template_id"))
		return
	}

	tpl, err := database.GetZoneTemplate(s.db, body.TemplateID)
	if err != nil {
		if err == database.ErrNotFound {
			s.fail(w, r, errNotFound("шаблон не найден"))
			return
		}
		s.fail(w, r, err)
		return
	}

	planned, err := renderTemplate(*tpl, zone.Name, tpl.DefaultTTL)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	// Отбираем только отсутствующие записи (идемпотентный merge).
	added := make([]dnsvalidate.RecordInput, 0, len(planned))
	skipped := 0
	for _, rec := range planned {
		target, _ := findRRSet(zone, rec.Name, rec.Type)
		if target != nil && hasContent(target.Records, rec.Content) {
			skipped++
			continue
		}
		if err := dnsvalidate.CheckConflicts(rec.Type, rec.Name, plansToViews(planned, zone, added)); err != nil {
			s.fail(w, r, errConflict(err.Error()))
			return
		}
		added = append(added, rec)
	}

	mode := strings.ToLower(strings.TrimSpace(body.Mode))
	if mode == "dry_run" || mode == "preview" {
		writeJSON(w, http.StatusOK, map[string]any{
			"added":         len(added),
			"skipped":       skipped,
			"records":       added,
			"dry_run":       true,
			"template":      tpl.Name,
			"template_zone": zone.Name,
		})
		return
	}
	if len(added) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{
			"added": 0, "skipped": skipped, "records": []any{}, "template": tpl.Name,
		})
		return
	}

	// Собираем патчи: к существующим записям RRSet добавляем новые.
	type rrKey struct{ name, typ string }
	order := make([]rrKey, 0, len(added))
	targets := map[rrKey][]pdns.Record{}
	ttls := map[rrKey]int{}
	for _, rec := range added {
		key := rrKey{rec.Name, rec.Type}
		if _, ok := targets[key]; !ok {
			order = append(order, key)
			if existing, _ := findRRSet(zone, rec.Name, rec.Type); existing != nil {
				targets[key] = append([]pdns.Record{}, existing.Records...)
				ttls[key] = existing.TTL
			}
		}
		if ttls[key] == 0 {
			ttls[key] = rec.TTL
		}
		targets[key] = append(targets[key], pdns.Record{Content: rec.Content, Disabled: rec.Disabled})
	}

	patches := make([]pdns.RRSet, 0, len(order))
	for _, key := range order {
		comments := []pdns.Comment(nil)
		if existing, _ := findRRSet(zone, key.name, key.typ); existing != nil {
			comments = existing.Comments
		}
		patches = append(patches, pdns.RRSet{
			Name:       key.name,
			Type:       key.typ,
			TTL:        ttls[key],
			ChangeType: pdns.ChangeTypeReplace,
			Records:    targets[key],
			Comments:   comments,
		})
	}

	if err := checkZoneInvariants(zone, patches); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.pdns.PatchZone(r.Context(), zoneID, patches); err != nil {
		s.recordAudit(r, database.ActionZoneApplyTpl, database.StatusFailure, zone.Name, "", "",
			nil, patches, err.Error())
		s.failUpstream(w, r, err)
		return
	}

	s.recordAudit(r, database.ActionZoneApplyTpl, database.StatusSuccess, zone.Name, "", "",
		nil, patches, "шаблон "+tpl.Name+": добавлено "+fmt.Sprint(len(added))+", пропущено "+fmt.Sprint(skipped))
	writeJSON(w, http.StatusOK, map[string]any{
		"added":    len(added),
		"skipped":  skipped,
		"records":  added,
		"template": tpl.Name,
	})
}

// plansToViews переводит планируемые записи в представление для проверки
// конфликтов с учётом уже существующих RRSet зоны.
func plansToViews(planned []dnsvalidate.RecordInput, zone *pdns.Zone, added []dnsvalidate.RecordInput) []dnsvalidate.RRSetView {
	views := rrsetViews(zone.RRsets)
	seen := map[string]bool{}
	for _, v := range views {
		seen[normalizeKey(v.Name)+"|"+strings.ToUpper(v.Type)] = true
	}
	for _, rec := range append(append([]dnsvalidate.RecordInput{}, planned...), added...) {
		key := normalizeKey(rec.Name) + "|" + strings.ToUpper(rec.Type)
		if seen[key] {
			continue
		}
		seen[key] = true
		views = append(views, dnsvalidate.RRSetView{Name: rec.Name, Type: rec.Type})
	}
	return views
}

// HandleBulkCreateZones создаёт несколько зон (опционально из шаблона).
func (s *Server) HandleBulkCreateZones(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Names       []string `json:"names"`
		Kind        string   `json:"kind"`
		Nameservers []string `json:"nameservers"`
		TemplateID  int64    `json:"template_id"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if len(body.Names) == 0 {
		s.fail(w, r, errBadRequest("передайте список имён зон"))
		return
	}
	if len(body.Names) > maxBulkZoneNames {
		s.fail(w, r, errUnprocessable(fmt.Sprintf("за один раз можно создать не более %d зон", maxBulkZoneNames)))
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
	masters, err := normalizeMasters(nil)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !strings.EqualFold(kind, "Slave") && len(nameservers) == 0 {
		nameservers = append([]string{}, s.cfg.Defaults.Nameservers...)
	}

	var tpl *database.ZoneTemplate
	if body.TemplateID > 0 {
		tpl, err = database.GetZoneTemplate(s.db, body.TemplateID)
		if err != nil {
			if err == database.ErrNotFound {
				s.fail(w, r, errNotFound("шаблон не найден"))
				return
			}
			s.fail(w, r, err)
			return
		}
	}

	type result struct {
		Name   string `json:"name"`
		Status string `json:"status"`
		Error  string `json:"error,omitempty"`
	}
	results := make([]result, 0, len(body.Names))
	created, failed := 0, 0

	for _, raw := range body.Names {
		name, nameErr := dnsvalidate.NormalizeZoneName(raw)
		if nameErr != nil {
			results = append(results, result{Name: strings.TrimSpace(raw), Status: "failed", Error: nameErr.Error()})
			s.audit(r, auditInput{
				Action:  database.ActionZoneCreate,
				Status:  database.StatusFailure,
				Details: "массовое создание, некорректное имя " + strings.TrimSpace(raw) + ": " + nameErr.Error(),
			})
			failed++
			continue
		}
		req := pdns.ZoneCreateRequest{Name: name, Kind: kind, Masters: masters}
		if !strings.EqualFold(kind, "Slave") {
			req.Nameservers = nameservers
		}
		zone, createErr := s.pdns.CreateZone(r.Context(), req)
		if createErr != nil {
			msg := createErr.Error()
			results = append(results, result{Name: name, Status: "failed", Error: msg})
			s.recordAudit(r, database.ActionZoneCreate, database.StatusFailure, name, "", "", nil, req,
				"массовое создание: "+msg)
			failed++
			continue
		}
		created++
		details := "массовое создание"
		if tpl != nil {
			details += ", шаблон " + tpl.Name
			if recs, renderErr := renderTemplate(*tpl, zone.Name, tpl.DefaultTTL); renderErr == nil {
				if patches, ok := buildTemplatePatches(zone, recs); ok {
					if patchErr := s.pdns.PatchZone(r.Context(), name, patches); patchErr != nil {
						s.recordAudit(r, database.ActionZoneApplyTpl, database.StatusFailure, name, "", "",
							nil, patches, "шаблон "+tpl.Name+": "+patchErr.Error())
					} else {
						s.recordAudit(r, database.ActionZoneApplyTpl, database.StatusSuccess, name, "", "",
							nil, patches, "шаблон "+tpl.Name+" (массовое создание)")
					}
				}
			}
		}
		s.recordAudit(r, database.ActionZoneCreate, database.StatusSuccess, name, "", "", nil,
			toZoneDTO(*zone), details)
		results = append(results, result{Name: name, Status: "created"})
	}

	s.audit(r, auditInput{
		Action:  database.ActionZoneBulkCreate,
		Details: fmt.Sprintf("создано: %d, ошибок: %d", created, failed),
	})
	writeJSON(w, http.StatusOK, map[string]any{"results": results, "created": created, "failed": failed})
}

// buildTemplatePatches собирает патчи для добавления записей шаблона в зону.
func buildTemplatePatches(zone *pdns.Zone, recs []dnsvalidate.RecordInput) ([]pdns.RRSet, bool) {
	type rrKey struct{ name, typ string }
	order := make([]rrKey, 0, len(recs))
	targets := map[rrKey][]pdns.Record{}
	ttls := map[rrKey]int{}

	for _, rec := range recs {
		key := rrKey{rec.Name, rec.Type}
		if _, ok := targets[key]; !ok {
			order = append(order, key)
			if existing, _ := findRRSet(zone, rec.Name, rec.Type); existing != nil {
				targets[key] = append([]pdns.Record{}, existing.Records...)
				ttls[key] = existing.TTL
				if hasContent(existing.Records, rec.Content) {
					continue
				}
			}
		}
		if ttls[key] == 0 {
			ttls[key] = rec.TTL
		}
		targets[key] = append(targets[key], pdns.Record{Content: rec.Content, Disabled: rec.Disabled})
	}

	patches := make([]pdns.RRSet, 0, len(order))
	for _, key := range order {
		if len(targets[key]) == 0 {
			continue
		}
		var comments []pdns.Comment
		if existing, _ := findRRSet(zone, key.name, key.typ); existing != nil {
			comments = existing.Comments
		}
		patches = append(patches, pdns.RRSet{
			Name:       key.name,
			Type:       key.typ,
			TTL:        ttls[key],
			ChangeType: pdns.ChangeTypeReplace,
			Records:    targets[key],
			Comments:   comments,
		})
	}
	if len(patches) == 0 {
		return nil, false
	}
	if err := checkZoneInvariants(zone, patches); err != nil {
		return nil, false
	}
	return patches, true
}
