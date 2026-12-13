package handlers

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"pdns-panel/database"
	"pdns-panel/dnsvalidate"
)

// statHighlightKeys сопоставляет имена статистик PowerDNS с полями ответа.
// Имена проверены на реальном PowerDNS 4.8.3 и на 4.9.x.
var statHighlightKeys = map[string]string{
	"uptime":              "uptime",
	"latency":             "latency",
	"qsize":               "qsize", // новые версии
	"qsize-q":             "qsize", // 4.x
	"xfr-queue":           "xfr_queue",
	"udp-queries":         "udp_queries",
	"tcp-queries":         "tcp_queries",
	"udp-answers":         "udp_answers",
	"tcp-answers":         "tcp_answers",
	"servfail-packets":    "servfail",
	"nxdomain-packets":    "nxdomain",
	"noerror-packets":     "noerror",
	"unauth-packets":      "unauth",
	"recursing-questions": "recursing",
	"recursing-answers":   "recursing_answers",
	"corrupt-packets":     "corrupt_packets",
	"timedout-packets":    "timedout_packets",
	"real-memory-usage":   "memory",
	"packetcache-size":    "packetcache_size",
	"query-cache-size":    "querycache_size",
	"zone-cache-size":     "zonecache_size",
	"security-status":     "security_status",

	// Если версия отдаёт готовый процент — забираем его как есть.
	"packetcache-hitrate": "packetcache_hitrate",
	"querycache-hitrate":  "querycache_hitrate",
	"query-cache-hitrate": "querycache_hitrate",
}

// HandleServerInfo возвращает сведения о подключённом PowerDNS.
func (s *Server) HandleServerInfo(w http.ResponseWriter, r *http.Request) {
	info, err := s.pdns.ServerInfo(r.Context())
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":          info.ID,
		"version":     info.Version,
		"daemon_type": info.DaemonType,
		"url":         s.cfg.PowerDNS.APIURL,
	})
}

// HandleServerStatistics отдаёт нормализованную статистику PowerDNS.
func (s *Server) HandleServerStatistics(w http.ResponseWriter, r *http.Request) {
	caps := s.capabilities(r.Context())
	if !s.requireFeature(w, r, caps.Statistics, "Мониторинг") {
		return
	}
	includeRings := r.URL.Query().Get("rings") == "true"

	items, err := s.pdns.Statistics(r.Context(), includeRings)
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}

	highlight := map[string]float64{}
	queriesByType := make([]map[string]any, 0, 8)
	flat := make([]map[string]string, 0, len(items))
	maps := make([]map[string]any, 0, 4)
	rings := make([]map[string]any, 0, 4)

	for _, item := range items {
		switch {
		case strings.Contains(item.Type, "Ring"):
			var entries []map[string]any
			if err := json.Unmarshal(item.Value, &entries); err == nil {
				rings = append(rings, map[string]any{
					"name":    item.Name,
					"size":    len(entries),
					"entries": entries,
				})
			}

		case strings.Contains(item.Type, "Map"):
			// response-by-qtype / response-by-rcode / response-sizes.
			entries := parseMapStatistic(item.Value)
			maps = append(maps, map[string]any{"name": item.Name, "entries": entries})
			if item.Name == "response-by-qtype" {
				for _, entry := range entries {
					count, ok := toFloat(entry["value"])
					if !ok || count <= 0 {
						continue
					}
					queriesByType = append(queriesByType, map[string]any{
						"type":  fmt.Sprint(entry["name"]),
						"count": count,
					})
				}
			}

		default:
			text := scalarStatistic(item.Value)
			flat = append(flat, map[string]string{"name": item.Name, "value": text})
			if field, ok := statHighlightKeys[item.Name]; ok {
				if value, err := strconv.ParseFloat(text, 64); err == nil {
					highlight[field] = round2(value)
				}
			}
		}
	}

	// В 4.x готового hitrate нет — считаем из hit/miss.
	deriveHitrate(highlight, flat, "packetcache", "packetcache_hitrate")
	deriveHitrate(highlight, flat, "query-cache", "querycache_hitrate")
	deriveHitrate(highlight, flat, "zone-cache", "zonecache_hitrate")

	sort.SliceStable(queriesByType, func(i, j int) bool {
		return queriesByType[i]["count"].(float64) > queriesByType[j]["count"].(float64)
	})
	sort.SliceStable(flat, func(i, j int) bool { return flat[i]["name"] < flat[j]["name"] })

	writeJSON(w, http.StatusOK, map[string]any{
		"updated_at":      time.Now().UTC().Format(time.RFC3339),
		"highlight":       highlight,
		"queries_by_type": queriesByType,
		"items":           flat,
		"maps":            maps,
		"rings":           rings,
	})
}

