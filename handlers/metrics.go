package handlers

import (
	"crypto/subtle"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"pdns-panel/database"
	"pdns-panel/metrics"
)

// metricsRegistry создаёт реестр и объявляет метрики.
func metricsRegistry(version string) *metrics.Registry {
	reg := metrics.New()
	reg.Declare("pdns_panel_build_info", "Версия панели (всегда 1)", metrics.TypeGauge)
	reg.Declare("pdns_panel_http_requests_total", "HTTP-запросы панели", metrics.TypeCounter)
	reg.Declare("pdns_panel_http_request_duration_seconds_total", "Суммарное время обработки HTTP-запросов, секунды", metrics.TypeCounter)
	reg.Declare("pdns_panel_pdns_requests_total", "Запросы к PowerDNS API", metrics.TypeCounter)
	reg.Declare("pdns_panel_pdns_request_duration_seconds_total", "Суммарное время запросов к PowerDNS, секунды", metrics.TypeCounter)
	reg.Declare("pdns_panel_auth_logins_total", "Попытки входа в панель", metrics.TypeCounter)
	reg.Declare("pdns_panel_audit_entries_total", "Записи, добавленные в журнал аудита", metrics.TypeCounter)
	reg.Declare("pdns_panel_sessions_active", "Активные сессии пользователей", metrics.TypeGauge)
	reg.Set("pdns_panel_build_info", 1, map[string]string{"version": version})
	return reg
}

// MetricsMiddleware собирает метрики HTTP-запросов.
func MetricsMiddleware(reg *metrics.Registry) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			started := time.Now()
			rec := &metricsRecorder{ResponseWriter: w}
			next.ServeHTTP(rec, r)

			status := rec.status
			if status == 0 {
				status = http.StatusOK
			}
			// Шаблон маршрута доступен только после обработки запроса.
			pattern := "unmatched"
			if ctx := chi.RouteContext(r.Context()); ctx != nil && ctx.RoutePattern() != "" {
				pattern = strings.TrimSuffix(ctx.RoutePattern(), "/")
				if pattern == "" {
					pattern = "/"
				}
			}
			labels := map[string]string{
				"method": r.Method,
				"path":   pattern,
				"status": statusClass(status),
			}
			reg.Inc("pdns_panel_http_requests_total", labels)
			reg.Add("pdns_panel_http_request_duration_seconds_total", time.Since(started).Seconds(), map[string]string{
				"method": r.Method,
				"path":   pattern,
			})
		})
	}
}

// metricsRecorder запоминает код ответа.
type metricsRecorder struct {
	http.ResponseWriter
	status int
}

func (m *metricsRecorder) WriteHeader(code int) {
	if m.status == 0 {
		m.status = code
	}
	m.ResponseWriter.WriteHeader(code)
}

func (m *metricsRecorder) Write(b []byte) (int, error) {
	if m.status == 0 {
		m.status = http.StatusOK
	}
	return m.ResponseWriter.Write(b)
}

// statusClass группирует коды, чтобы не плодить метки.
func statusClass(status int) string {
	switch {
	case status >= 500:
		return "5xx"
	case status >= 400:
		return "4xx"
	case status >= 300:
		return "3xx"
	default:
		return "2xx"
	}
}

// HandleMetrics отдаёт метрики в формате Prometheus.
func (s *Server) HandleMetrics(w http.ResponseWriter, r *http.Request) {
	if token := strings.TrimSpace(s.cfg.Metrics.Token); token != "" {
		provided := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if provided == "" {
			provided = strings.TrimSpace(r.URL.Query().Get("token"))
		}
		if subtle.ConstantTimeCompare([]byte(provided), []byte(token)) != 1 {
			writeErr(w, http.StatusUnauthorized, "требуется токен метрик", nil)
			return
		}
	}

	if count, err := database.CountActiveSessions(s.db); err == nil {
		s.metrics.Set("pdns_panel_sessions_active", float64(count), nil)
	}

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	s.metrics.WritePrometheus(w)
}
