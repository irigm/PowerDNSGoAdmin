// Package pdns — типизированный клиент HTTP API PowerDNS Authoritative.
//
// X-API-Key хранится только здесь и никогда не попадает в логи или ответы панели.
package pdns

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Типы изменений RRSet, которые использует панель. EXTEND/PRUNE не применяются,
// так как требуют PowerDNS >= 4.9.12/5.0.2.
const (
	ChangeTypeReplace = "REPLACE"
	ChangeTypeDelete  = "DELETE"
)

// maxResponseBytes ограничивает размер читаемого ответа PowerDNS.
const maxResponseBytes = 32 << 20

// Record — одна запись внутри RRSet.
type Record struct {
	Content  string `json:"content"`
	Disabled bool   `json:"disabled"`
}

// Comment — комментарий к RRSet.
type Comment struct {
	Content string `json:"content"`
	Account string `json:"account,omitempty"`
}

// RRSet — набор записей с одинаковыми именем и типом.
type RRSet struct {
	Name       string    `json:"name"`
	Type       string    `json:"type"`
	TTL        int       `json:"ttl"`
	ChangeType string    `json:"changetype,omitempty"`
	Records    []Record  `json:"records,omitempty"`
	Comments   []Comment `json:"comments,omitempty"`
}

// Zone — зона PowerDNS.
type Zone struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Kind           string   `json:"kind"`
	Account        string   `json:"account"`
	Serial         uint32   `json:"serial"`
	EditedSerial   uint32   `json:"edited_serial"`
	NotifiedSerial uint32   `json:"notified_serial"`
	LastCheck      uint32   `json:"last_check"`
	Masters        []string `json:"masters"`
	DNSSEC         bool     `json:"dnssec"`
	NSEC3Param     string   `json:"nsec3param"`
	NSEC3Narrow    bool     `json:"nsec3narrow"`
	SoaEdit        string   `json:"soa_edit"`
	SoaEditAPI     string   `json:"soa_edit_api"`
	APIRectify     bool     `json:"api_rectify"`
	Catalog        string   `json:"catalog"`
	RecordCount    int      `json:"record_count"`
	RRsets         []RRSet  `json:"rrsets"`
	URL            string   `json:"url"`
}

// Server — объект сервера PowerDNS.
type Server struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	DaemonType string `json:"daemon_type"`
	Version    string `json:"version"`
	URL        string `json:"url"`
}

// ZoneCreateRequest — тело POST /zones. Zone — текст зоны в формате AXFR
// (используется для импорта); serial/notified_serial не отправляются никогда.
type ZoneCreateRequest struct {
	Name        string   `json:"name"`
	Kind        string   `json:"kind"`
	Masters     []string `json:"masters"`
	Nameservers []string `json:"nameservers,omitempty"`
	Zone        string   `json:"zone,omitempty"`
	SoaEditAPI  string   `json:"soa_edit_api,omitempty"`
}

// ZoneUpdateRequest — тело PUT /zones/{id}. serial/notified_serial не
// отправляются никогда.
type ZoneUpdateRequest struct {
	Kind       *string   `json:"kind,omitempty"`
	Masters    *[]string `json:"masters,omitempty"`
	Account    *string   `json:"account,omitempty"`
	SoaEdit    *string   `json:"soa_edit,omitempty"`
	SoaEditAPI *string   `json:"soa_edit_api,omitempty"`
	APIRectify *bool     `json:"api_rectify,omitempty"`
	DNSSEC     *bool     `json:"dnssec,omitempty"`
}

// PatchRequest — тело PATCH /zones/{id}.
type PatchRequest struct {
	RRsets []RRSet `json:"rrsets"`
}

// Error — ошибка HTTP-ответа PowerDNS.
type Error struct {
	StatusCode int
	Body       string
	Message    string
}

func (e *Error) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("powerdns: HTTP %d: %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("powerdns: HTTP %d", e.StatusCode)
}

// StatusCode возвращает код ответа PowerDNS (0 для сетевых ошибок).
func StatusCode(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.StatusCode
	}
	return 0
}

// IsNotFound сообщает, что объект отсутствует в PowerDNS.
func IsNotFound(err error) bool { return StatusCode(err) == http.StatusNotFound }

