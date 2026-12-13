package handlers

import (
	"fmt"
	"net/http"
	"sort"
	"strings"

	"pdns-panel/database"
	"pdns-panel/dnsvalidate"
	"pdns-panel/pdns"
)

// maxBulkRecords — предел числа записей в одном запросе массовой операции.
const maxBulkRecords = 1000

// zoneEditor применяет набор изменений к копии RRSet зоны и выдаёт патчи.
type zoneEditor struct {
	zone   *pdns.Zone
	rrsets map[string]pdns.RRSet
	dirty  map[string]bool
}

func newZoneEditor(zone *pdns.Zone) *zoneEditor {
	editor := &zoneEditor{
		zone:   zone,
		rrsets: make(map[string]pdns.RRSet, len(zone.RRsets)),
		dirty:  make(map[string]bool),
	}
	for _, rr := range zone.RRsets {
		editor.rrsets[editor.key(rr.Name, rr.Type)] = pdns.RRSet{
			Name:     rr.Name,
			Type:     rr.Type,
			TTL:      rr.TTL,
			Records:  append([]pdns.Record{}, rr.Records...),
			Comments: append([]pdns.Comment{}, rr.Comments...),
		}
	}
	return editor
}

func (e *zoneEditor) key(name, typ string) string {
	return normalizeKey(name) + "|" + strings.ToUpper(typ)
}

// copyRRSet добавляет пустой набор, чтобы можно было создавать новые записи.
func (e *zoneEditor) ensure(name, typ string) pdns.RRSet {
	key := e.key(name, typ)
	rr, ok := e.rrsets[key]
	if !ok {
		rr = pdns.RRSet{Name: name, Type: typ}
	}
	return rr
}

// add добавляет запись (с дедупликацией по содержимому).
func (e *zoneEditor) add(rec dnsvalidate.RecordInput) (bool, error) {
	if err := dnsvalidate.CheckConflicts(rec.Type, rec.Name, e.views()); err != nil {
		return false, err
	}
	key := e.key(rec.Name, rec.Type)
	rr := e.ensure(rec.Name, rec.Type)
	if hasContent(rr.Records, rec.Content) {
		return false, nil
	}
	if rr.TTL == 0 {
		rr.TTL = rec.TTL
	}
	rr.Records = append(rr.Records, pdns.Record{Content: rec.Content, Disabled: rec.Disabled})
	e.rrsets[key] = rr
	e.dirty[key] = true
	return true, nil
}

// remove удаляет запись по значению.
func (e *zoneEditor) remove(name, typ, content string) (bool, error) {
	key := e.key(name, typ)
	rr, ok := e.rrsets[key]
	if !ok {
		return false, errNotFound("запись не найдена: " + name + " " + typ + " " + content)
	}
	pos := indexOfContent(rr.Records, content)
	if pos < 0 {
		return false, errNotFound("значение не найдено: " + content)
	}
	rr.Records = append(rr.Records[:pos], rr.Records[pos+1:]...)
	e.rrsets[key] = rr
	e.dirty[key] = true
	return true, nil
}

// setTTL меняет TTL всего набора.
func (e *zoneEditor) setTTL(name, typ string, ttl int) (bool, error) {
	key := e.key(name, typ)
	rr, ok := e.rrsets[key]
	if !ok {
		return false, errNotFound("запись не найдена: " + name + " " + typ)
	}
	if rr.TTL == ttl {
		return false, nil
	}
	rr.TTL = ttl
	e.rrsets[key] = rr
	e.dirty[key] = true
	return true, nil
}

// setDisabled включает или отключает все записи набора.
func (e *zoneEditor) setDisabled(name, typ string, disabled bool) (bool, error) {
	key := e.key(name, typ)
	rr, ok := e.rrsets[key]
	if !ok {
		return false, errNotFound("запись не найдена: " + name + " " + typ)
	}
	changed := false
	for i := range rr.Records {
		if rr.Records[i].Disabled != disabled {
			rr.Records[i].Disabled = disabled
			changed = true
		}
	}
	if !changed {
		return false, nil
	}
	e.rrsets[key] = rr
	e.dirty[key] = true
	return true, nil
}

