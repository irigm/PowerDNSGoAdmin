package handlers

import (
	"net/http"
	"strings"

	"pdns-panel/database"
	"pdns-panel/dnsvalidate"
	"pdns-panel/pdns"
)

// HandleAddRecord добавляет запись в зону (RRSet целиком перезаписывается
// через changetype REPLACE — совместимо с PowerDNS 4.0+).
func (s *Server) HandleAddRecord(w http.ResponseWriter, r *http.Request) {
	zoneID, zone, err := s.loadZoneForWrite(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	var in dnsvalidate.RecordInput
	if !decodeBody(w, r, &in) {
		return
	}
	rec, err := dnsvalidate.ValidateRecord(in, zone.Name, s.cfg.Defaults.RecordTTL)
	if err != nil {
		s.recordAudit(r, database.ActionRecordCreate, database.StatusFailure, zone.Name,
			strings.TrimSpace(in.Name), strings.TrimSpace(in.Type), nil, in, err.Error())
		s.fail(w, r, err)
		return
	}

	if err := dnsvalidate.CheckConflicts(rec.Type, rec.Name, rrsetViews(zone.RRsets)); err != nil {
		s.recordAudit(r, database.ActionRecordCreate, database.StatusFailure, zone.Name,
			rec.Name, rec.Type, nil, rec, err.Error())
		s.fail(w, r, errConflict(err.Error()))
		return
	}

	target, _ := findRRSet(zone, rec.Name, rec.Type)
	var oldValue any
	records := []pdns.Record{}
	var comments []pdns.Comment
	if target != nil {
		oldValue = target
		records = append(records, target.Records...)
		comments = target.Comments
	}
	if hasContent(records, rec.Content) {
		msg := "такая запись уже существует"
		s.recordAudit(r, database.ActionRecordCreate, database.StatusFailure, zone.Name,
			rec.Name, rec.Type, oldValue, rec, msg)
		s.fail(w, r, errConflict(msg))
		return
	}
	records = append(records, pdns.Record{Content: rec.Content, Disabled: rec.Disabled})

	patch := pdns.RRSet{
		Name:       rec.Name,
		Type:       rec.Type,
		TTL:        rec.TTL,
		ChangeType: pdns.ChangeTypeReplace,
		Records:    records,
		Comments:   comments,
	}
	if err := s.pdns.PatchZone(r.Context(), zoneID, []pdns.RRSet{patch}); err != nil {
		s.recordAudit(r, database.ActionRecordCreate, database.StatusFailure, zone.Name,
			rec.Name, rec.Type, oldValue, patch, err.Error())
		s.failUpstream(w, r, err)
		return
	}

	s.recordAudit(r, database.ActionRecordCreate, database.StatusSuccess, zone.Name,
		rec.Name, rec.Type, oldValue, patch, "")
	writeJSON(w, http.StatusCreated, toRecordDTO(rec))
}

// HandleUpdateRecord изменяет существующую запись.
func (s *Server) HandleUpdateRecord(w http.ResponseWriter, r *http.Request) {
	zoneID, zone, err := s.loadZoneForWrite(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	var body struct {
		Old dnsvalidate.RecordInput `json:"old"`
		New dnsvalidate.RecordInput `json:"new"`
	}
	if !decodeBody(w, r, &body) {
		return
	}

	oldName, err := dnsvalidate.NormalizeRecordName(body.Old.Name, zone.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	oldType, err := dnsvalidate.NormalizeType(body.Old.Type)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	oldContent := strings.TrimSpace(body.Old.Content)

	target, _ := findRRSet(zone, oldName, oldType)
	if target == nil {
		s.fail(w, r, errNotFound("запись не найдена в зоне"))
		return
	}
	pos := indexOfContent(target.Records, oldContent)
	if pos < 0 {
		s.fail(w, r, errNotFound("запись с таким значением не найдена"))
		return
	}

	newRec, err := dnsvalidate.ValidateRecord(body.New, zone.Name, s.cfg.Defaults.RecordTTL)
	if err != nil {
		s.recordAudit(r, database.ActionRecordUpdate, database.StatusFailure, zone.Name,
			oldName, oldType, target, body.New, err.Error())
		s.fail(w, r, err)
		return
	}

	patches, err := s.buildUpdatePatches(zone, target, pos, oldName, oldType, newRec)
	if err != nil {
		s.recordAudit(r, database.ActionRecordUpdate, database.StatusFailure, zone.Name,
			oldName, oldType, target, newRec, err.Error())
		s.fail(w, r, err)
		return
	}
	if err := checkZoneInvariants(zone, patches); err != nil {
		s.recordAudit(r, database.ActionRecordUpdate, database.StatusFailure, zone.Name,
			oldName, oldType, target, newRec, err.Error())
		s.fail(w, r, err)
		return
	}

	if err := s.pdns.PatchZone(r.Context(), zoneID, patches); err != nil {
		s.recordAudit(r, database.ActionRecordUpdate, database.StatusFailure, zone.Name,
			oldName, oldType, target, patches, err.Error())
		s.failUpstream(w, r, err)
		return
	}

	s.recordAudit(r, database.ActionRecordUpdate, database.StatusSuccess, zone.Name,
		newRec.Name, newRec.Type, target, patches, "")
	writeJSON(w, http.StatusOK, toRecordDTO(newRec))
}

// buildUpdatePatches вычисляет RRSet-патчи для изменения записи.
func (s *Server) buildUpdatePatches(zone *pdns.Zone, target *pdns.RRSet, pos int,
	oldName, oldType string, newRec dnsvalidate.RecordInput) ([]pdns.RRSet, error) {

	sameSlot := strings.EqualFold(oldName, newRec.Name) && strings.EqualFold(oldType, newRec.Type)
	patches := make([]pdns.RRSet, 0, 2)

	if sameSlot {
		records := append([]pdns.Record{}, target.Records...)
		records[pos] = pdns.Record{Content: newRec.Content, Disabled: newRec.Disabled}
		if countContentOccurrences(records, newRec.Content) > 1 {
			return nil, errConflict("такая запись уже существует")
		}
		patches = append(patches, pdns.RRSet{
			Name:       newRec.Name,
			Type:       newRec.Type,
			TTL:        newRec.TTL,
			ChangeType: pdns.ChangeTypeReplace,
			Records:    records,
			Comments:   target.Comments,
		})
		return patches, nil
	}

	// Запись переезжает в другой RRSet: сначала убираем её из старого.
	remaining := make([]pdns.Record, 0, len(target.Records))
	for i, rec := range target.Records {
		if i == pos {
			continue
		}
		remaining = append(remaining, rec)
	}
	if len(remaining) == 0 {
		patches = append(patches, pdns.RRSet{
			Name:       oldName,
			Type:       oldType,
			ChangeType: pdns.ChangeTypeDelete,
		})
	} else {
		patches = append(patches, pdns.RRSet{
			Name:       oldName,
			Type:       oldType,
			TTL:        target.TTL,
			ChangeType: pdns.ChangeTypeReplace,
			Records:    remaining,
			Comments:   target.Comments,
		})
	}

	if err := dnsvalidate.CheckConflicts(newRec.Type, newRec.Name,
		rrsetViewsExcluding(zone.RRsets, oldName, oldType)); err != nil {
		return nil, errConflict(err.Error())
	}

	dest, _ := findRRSet(zone, newRec.Name, newRec.Type)
	records := []pdns.Record{}
	var comments []pdns.Comment
	if dest != nil {
		records = append(records, dest.Records...)
		comments = dest.Comments
	}
	if hasContent(records, newRec.Content) {
		return nil, errConflict("такая запись уже существует")
	}
	records = append(records, pdns.Record{Content: newRec.Content, Disabled: newRec.Disabled})
	patches = append(patches, pdns.RRSet{
		Name:       newRec.Name,
		Type:       newRec.Type,
		TTL:        newRec.TTL,
		ChangeType: pdns.ChangeTypeReplace,
		Records:    records,
		Comments:   comments,
	})
	return patches, nil
}

// HandleDeleteRecord удаляет запись из зоны.
func (s *Server) HandleDeleteRecord(w http.ResponseWriter, r *http.Request) {
	zoneID, zone, err := s.loadZoneForWrite(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	var body struct {
		Name    string `json:"name"`
		Type    string `json:"type"`
		Content string `json:"content"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	name, err := dnsvalidate.NormalizeRecordName(body.Name, zone.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	typ, err := dnsvalidate.NormalizeType(body.Type)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	content := strings.TrimSpace(body.Content)

	target, _ := findRRSet(zone, name, typ)
	if target == nil {
		s.fail(w, r, errNotFound("запись не найдена в зоне"))
		return
	}
	pos := indexOfContent(target.Records, content)
	if pos < 0 {
		s.fail(w, r, errNotFound("запись с таким значением не найдена"))
		return
	}

	remaining := make([]pdns.Record, 0, len(target.Records))
	for i, rec := range target.Records {
		if i == pos {
			continue
		}
		remaining = append(remaining, rec)
	}

	var patch pdns.RRSet
	if len(remaining) == 0 {
		patch = pdns.RRSet{Name: name, Type: typ, ChangeType: pdns.ChangeTypeDelete}
	} else {
		patch = pdns.RRSet{
			Name:       name,
			Type:       typ,
			TTL:        target.TTL,
			ChangeType: pdns.ChangeTypeReplace,
			Records:    remaining,
			Comments:   target.Comments,
		}
	}

	if err := checkZoneInvariants(zone, []pdns.RRSet{patch}); err != nil {
		s.recordAudit(r, database.ActionRecordDelete, database.StatusFailure, zone.Name,
			name, typ, target, nil, err.Error())
		s.fail(w, r, err)
		return
	}

	if err := s.pdns.PatchZone(r.Context(), zoneID, []pdns.RRSet{patch}); err != nil {
		s.recordAudit(r, database.ActionRecordDelete, database.StatusFailure, zone.Name,
			name, typ, target, nil, err.Error())
		s.failUpstream(w, r, err)
		return
	}

	s.recordAudit(r, database.ActionRecordDelete, database.StatusSuccess, zone.Name,
		name, typ, target, nil, "")
	w.WriteHeader(http.StatusNoContent)
}

// recordAudit пишет запись аудита по операции с записью.
func (s *Server) recordAudit(r *http.Request, action, status, zoneName, recName, recType string,
	oldValue, newValue any, details string) {

	in := auditInput{
		Action:   action,
		Status:   status,
		Zone:     strPtr(zoneName),
		OldValue: oldValue,
		NewValue: newValue,
		Details:  details,
	}
	if recName != "" {
		in.RecordName = strPtr(recName)
	}
	if recType != "" {
		in.RecordType = strPtr(recType)
	}
	s.audit(r, in)
}

// loadZoneForWrite загружает зону и проверяет, что в неё можно писать.
func (s *Server) loadZoneForWrite(r *http.Request) (string, *pdns.Zone, error) {
	zoneID, err := zoneIDFromURL(r)
	if err != nil {
		return "", nil, err
	}
	zone, err := s.pdns.GetZone(r.Context(), zoneID)
	if err != nil {
		return "", nil, errUpstream(err)
	}
	if strings.EqualFold(zone.Kind, "Slave") {
		return "", nil, errUnprocessable("зона является secondary (Slave): управление записями недоступно")
	}
	return zoneID, zone, nil
}

// checkZoneInvariants проверяет, что после применения патчей зона остаётся
// валидной: ровно одна SOA и хотя бы одна NS в вершине. Инвариант проверяется
// только если он был соблюдён до изменения: иначе уже сломанная зона (например,
// без apex-NS) блокировала бы любые операции, включая удаление посторонних
// записей.
func checkZoneInvariants(zone *pdns.Zone, patches []pdns.RRSet) error {
	type key struct{ name, typ string }

	apex := normalizeKey(zone.Name)
	countApex := func(rrsets []pdns.RRSet) (soa, ns int) {
		for _, rr := range rrsets {
			if normalizeKey(rr.Name) != apex {
				continue
			}
			switch strings.ToUpper(rr.Type) {
			case "SOA":
				soa += len(rr.Records)
			case "NS":
				ns += len(rr.Records)
			}
		}
		return soa, ns
	}

	beforeSOA, beforeNS := countApex(zone.RRsets)

	set := map[key]pdns.RRSet{}
	for _, rr := range zone.RRsets {
		set[key{normalizeKey(rr.Name), strings.ToUpper(rr.Type)}] = rr
	}
	for _, p := range patches {
		k := key{normalizeKey(p.Name), strings.ToUpper(p.Type)}
		if strings.EqualFold(p.ChangeType, pdns.ChangeTypeDelete) {
			delete(set, k)
			continue
		}
		set[k] = pdns.RRSet{Name: p.Name, Type: p.Type, TTL: p.TTL, Records: p.Records}
	}

	var after []pdns.RRSet
	for _, rr := range set {
		after = append(after, rr)
	}
	afterSOA, afterNS := countApex(after)

	if beforeSOA == 1 && afterSOA != 1 {
		return errUnprocessable("SOA-запись в вершине зоны обязательна и не может быть удалена или продублирована")
	}
	if beforeNS > 0 && afterNS < 1 {
		return errUnprocessable("в вершине зоны должна остаться хотя бы одна NS-запись")
	}
	return nil
}

func toRecordDTO(rec dnsvalidate.RecordInput) recordDTO {
	return recordDTO{
		Name:     rec.Name,
		Type:     rec.Type,
		TTL:      rec.TTL,
		Content:  rec.Content,
		Disabled: rec.Disabled,
	}
}

// findRRSet ищет набор записей по имени и типу (без учёта регистра).
func findRRSet(zone *pdns.Zone, name, typ string) (*pdns.RRSet, int) {
	want := normalizeKey(name)
	for i := range zone.RRsets {
		if normalizeKey(zone.RRsets[i].Name) == want && strings.EqualFold(zone.RRsets[i].Type, typ) {
			return &zone.RRsets[i], i
		}
	}
	return nil, -1
}

func normalizeKey(name string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), ".") + ".")
}

func indexOfContent(records []pdns.Record, content string) int {
	for i, rec := range records {
		if rec.Content == content {
			return i
		}
	}
	return -1
}

func hasContent(records []pdns.Record, content string) bool {
	return indexOfContent(records, content) >= 0
}

func countContentOccurrences(records []pdns.Record, content string) int {
	n := 0
	for _, rec := range records {
		if rec.Content == content {
			n++
		}
	}
	return n
}

// rrsetViews готовит представление RRSet для проверки конфликтов.
func rrsetViews(rrsets []pdns.RRSet) []dnsvalidate.RRSetView {
	out := make([]dnsvalidate.RRSetView, 0, len(rrsets))
	for _, rr := range rrsets {
		out = append(out, dnsvalidate.RRSetView{Name: rr.Name, Type: rr.Type})
	}
	return out
}

// rrsetViewsExcluding исключает изменяемый набор записей.
func rrsetViewsExcluding(rrsets []pdns.RRSet, name, typ string) []dnsvalidate.RRSetView {
	out := make([]dnsvalidate.RRSetView, 0, len(rrsets))
	for _, rr := range rrsets {
		if normalizeKey(rr.Name) == normalizeKey(name) && strings.EqualFold(rr.Type, typ) {
			continue
		}
		out = append(out, dnsvalidate.RRSetView{Name: rr.Name, Type: rr.Type})
	}
	return out
}
