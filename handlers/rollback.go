package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"pdns-panel/database"
	"pdns-panel/pdns"
)

// rollbackActions — действия аудита, которые можно откатить.
var rollbackActions = map[string]string{
	database.ActionRecordCreate:    "создание записи",
	database.ActionRecordUpdate:    "изменение записи",
	database.ActionRecordDelete:    "удаление записи",
	database.ActionZoneMetadataSet: "изменение metadata",
	database.ActionZoneMetadataDel: "удаление metadata",
}

// HandleAuditRollback восстанавливает состояние, записанное в аудите.
func (s *Server) HandleAuditRollback(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(strings.TrimSpace(urlParam(r, "id")), 10, 64)
	if err != nil || id <= 0 {
		s.fail(w, r, errBadRequest("некорректный идентификатор записи аудита"))
		return
	}
	var body struct {
		Force bool `json:"force"`
	}
	if r.ContentLength != 0 {
		if !decodeBody(w, r, &body) {
			return
		}
	}

	entry, err := database.GetAuditEntry(s.db, id)
	if errors.Is(err, database.ErrNotFound) {
		s.fail(w, r, errNotFound("запись аудита не найдена"))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}

	title, ok := rollbackActions[entry.Action]
	if !ok {
		s.fail(w, r, errUnprocessable("действие "+entry.Action+" нельзя откатить через панель"))
		return
	}
	if entry.Zone == nil || *entry.Zone == "" {
		s.fail(w, r, errUnprocessable("в записи аудита нет зоны — откат невозможен"))
		return
	}
	zoneName := *entry.Zone
	policy := policyFromRequest(r)
	if policy == nil || !policy.Can(zoneName, writeAccess) {
		writeErr(w, http.StatusForbidden, "нет доступа к зоне "+zoneName, nil)
		return
	}

	zone, err := s.pdns.GetZone(r.Context(), zoneName)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}
	if strings.EqualFold(zone.Kind, "Slave") {
		s.fail(w, r, errUnprocessable("зона является secondary (Slave): изменения недоступны"))
		return
	}

	switch entry.Action {
	case database.ActionRecordCreate, database.ActionRecordUpdate, database.ActionRecordDelete:
		err = s.rollbackRecord(r, entry, zone, body.Force)
	case database.ActionZoneMetadataSet, database.ActionZoneMetadataDel:
		err = s.rollbackMetadata(r, entry, zone, body.Force)
	}
	if err != nil {
		s.recordAudit(r, database.ActionRollback, database.StatusFailure, zoneName, "", "",
			nil, nil, fmt.Sprintf("%s (аудит #%d): %s", title, entry.ID, err.Error()))
		s.fail(w, r, err)
		return
	}

	s.recordAudit(r, database.ActionRollback, database.StatusSuccess, zoneName, "", "",
		nil, nil, fmt.Sprintf("откат %s по записи аудита #%d", title, entry.ID))
	writeJSON(w, http.StatusOK, map[string]any{
		"action":   entry.Action,
		"restored": 1,
		"details":  "восстановлено состояние до " + title + " (аудит #" + strconv.FormatInt(entry.ID, 10) + ")",
	})
}

// rollbackRecord восстанавливает RRSet записи.
func (s *Server) rollbackRecord(r *http.Request, entry *database.AuditEntry, zone *pdns.Zone, force bool) error {
	if entry.RecordName == nil || entry.RecordType == nil {
		return errUnprocessable("в записи аудита нет имени или типа записи")
	}
	name := *entry.RecordName
	typ := *entry.RecordType

	before, err := decodeRRSet(entry.OldValue, name, typ)
	if err != nil {
		return errUnprocessable("не удалось разобрать прежнее состояние: " + err.Error())
	}
	after, err := decodeRRSet(entry.NewValue, name, typ)
	if err != nil {
		return errUnprocessable("не удалось разобрать новое состояние: " + err.Error())
	}

	current, _ := findRRSet(zone, name, typ)
	if !force && !rrsetMatches(current, after) {
		return errConflict("состояние зоны изменилось после этой операции: " +
			"текущее содержимое не совпадает с записанным в аудите. Повторите с force=true, если хотите перезаписать.")
	}

	var patch pdns.RRSet
	if before == nil || len(before.Records) == 0 {
		patch = pdns.RRSet{Name: name, Type: typ, ChangeType: pdns.ChangeTypeDelete}
	} else {
		patch = pdns.RRSet{
			Name:       name,
			Type:       typ,
			TTL:        before.TTL,
			ChangeType: pdns.ChangeTypeReplace,
			Records:    before.Records,
			Comments:   before.Comments,
		}
	}
	if err := checkZoneInvariants(zone, []pdns.RRSet{patch}); err != nil {
		return err
	}
	return s.pdns.PatchZone(r.Context(), zone.Name, []pdns.RRSet{patch})
}