type networkError struct{ err error }

func (e *networkError) Error() string { return "powerdns: " + e.err.Error() }
func (e *networkError) Unwrap() error { return e.err }

// IsNetworkError сообщает, что запрос не дошёл до PowerDNS.
func IsNetworkError(err error) bool {
	var e *networkError
	return errors.As(err, &e)
}

// Client — клиент PowerDNS API.
type Client struct {
	baseURL  string
	apiKey   string
	serverID string
	http     *http.Client

	obsMu    sync.RWMutex
	observer Observer
}

// Observer вызывается по завершении каждого запроса к PowerDNS
// (operation — нормализованный шаблон, status — HTTP-код или 0 при сетевой ошибке).
type Observer func(operation string, status int, d time.Duration)

// SetObserver устанавливает наблюдателя (используется для метрик).
func (c *Client) SetObserver(fn Observer) {
	c.obsMu.Lock()
	c.observer = fn
	c.obsMu.Unlock()
}

func (c *Client) report(operation string, status int, started time.Time) {
	c.obsMu.RLock()
	fn := c.observer
	c.obsMu.RUnlock()
	if fn != nil {
		fn(operation, status, time.Since(started))
	}
}

// pathKeywords — сегменты пути, которые остаются в шаблоне метрики;
// идентификаторы зон и ключей заменяются на {}.
var pathKeywords = map[string]bool{
	"zones": true, "records": true, "cryptokeys": true, "dnssec": true, "keys": true,
	"metadata": true, "notify": true, "axfr-retrieve": true, "rectify": true,
	"export": true, "import": true, "bulk": true, "apply-template": true,
	"comments": true, "tsigkeys": true, "autoprimaries": true, "statistics": true,
	"config": true, "cache": true, "flush": true, "search-data": true,
}

// normalizePath превращает путь запроса в низкокардинальный шаблон.
func normalizePath(path string) string {
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path = path[:i]
	}
	parts := strings.Split(path, "/")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		if pathKeywords[part] {
			out = append(out, part)
			continue
		}
		out = append(out, "{}")
	}
	return "/" + strings.Join(out, "/")
}

// New создаёт клиент. baseURL — например http://127.0.0.1:8081.
func New(baseURL, apiKey, serverID string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &Client{
		baseURL:  strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		apiKey:   apiKey,
		serverID: serverID,
		http:     &http.Client{Timeout: timeout},
	}
}

func (c *Client) endpoint(path string) string {
	return c.baseURL + "/api/v1/servers/" + url.PathEscape(c.serverID) + path
}

// ListZones возвращает все зоны сервера.
func (c *Client) ListZones(ctx context.Context) ([]Zone, error) {
	var zones []Zone
	if err := c.do(ctx, http.MethodGet, "/zones", nil, &zones); err != nil {
		return nil, err
	}
	if zones == nil {
		zones = []Zone{}
	}
	return zones, nil
}

// GetZone возвращает зону вместе со всеми RRSet.
func (c *Client) GetZone(ctx context.Context, zoneID string) (*Zone, error) {
	var zone Zone
	if err := c.do(ctx, http.MethodGet, "/zones/"+url.PathEscape(zoneID), nil, &zone); err != nil {
		return nil, err
	}
	return &zone, nil
}

// GetZoneRecordCount возвращает число записей зоны.
//
// Поле record_count в ответе PowerDNS появилось только в новых версиях
// (на 4.8.x его нет вовсе), поэтому при отсутствии поля считаем записи
// по rrsets — это даёт то же число, что видит пользователь в таблице.
func (c *Client) GetZoneRecordCount(ctx context.Context, zoneID string) (int, error) {
	var zone Zone
	if err := c.do(ctx, http.MethodGet, "/zones/"+url.PathEscape(zoneID)+"?record_count=true", nil, &zone); err != nil {
		return 0, err
	}
	if len(zone.RRsets) > 0 {
		n := 0
		for _, rr := range zone.RRsets {
			n += len(rr.Records)
		}
		return n, nil
	}
	if zone.RecordCount > 0 {
		return zone.RecordCount, nil
	}
	return 0, nil
}