// views возвращает текущее состояние в виде RRSet-представлений.
func (e *zoneEditor) views() []dnsvalidate.RRSetView {
	out := make([]dnsvalidate.RRSetView, 0, len(e.rrsets))
	for _, rr := range e.rrsets {
		if len(rr.Records) == 0 {
			continue
		}
		out = append(out, dnsvalidate.RRSetView{Name: rr.Name, Type: rr.Type})
	}
	return out
}

// patches собирает патчи по изменённым наборам (пустые удаляются).
func (e *zoneEditor) patches() []pdns.RRSet {
	keys := make([]string, 0, len(e.dirty))
	for key := range e.dirty {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	out := make([]pdns.RRSet, 0, len(keys))
	for _, key := range keys {
		rr := e.rrsets[key]
		if len(rr.Records) == 0 {
			out = append(out, pdns.RRSet{
				Name:       rr.Name,
				Type:       rr.Type,
				ChangeType: pdns.ChangeTypeDelete,
			})
			continue
		}
		out = append(out, pdns.RRSet{
			Name:       rr.Name,
			Type:       rr.Type,
			TTL:        rr.TTL,
			ChangeType: pdns.ChangeTypeReplace,
			Records:    rr.Records,
			Comments:   rr.Comments,
		})
	}
	return out
}

// plan описывает одну запись плана массовой операции.
type plan struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	TTL      int    `json:"ttl"`
	Content  string `json:"content"`
	Disabled bool   `json:"disabled"`
}

