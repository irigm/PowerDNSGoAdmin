package handlers

import (
	"net/http"
	"strings"

	"pdns-panel/database"
	"pdns-panel/dnsvalidate"
	"pdns-panel/pdns"
)

// maxCommentLength — предел длины одного комментария.
const maxCommentLength = 1000

// HandleSetComments заменяет комментарии RRSet целиком.
func (s *Server) HandleSetComments(w http.ResponseWriter, r *http.Request) {
	zoneID, zone, err := s.loadZoneForWrite(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var body struct {
		Name     string         `json:"name"`
		Type     string         `json:"type"`
		Comments []pdns.Comment `json:"comments"`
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

	comments := make([]pdns.Comment, 0, len(body.Comments))
	for _, comment := range body.Comments {
		content := strings.TrimSpace(comment.Content)
		if content == "" {
			s.recordAudit(r, database.ActionCommentUpdate, database.StatusFailure, zone.Name,
				name, typ, nil, nil, "пустой текст комментария")
			s.fail(w, r, errUnprocessable("текст комментария не может быть пустым"))
			return
		}
		if len(content) > maxCommentLength {
			s.recordAudit(r, database.ActionCommentUpdate, database.StatusFailure, zone.Name,
				name, typ, nil, nil, "комментарий слишком длинный")
			s.fail(w, r, errUnprocessable("комментарий слишком длинный (максимум 1000 символов)"))
			return
		}
		comments = append(comments, pdns.Comment{
			Content: content,
			Account: strings.TrimSpace(comment.Account),
		})
	}

	// Комментарии привязываются к существующему набору записей.
	target, _ := findRRSet(zone, name, typ)
	if target == nil {
		s.fail(w, r, errNotFound("в зоне нет записей "+typ+" с именем "+name))
		return
	}

	patch := pdns.RRSet{
		Name:       name,
		Type:       typ,
		TTL:        target.TTL,
		ChangeType: pdns.ChangeTypeReplace,
		Records:    append([]pdns.Record{}, target.Records...),
		Comments:   comments,
	}
	if err := s.pdns.PatchZone(r.Context(), zoneID, []pdns.RRSet{patch}); err != nil {
		s.recordAudit(r, database.ActionCommentUpdate, database.StatusFailure, zone.Name,
			name, typ, target.Comments, comments, err.Error())
		s.failUpstream(w, r, err)
		return
	}

	s.recordAudit(r, database.ActionCommentUpdate, database.StatusSuccess, zone.Name,
		name, typ, target.Comments, comments, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"name":     name,
		"type":     typ,
		"comments": comments,
	})
}

// flattenComments разворачивает комментарии всех RRSet в плоский список.
func flattenComments(zone *pdns.Zone) []map[string]any {
	out := make([]map[string]any, 0)
	for _, rr := range zone.RRsets {
		for _, comment := range rr.Comments {
			out = append(out, map[string]any{
				"name":    rr.Name,
				"type":    rr.Type,
				"content": comment.Content,
				"account": comment.Account,
			})
		}
	}
	return out
}