// CreateZone создаёт зону.
func (c *Client) CreateZone(ctx context.Context, req ZoneCreateRequest) (*Zone, error) {
	if req.SoaEditAPI == "" {
		req.SoaEditAPI = "DEFAULT"
	}
	if req.Masters == nil {
		req.Masters = []string{}
	}
	var zone Zone
	if err := c.do(ctx, http.MethodPost, "/zones", req, &zone); err != nil {
		return nil, err
	}
	return &zone, nil
}

// UpdateZone меняет метаданные зоны и возвращает её актуальное состояние.
func (c *Client) UpdateZone(ctx context.Context, zoneID string, req ZoneUpdateRequest) (*Zone, error) {
	if err := c.do(ctx, http.MethodPut, "/zones/"+url.PathEscape(zoneID), req, nil); err != nil {
		return nil, err
	}
	return c.GetZone(ctx, zoneID)
}

// DeleteZone удаляет зону.
func (c *Client) DeleteZone(ctx context.Context, zoneID string) error {
	return c.do(ctx, http.MethodDelete, "/zones/"+url.PathEscape(zoneID), nil, nil)
}

// PatchZone применяет изменения RRSet.
func (c *Client) PatchZone(ctx context.Context, zoneID string, rrsets []RRSet) error {
	if len(rrsets) == 0 {
		return nil
	}
	return c.do(ctx, http.MethodPatch, "/zones/"+url.PathEscape(zoneID), PatchRequest{RRsets: rrsets}, nil)
}

// NotifyZone отправляет DNS NOTIFY подчинённым серверам.
func (c *Client) NotifyZone(ctx context.Context, zoneID string) error {
	return c.do(ctx, http.MethodPut, "/zones/"+url.PathEscape(zoneID)+"/notify", nil, nil)
}

// RetrieveAXFR инициирует получение slave-зоны с мастера.
func (c *Client) RetrieveAXFR(ctx context.Context, zoneID string, primary string) error {
	var body any
	if strings.TrimSpace(primary) != "" {
		body = map[string]string{"primary": primary}
	}
	return c.do(ctx, http.MethodPut, "/zones/"+url.PathEscape(zoneID)+"/axfr-retrieve", body, nil)
}

// ServerInfo возвращает информацию о сервере PowerDNS (используется health-пробой).
func (c *Client) ServerInfo(ctx context.Context) (*Server, error) {
	var s Server
	if err := c.do(ctx, http.MethodGet, "", nil, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// SearchData выполняет глобальный поиск (см. extra.go для полной версии).
// Здесь оставлен только тип ответа, реализация — в extra.go.

// do выполняет запрос с одним повтором для GET при сетевой ошибке.
func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	err := c.doOnce(ctx, method, path, body, out)
	if err != nil && method == http.MethodGet && IsNetworkError(err) && ctx.Err() == nil {
		return c.doOnce(ctx, method, path, body, out)
	}
	return err
}

func (c *Client) doOnce(ctx context.Context, method, path string, body any, out any) error {
	started := time.Now()
	operation := method + " " + normalizePath(path)
	status := 0
	defer func() { c.report(operation, status, started) }()

	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("powerdns: marshal request: %w", err)
		}
		reader = bytes.NewReader(payload)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.endpoint(path), reader)
	if err != nil {
		return fmt.Errorf("powerdns: build request: %w", err)
	}
	req.Header.Set("X-API-Key", c.apiKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return &networkError{err: err}
	}
	status = resp.StatusCode
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return &networkError{err: err}
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &Error{
			StatusCode: resp.StatusCode,
			Body:       string(data),
			Message:    extractMessage(data),
		}
	}

	if out == nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("powerdns: decode response: %w", err)
	}
	return nil
}

// extractMessage достаёт человекочитаемый текст ошибки из тела ответа PDNS.
func extractMessage(data []byte) string {
	var payload struct {
		Error  string   `json:"error"`
		Errors []string `json:"errors"`
	}
	if err := json.Unmarshal(data, &payload); err == nil {
		parts := make([]string, 0, 2)
		if payload.Error != "" {
			parts = append(parts, payload.Error)
		}
		for _, e := range payload.Errors {
			if e != "" {
				parts = append(parts, e)
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, "; ")
		}
	}
	text := strings.TrimSpace(string(data))
	if len(text) > 500 {
		text = text[:500]
	}
	return text
}
