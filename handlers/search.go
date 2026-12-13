package handlers

import (
	"net/http"
	"strings"
)

// maxSearchResults — верхняя граница результатов поиска.
const maxSearchResults = 100

// HandleSearch выполняет глобальный поиск по данным PowerDNS.
//
// Замечание: фильтрация результатов по правам пользователя появится вместе с
// per-zone ACL (фаза P1); сейчас поиск доступен всем аутентифицированным.
func (s *Server) HandleSearch(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(query) < 2 {
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}, "truncated": false})
		return
	}

	caps := s.capabilities(r.Context())
	if !s.requireFeature(w, r, caps.Search, "Глобальный поиск") {
		return
	}

	limit := atoiDefault(r.URL.Query().Get("max"), 25)
	if limit < 1 {
		limit = 1
	}
	if limit > maxSearchResults {
		limit = maxSearchResults
	}

	// PowerDNS ищет по маске и без подстановочных знаков находит только полное
	// совпадение имени (проверено на 4.8.3: «mesh» → 0, «*mesh*» → 6). Поэтому
	// оборачиваем запрос, если пользователь не задал маску сам.
	term := query
	if !strings.ContainsAny(term, "*?") {
		term = "*" + term + "*"
	}

	raw, err := s.pdns.SearchData(r.Context(), term, "", limit)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}

	items := make([]map[string]any, 0, len(raw))
	for _, entry := range raw {
		item := map[string]any{}
		for _, field := range []string{"object_type", "name", "type", "content", "zone", "zone_id", "kind"} {
			if value, ok := entry[field]; ok && value != nil {
				item[field] = value
			}
		}
		if _, ok := item["object_type"]; !ok {
			continue
		}
		items = append(items, item)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items":     items,
		"truncated": len(raw) >= limit,
	})
}