// rollbackMetadata восстанавливает метаданные зоны.
func (s *Server) rollbackMetadata(r *http.Request, entry *database.AuditEntry, zone *pdns.Zone, force bool) error {
	kind := ""
	if entry.Details != nil {
		kind = strings.ToUpper(strings.TrimSpace(*entry.Details))
	}
	if kind == "" {
		return errUnprocessable("в записи аудита не указан вид метаданных")
	}

	before := decodeStringList(entry.OldValue)
	after := decodeStringList(entry.NewValue)

	if !force {
		current := []string{}
		if items, err := s.pdns.ListZoneMetadata(r.Context(), zone.Name); err == nil {
			for _, item := range items {
				if strings.EqualFold(item.Kind, kind) {
					current = item.Value
				}
			}
		}
		if !stringSlicesEqual(current, after) {
			return errConflict("метаданные изменились после этой операции. Повторите с force=true, чтобы перезаписать.")
		}
	}

	if len(before) == 0 {
		return s.pdns.DeleteZoneMetadata(r.Context(), zone.Name, kind)
	}
	return s.pdns.SetZoneMetadata(r.Context(), zone.Name, kind, before)
}

// decodeRRSet разбирает RRSet из значения аудита. В аудите изменения записи
// old_value — один RRSet, а new_value — массив применённых патчей, поэтому
// поддерживаются оба вида: из массива берётся элемент с нужным именем и типом.
func decodeRRSet(value *string, name, typ string) (*pdns.RRSet, error) {
	if value == nil || strings.TrimSpace(*value) == "" || strings.TrimSpace(*value) == "null" {
		return nil, nil
	}
	raw := strings.TrimSpace(*value)
	if strings.HasPrefix(raw, "[") {
		var list []pdns.RRSet
		if err := json.Unmarshal([]byte(raw), &list); err != nil {
			return nil, err
		}
		if len(list) == 0 {
			return nil, nil
		}
		for i := range list {
			if normalizeKey(list[i].Name) == normalizeKey(name) && strings.EqualFold(list[i].Type, typ) {
				return &list[i], nil
			}
		}
		return &list[0], nil
	}
	var rr pdns.RRSet
	if err := json.Unmarshal([]byte(raw), &rr); err != nil {
		return nil, err
	}
	return &rr, nil
}

// decodeStringList разбирает список строк из значения аудита.
func decodeStringList(value *string) []string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(*value), &out); err != nil {
		return nil
	}
	return out
}

// rrsetMatches сравнивает текущий набор с ожидаемым состоянием.
func rrsetMatches(current *pdns.RRSet, expected *pdns.RRSet) bool {
	if expected == nil || len(expected.Records) == 0 {
		return current == nil || len(current.Records) == 0
	}
	if current == nil {
		return false
	}
	if len(current.Records) != len(expected.Records) {
		return false
	}
	want := make(map[string]bool, len(expected.Records))
	for _, rec := range expected.Records {
		want[fmt.Sprintf("%s|%t", rec.Content, rec.Disabled)] = true
	}
	for _, rec := range current.Records {
		if !want[fmt.Sprintf("%s|%t", rec.Content, rec.Disabled)] {
			return false
		}
	}
	return true
}

func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