// HandleBulkRecords выполняет массовую операцию над записями зоны.
func (s *Server) HandleBulkRecords(w http.ResponseWriter, r *http.Request) {
	zoneID, zone, err := s.loadZoneForWrite(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var body struct {
		Action   string                    `json:"action"`
		Records  []dnsvalidate.RecordInput `json:"records"`
		TTL      int                       `json:"ttl"`
		Disabled *bool                     `json:"disabled"`
		DryRun   bool                      `json:"dry_run"`
	}
	if !decodeBody(w, r, &body) {
		return
	}

	action := strings.ToLower(strings.TrimSpace(body.Action))
	switch action {
	case "create", "delete", "set_ttl", "set_disabled":
	default:
		s.fail(w, r, errUnprocessable("действие должно быть create, delete, set_ttl или set_disabled"))
		return
	}
	if len(body.Records) == 0 {
		s.fail(w, r, errBadRequest("передайте список записей"))
		return
	}
	if len(body.Records) > maxBulkRecords {
		s.fail(w, r, errUnprocessable(fmt.Sprintf("за один раз можно обработать не более %d записей", maxBulkRecords)))
		return
	}

	editor := newZoneEditor(zone)
	type rowError struct {
		Index int    `json:"index"`
		Error string `json:"error"`
	}
	errorsOut := make([]rowError, 0)
	applied, skipped := 0, 0
	planned := make([]plan, 0, len(body.Records))

	for i, raw := range body.Records {
		switch action {
		case "create":
			rec, err := dnsvalidate.ValidateRecord(raw, zone.Name, s.cfg.Defaults.RecordTTL)
			if err != nil {
				errorsOut = append(errorsOut, rowError{Index: i, Error: err.Error()})
				continue
			}
			added, err := editor.add(rec)
			if err != nil {
				errorsOut = append(errorsOut, rowError{Index: i, Error: err.Error()})
				continue
			}
			if !added {
				skipped++
				continue
			}
			applied++
			planned = append(planned, plan{rec.Name, rec.Type, rec.TTL, rec.Content, rec.Disabled})

		case "delete":
			name, err := dnsvalidate.NormalizeRecordName(raw.Name, zone.Name)
			if err != nil {
				errorsOut = append(errorsOut, rowError{Index: i, Error: err.Error()})
				continue
			}
			typ, err := dnsvalidate.NormalizeType(raw.Type)
			if err != nil {
				errorsOut = append(errorsOut, rowError{Index: i, Error: err.Error()})
				continue
			}
			removed, err := editor.remove(name, typ, strings.TrimSpace(raw.Content))
			if err != nil {
				errorsOut = append(errorsOut, rowError{Index: i, Error: err.Error()})
				continue
			}
			if !removed {
				skipped++
				continue
			}
			applied++
			planned = append(planned, plan{Name: name, Type: typ, Content: strings.TrimSpace(raw.Content)})

		case "set_ttl":
			ttl, err := dnsvalidate.ValidateTTL(body.TTL, 0)
			if err != nil {
				s.fail(w, r, errUnprocessable("укажите корректный TTL в поле ttl"))
				return
			}
			changed, rowErr := applyToRRSet(editor, raw, zone.Name, func(name, typ string) (bool, error) {
				return editor.setTTL(name, typ, ttl)
			})
			if rowErr != nil {
				errorsOut = append(errorsOut, rowError{Index: i, Error: rowErr.Error()})
				continue
			}
			if !changed {
				skipped++
				continue
			}
			applied++
			planned = append(planned, plan{Name: raw.Name, Type: strings.ToUpper(raw.Type), TTL: ttl})

		case "set_disabled":
			if body.Disabled == nil {
				s.fail(w, r, errUnprocessable("укажите поле disabled"))
				return
			}
			changed, rowErr := applyToRRSet(editor, raw, zone.Name, func(name, typ string) (bool, error) {
				return editor.setDisabled(name, typ, *body.Disabled)
			})
			if rowErr != nil {
				errorsOut = append(errorsOut, rowError{Index: i, Error: rowErr.Error()})
				continue
			}
			if !changed {
				skipped++
				continue
			}
			applied++
			planned = append(planned, plan{Name: raw.Name, Type: strings.ToUpper(raw.Type), Disabled: *body.Disabled})
		}
	}

	patches := editor.patches()

	// Сухой прогон: возвращаем план без изменений.
	if body.DryRun {
		writeJSON(w, http.StatusOK, map[string]any{
			"applied": 0, "skipped": skipped, "planned": planned,
			"errors": errorsOut, "dry_run": true, "patches": len(patches),
		})
		return
	}
	if len(patches) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{
			"applied": 0, "skipped": skipped, "planned": planned, "errors": errorsOut,
		})
		return
	}
	if err := checkZoneInvariants(zone, patches); err != nil {
		s.recordAudit(r, database.ActionRecordBulk, database.StatusFailure, zone.Name, "", "",
			nil, patches, action+": "+err.Error())
		s.fail(w, r, err)
		return
	}
	if err := s.pdns.PatchZone(r.Context(), zoneID, patches); err != nil {
		s.recordAudit(r, database.ActionRecordBulk, database.StatusFailure, zone.Name, "", "",
			nil, patches, action+": "+err.Error())
		s.failUpstream(w, r, err)
		return
	}

	s.recordAudit(r, database.ActionRecordBulk, database.StatusSuccess, zone.Name, "", "",
		nil, patches, fmt.Sprintf("%s: применено %d, пропущено %d, ошибок %d", action, applied, skipped, len(errorsOut)))
	writeJSON(w, http.StatusOK, map[string]any{
		"applied": applied, "skipped": skipped, "planned": planned, "errors": errorsOut,
	})
}

// applyToRRSet нормализует имя и тип записи и вызывает операцию над набором.
func applyToRRSet(editor *zoneEditor, raw dnsvalidate.RecordInput, zoneName string,
	fn func(name, typ string) (bool, error)) (bool, error) {

	name, err := dnsvalidate.NormalizeRecordName(raw.Name, zoneName)
	if err != nil {
		return false, err
	}
	typ, err := dnsvalidate.NormalizeType(raw.Type)
	if err != nil {
		return false, err
	}
	return fn(name, typ)
}