// parseMapStatistic разбирает MapStatisticItem (массив {name, value}).
func parseMapStatistic(raw json.RawMessage) []map[string]any {
	var list []map[string]any
	if err := json.Unmarshal(raw, &list); err == nil {
		return list
	}
	// На случай объекта вида {"A": 1}.
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err == nil {
		out := make([]map[string]any, 0, len(obj))
		for name, value := range obj {
			out = append(out, map[string]any{"name": name, "value": value})
		}
		sort.SliceStable(out, func(i, j int) bool {
			return fmt.Sprint(out[i]["name"]) < fmt.Sprint(out[j]["name"])
		})
		return out
	}
	return []map[string]any{}
}

// scalarStatistic приводит значение скалярной статистики к строке.
func scalarStatistic(raw json.RawMessage) string {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}
	return strings.Trim(strings.TrimSpace(string(raw)), `"`)
}

// toFloat приводит значение статистики к числу.
func toFloat(v any) (float64, bool) {
	switch value := v.(type) {
	case float64:
		return value, true
	case string:
		parsed, err := strconv.ParseFloat(value, 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

// deriveHitrate вычисляет процент попаданий из <prefix>-hit / <prefix>-miss.
func deriveHitrate(highlight map[string]float64, flat []map[string]string, statPrefix, field string) {
	if _, ok := highlight[field]; ok {
		return
	}
	values := map[string]float64{}
	for _, item := range flat {
		if strings.HasPrefix(item["name"], statPrefix+"-") {
			if v, err := strconv.ParseFloat(item["value"], 64); err == nil {
				values[strings.TrimPrefix(item["name"], statPrefix+"-")] = v
			}
		}
	}
	hit, miss := values["hit"], values["miss"]
	if total := hit + miss; total > 0 {
		highlight[field] = round2(hit / total * 100)
	}
}

// round2 округляет до двух знаков: проценты не должны показывать длинную дробь.
func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// HandleServerConfig отдаёт конфигурацию PowerDNS (без секретов).
func (s *Server) HandleServerConfig(w http.ResponseWriter, r *http.Request) {
	caps := s.capabilities(r.Context())
	if !s.requireFeature(w, r, caps.Config, "Конфигурация сервера") {
		return
	}
	settings, err := s.pdns.Config(r.Context())
	if err != nil {
		s.failUpstream(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(settings))
	for _, item := range settings {
		name := strings.ToLower(item.Name)
		if strings.Contains(name, "api-key") || strings.Contains(name, "api_key") ||
			strings.Contains(name, "webserver-password") {
			continue
		}
		var value any
		if err := json.Unmarshal(item.Value, &value); err != nil {
			value = string(item.Value)
		}
		out = append(out, map[string]any{"name": item.Name, "type": item.Type, "value": value})
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": out})
}

// HandleCacheFlush очищает кэш PowerDNS.
func (s *Server) HandleCacheFlush(w http.ResponseWriter, r *http.Request) {
	caps := s.capabilities(r.Context())
	if !s.requireFeature(w, r, caps.CacheFlush, "Очистка кэша") {
		return
	}
	var body struct {
		Domain string `json:"domain"`
	}
	if r.ContentLength != 0 {
		if !decodeBody(w, r, &body) {
			return
		}
	}
	domain := strings.TrimSpace(body.Domain)
	if domain != "" {
		if normalized, err := dnsvalidate.NormalizeZoneName(domain); err == nil {
			domain = normalized
		}
	}
	if err := s.pdns.FlushCache(r.Context(), domain); err != nil {
		s.audit(r, auditInput{Action: database.ActionCacheFlush, Status: database.StatusFailure,
			Details: err.Error()})
		s.failUpstream(w, r, err)
		return
	}
	details := "весь кэш"
	if domain != "" {
		details = "домен " + domain
	}
	s.audit(r, auditInput{Action: database.ActionCacheFlush, Details: details})
	w.WriteHeader(http.StatusNoContent)
}
