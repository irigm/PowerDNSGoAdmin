package metrics

import (
	"strings"
	"testing"
)

func TestRegistryRendersPrometheusFormat(t *testing.T) {
	reg := New()
	reg.Declare("pdns_panel_http_requests_total", "HTTP-запросы", TypeCounter)
	reg.Declare("pdns_panel_sessions_active", "Активные сессии", TypeGauge)

	reg.Inc("pdns_panel_http_requests_total", map[string]string{"method": "GET", "status": "2xx"})
	reg.Inc("pdns_panel_http_requests_total", map[string]string{"method": "GET", "status": "2xx"})
	reg.Inc("pdns_panel_http_requests_total", map[string]string{"method": "POST", "status": "4xx"})
	reg.Set("pdns_panel_sessions_active", 3, nil)

	var b strings.Builder
	reg.WritePrometheus(&b)
	out := b.String()

	for _, want := range []string{
		"# HELP pdns_panel_http_requests_total HTTP-запросы",
		"# TYPE pdns_panel_http_requests_total counter",
		`pdns_panel_http_requests_total{method="GET",status="2xx"} 2`,
		`pdns_panel_http_requests_total{method="POST",status="4xx"} 1`,
		"# TYPE pdns_panel_sessions_active gauge",
		"pdns_panel_sessions_active{} 3",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("rendered output must contain %q:\n%s", want, out)
		}
	}

	// Метки должны быть отсортированы, чтобы серии не дублировались.
	if strings.Index(out, `method="GET"`) > strings.Index(out, `method="POST"`) {
		t.Fatalf("series must be sorted by labels:\n%s", out)
	}
}

func TestRegistryEscapesLabelValues(t *testing.T) {
	reg := New()
	reg.Inc("pdns_panel_test_total", map[string]string{"path": `/api/zones/"quote"`})
	var b strings.Builder
	reg.WritePrometheus(&b)
	out := b.String()

	if !strings.Contains(out, `path="/api/zones/\"quote\""`) {
		t.Fatalf("label value must be escaped:\n%s", out)
	}
	if strings.Count(out, "pdns_panel_test_total{") != 1 {
		t.Fatalf("unexpected series count:\n%s", out)
	}
}

func TestRegistryRendersDeclaredButEmptyMetric(t *testing.T) {
	reg := New()
	reg.Declare("pdns_panel_empty_total", "Пустая метрика", TypeCounter)
	var b strings.Builder
	reg.WritePrometheus(&b)
	if strings.Contains(b.String(), "pdns_panel_empty_total{") {
		t.Fatalf("metric without series must not be rendered:\n%s", b.String())
	}
}

func TestRegistryRendersUndeclaredMetric(t *testing.T) {
	reg := New()
	reg.Add("pdns_panel_build_info", 1, map[string]string{"version": "1.3.0"})
	var b strings.Builder
	reg.WritePrometheus(&b)
	out := b.String()
	if !strings.Contains(out, "# TYPE pdns_panel_build_info gauge") {
		t.Fatalf("undeclared metric must be exported as gauge:\n%s", out)
	}
	if !strings.Contains(out, `pdns_panel_build_info{version="1.3.0"} 1`) {
		t.Fatalf("labels must be rendered:\n%s", out)
	}
}
