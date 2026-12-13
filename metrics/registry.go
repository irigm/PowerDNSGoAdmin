// Package metrics — минимальный реестр метрик в формате Prometheus
// (text exposition format 0.0.4) без внешних зависимостей.
package metrics

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
)

// Виды метрик.
const (
	TypeCounter = "counter"
	TypeGauge   = "gauge"
)

// Registry хранит значения метрик и их описания.
type Registry struct {
	mu       sync.Mutex
	values   map[string]float64
	defs     map[string]metricDef
	order    []string
	declared []string
}

type metricDef struct {
	help string
	typ  string
}

// New создаёт пустой реестр.
func New() *Registry {
	return &Registry{
		values: make(map[string]float64),
		defs:   make(map[string]metricDef),
	}
}

// Declare объявляет метрику (HELP и TYPE). Повторный вызов игнорируется.
func (r *Registry) Declare(name, help, typ string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.defs[name]; !ok {
		r.defs[name] = metricDef{help: help, typ: typ}
		r.declared = append(r.declared, name)
	}
}

// Inc увеличивает счётчик на единицу.
func (r *Registry) Inc(name string, labels map[string]string) {
	r.Add(name, 1, labels)
}

// Add увеличивает значение на delta (для счётчиков) или сумм.
func (r *Registry) Add(name string, delta float64, labels map[string]string) {
	key := seriesKey(name, labels)
	r.mu.Lock()
	r.values[key] += delta
	r.mu.Unlock()
}

// Set устанавливает значение (для gauge).
func (r *Registry) Set(name string, value float64, labels map[string]string) {
	key := seriesKey(name, labels)
	r.mu.Lock()
	r.values[key] = value
	r.mu.Unlock()
}

// WritePrometheus выгружает метрики в формате Prometheus.
func (r *Registry) WritePrometheus(w io.Writer) {
	type series struct {
		key    string
		value  float64
		name   string
		labels string
	}

	r.mu.Lock()
	items := make([]series, 0, len(r.values))
	for key, value := range r.values {
		name, labels := splitSeriesKey(key)
		items = append(items, series{key: key, value: value, name: name, labels: labels})
	}
	declared := append([]string{}, r.declared...)
	defs := make(map[string]metricDef, len(r.defs))
	for k, v := range r.defs {
		defs[k] = v
	}
	r.mu.Unlock()

	sort.Slice(items, func(i, j int) bool { return items[i].key < items[j].key })

	// Метрики без объявления тоже выгружаем (TYPE по умолчанию — gauge).
	names := map[string]bool{}
	for _, item := range items {
		names[item.name] = true
	}
	for name := range names {
		if _, ok := defs[name]; !ok {
			declared = append(declared, name)
			defs[name] = metricDef{help: name, typ: TypeGauge}
		}
	}
	sort.Strings(declared)

	for _, name := range declared {
		if !names[name] {
			continue
		}
		def := defs[name]
		fmt.Fprintf(w, "# HELP %s %s\n", name, def.help)
		fmt.Fprintf(w, "# TYPE %s %s\n", name, def.typ)
		for _, item := range items {
			if item.name != name {
				continue
			}
			fmt.Fprintf(w, "%s%s %s\n", item.name, item.labels, formatValue(item.value))
		}
	}
}

// seriesKey собирает ключ вида name{k="v"} с отсортированными метками.
func seriesKey(name string, labels map[string]string) string {
	if len(labels) == 0 {
		return name + "{}"
	}
	keys := make([]string, 0, len(labels))
	for key := range labels {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	var b strings.Builder
	b.WriteString(name)
	b.WriteString("{")
	for i, key := range keys {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, "%s=\"%s\"", key, escapeLabel(labels[key]))
	}
	b.WriteString("}")
	return b.String()
}

// splitSeriesKey разбивает ключ обратно на имя и строку меток.
func splitSeriesKey(key string) (string, string) {
	if i := strings.IndexByte(key, '{'); i >= 0 {
		return key[:i], key[i:]
	}
	return key, ""
}

func escapeLabel(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, "\n", `\n`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	return value
}

func formatValue(value float64) string {
	if value == float64(int64(value)) {
		return fmt.Sprintf("%d", int64(value))
	}
	return fmt.Sprintf("%g", value)
}
