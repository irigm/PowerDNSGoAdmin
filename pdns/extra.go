package pdns

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------------------
// DNSSEC: cryptokeys
// ---------------------------------------------------------------------------

// CryptoKey — DNSSEC-ключ зоны. PrivateKey намеренно отсутствует: панель
// никогда не отдаёт и не логирует закрытые ключи.
type CryptoKey struct {
	ID        int      `json:"id"`
	Type      string   `json:"type,omitempty"`
	KeyType   string   `json:"keytype"`
	Active    bool     `json:"active"`
	Published *bool    `json:"published"` // nil на PowerDNS < 4.9
	DNSKEY    string   `json:"dnskey"`
	DS        []string `json:"ds"`
	CDS       []string `json:"cds"`
	Algorithm string   `json:"algorithm"`
	Bits      int      `json:"bits"`
}

// CryptoKeyRequest — тело POST /zones/{id}/cryptokeys.
type CryptoKeyRequest struct {
	KeyType   string `json:"keytype"`
	Active    *bool  `json:"active,omitempty"`
	Published *bool  `json:"published,omitempty"`
	Algorithm string `json:"algorithm,omitempty"`
	Bits      int    `json:"bits,omitempty"`
}

// ListCryptoKeys возвращает ключи зоны (без privatekey).
func (c *Client) ListCryptoKeys(ctx context.Context, zoneID string) ([]CryptoKey, error) {
	var keys []CryptoKey
	if err := c.do(ctx, http.MethodGet, "/zones/"+url.PathEscape(zoneID)+"/cryptokeys", nil, &keys); err != nil {
		return nil, err
	}
	if keys == nil {
		keys = []CryptoKey{}
	}
	return keys, nil
}

// CreateCryptoKey создаёт ключ.
func (c *Client) CreateCryptoKey(ctx context.Context, zoneID string, req CryptoKeyRequest) (*CryptoKey, error) {
	var key CryptoKey
	if err := c.do(ctx, http.MethodPost, "/zones/"+url.PathEscape(zoneID)+"/cryptokeys", req, &key); err != nil {
		return nil, err
	}
	return &key, nil
}

// SetCryptoKey меняет активность/публикацию ключа и возвращает его состояние.
func (c *Client) SetCryptoKey(ctx context.Context, zoneID string, keyID int, req CryptoKeyRequest) (*CryptoKey, error) {
	path := "/zones/" + url.PathEscape(zoneID) + "/cryptokeys/" + strconv.Itoa(keyID)
	if err := c.do(ctx, http.MethodPut, path, req, nil); err != nil {
		return nil, err
	}
	return c.GetCryptoKey(ctx, zoneID, keyID)
}

// GetCryptoKey возвращает один ключ (privatekey отбрасывается при разборе).
func (c *Client) GetCryptoKey(ctx context.Context, zoneID string, keyID int) (*CryptoKey, error) {
	var key CryptoKey
	path := "/zones/" + url.PathEscape(zoneID) + "/cryptokeys/" + strconv.Itoa(keyID)
	if err := c.do(ctx, http.MethodGet, path, nil, &key); err != nil {
		return nil, err
	}
	return &key, nil
}

// DeleteCryptoKey удаляет ключ.
func (c *Client) DeleteCryptoKey(ctx context.Context, zoneID string, keyID int) error {
	path := "/zones/" + url.PathEscape(zoneID) + "/cryptokeys/" + strconv.Itoa(keyID)
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

// RectifyZone пересчитывает DNSSEC-порядок зоны.
func (c *Client) RectifyZone(ctx context.Context, zoneID string) error {
	return c.do(ctx, http.MethodPut, "/zones/"+url.PathEscape(zoneID)+"/rectify", nil, nil)
}

// ---------------------------------------------------------------------------
// TSIG
// ---------------------------------------------------------------------------

// TSIGKey — TSIG-ключ сервера. Key приходит только при создании/изменении.
type TSIGKey struct {
	ID        string `json:"id,omitempty"`
	Name      string `json:"name"`
	Algorithm string `json:"algorithm"`
	Key       string `json:"key,omitempty"`
	Type      string `json:"type,omitempty"`
}

// ListTSIGKeys возвращает ключи без их значений.
func (c *Client) ListTSIGKeys(ctx context.Context) ([]TSIGKey, error) {
	var keys []TSIGKey
	if err := c.do(ctx, http.MethodGet, "/tsigkeys", nil, &keys); err != nil {
		return nil, err
	}
	if keys == nil {
		keys = []TSIGKey{}
	}
	return keys, nil
}

// CreateTSIGKey создаёт ключ; пустой Key означает генерацию на стороне PowerDNS.
func (c *Client) CreateTSIGKey(ctx context.Context, req TSIGKey) (*TSIGKey, error) {
	var key TSIGKey
	if err := c.do(ctx, http.MethodPost, "/tsigkeys", req, &key); err != nil {
		return nil, err
	}
	return &key, nil
}

// UpdateTSIGKey меняет только переданные поля.
func (c *Client) UpdateTSIGKey(ctx context.Context, id string, req TSIGKey) (*TSIGKey, error) {
	var key TSIGKey
	if err := c.do(ctx, http.MethodPut, "/tsigkeys/"+url.PathEscape(id), req, &key); err != nil {
		return nil, err
	}
	return &key, nil
}

// DeleteTSIGKey удаляет ключ.
func (c *Client) DeleteTSIGKey(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/tsigkeys/"+url.PathEscape(id), nil, nil)
}

// ---------------------------------------------------------------------------
// Supermasters (autoprimaries)
// ---------------------------------------------------------------------------

// Autoprimary — запись supermaster/autoprimary.
type Autoprimary struct {
	IP         string `json:"ip"`
	Nameserver string `json:"nameserver"`
	Account    string `json:"account"`
}

// ListAutoprimaries возвращает список autoprimary.
func (c *Client) ListAutoprimaries(ctx context.Context) ([]Autoprimary, error) {
	var out []Autoprimary
	if err := c.do(ctx, http.MethodGet, "/autoprimaries", nil, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []Autoprimary{}
	}
	return out, nil
}

// CreateAutoprimary добавляет autoprimary.
func (c *Client) CreateAutoprimary(ctx context.Context, a Autoprimary) error {
	return c.do(ctx, http.MethodPost, "/autoprimaries", a, nil)
}

// DeleteAutoprimary удаляет autoprimary по ip+nameserver.
func (c *Client) DeleteAutoprimary(ctx context.Context, ip, nameserver string) error {
	path := "/autoprimaries/" + url.PathEscape(ip) + "/" + url.PathEscape(nameserver)
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

// ---------------------------------------------------------------------------
// Metadata зон
// ---------------------------------------------------------------------------

// ZoneMetadata — метаданные зоны (PowerDNS отдаёт значения в поле "metadata").
type ZoneMetadata struct {
	Kind  string   `json:"kind"`
	Value []string `json:"metadata"`
}

// ListZoneMetadata возвращает только заданные виды метаданных.
func (c *Client) ListZoneMetadata(ctx context.Context, zoneID string) ([]ZoneMetadata, error) {
	var out []ZoneMetadata
	if err := c.do(ctx, http.MethodGet, "/zones/"+url.PathEscape(zoneID)+"/metadata", nil, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []ZoneMetadata{}
	}
	return out, nil
}

// SetZoneMetadata заменяет значения указанного вида метаданных.
func (c *Client) SetZoneMetadata(ctx context.Context, zoneID, kind string, values []string) error {
	body := ZoneMetadata{Kind: kind, Value: values}
	path := "/zones/" + url.PathEscape(zoneID) + "/metadata/" + url.PathEscape(kind)
	return c.do(ctx, http.MethodPut, path, body, nil)
}

// DeleteZoneMetadata удаляет вид метаданных целиком.
func (c *Client) DeleteZoneMetadata(ctx context.Context, zoneID, kind string) error {
	path := "/zones/" + url.PathEscape(zoneID) + "/metadata/" + url.PathEscape(kind)
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

// ---------------------------------------------------------------------------
// Мониторинг
// ---------------------------------------------------------------------------

// StatisticItem — элемент статистики PowerDNS. Value может быть строкой или
// массивом (для ring/map-элементов). Размер ring-элемента PowerDNS 4.x отдаёт
// строкой, поэтому поле size намеренно не разбирается — число записей панель
// считает по длине массива.
type StatisticItem struct {
	Name  string          `json:"name"`
	Type  string          `json:"type,omitempty"`
	Value json.RawMessage `json:"value,omitempty"`
}

// Statistics запрашивает статистику сервера.
func (c *Client) Statistics(ctx context.Context, includeRings bool) ([]StatisticItem, error) {
	path := fmt.Sprintf("/statistics?includerings=%t", includeRings)
	var out []StatisticItem
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []StatisticItem{}
	}
	return out, nil
}

// ConfigSetting — параметр конфигурации PowerDNS.
type ConfigSetting struct {
	Name  string          `json:"name"`
	Type  string          `json:"type,omitempty"`
	Value json.RawMessage `json:"value,omitempty"`
}

// Config возвращает конфигурацию сервера.
func (c *Client) Config(ctx context.Context) ([]ConfigSetting, error) {
	var out []ConfigSetting
	if err := c.do(ctx, http.MethodGet, "/config", nil, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []ConfigSetting{}
	}
	return out, nil
}

// FlushCache очищает кэш целиком (domain == "") или конкретный домен.
func (c *Client) FlushCache(ctx context.Context, domain string) error {
	body := map[string]string{}
	if strings.TrimSpace(domain) != "" {
		body["domain"] = strings.TrimSpace(domain)
	}
	return c.do(ctx, http.MethodPut, "/cache/flush", body, nil)
}

// ---------------------------------------------------------------------------
// Экспорт зоны
// ---------------------------------------------------------------------------

// ExportZone возвращает зону в формате AXFR.
//
// Важно: PowerDNS отдаёт export либо чистым текстом, либо (при запросе
// application/json) объектом {"zone": "..."} — учитываем оба варианта.
func (c *Client) ExportZone(ctx context.Context, zoneID string) (string, error) {
	data, _, err := c.doRaw(ctx, http.MethodGet, "/zones/"+url.PathEscape(zoneID)+"/export", "text/plain")
	if err != nil {
		return "", err
	}
	var payload struct {
		Zone string `json:"zone"`
	}
	if err := json.Unmarshal(data, &payload); err == nil && payload.Zone != "" {
		return payload.Zone, nil
	}
	return string(data), nil
}

// ---------------------------------------------------------------------------
// Поиск
// ---------------------------------------------------------------------------

// SearchData выполняет глобальный поиск. objectType: "" (все), zone, record.
func (c *Client) SearchData(ctx context.Context, query, objectType string, max int) ([]map[string]any, error) {
	q := url.Values{}
	q.Set("q", query)
	if max <= 0 {
		max = 25
	}
	q.Set("max", strconv.Itoa(max))
	if strings.TrimSpace(objectType) != "" {
		q.Set("object_type", objectType)
	}
	var out []map[string]any
	if err := c.do(ctx, http.MethodGet, "/search-data?"+q.Encode(), nil, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []map[string]any{}
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Возможности сервера (probe)
// ---------------------------------------------------------------------------

// Capabilities описывает, какие разделы API поддерживает подключённый PowerDNS.
type Capabilities struct {
	Version         string `json:"version"`
	DaemonType      string `json:"daemon_type"`
	DNSSEC          bool   `json:"dnssec"`
	DNSSECPublished bool   `json:"dnssec_published"`
	DNSSECCDS       bool   `json:"dnssec_cds"`
	// DNSSECServerEnabled — включён ли DNSSEC в конфигурации самого сервера.
	// Без dnssec=yes (или <backend>-dnssec=yes) создание ключей даёт 422.
	DNSSECServerEnabled bool `json:"dnssec_server_enabled"`
	TSIG                bool `json:"tsig"`
	Supermasters        bool `json:"supermasters"`
	Metadata            bool `json:"metadata"`
	Statistics          bool `json:"statistics"`
	Config              bool `json:"config"`
	CacheFlush          bool `json:"cache_flush"`
	ZoneExport          bool `json:"zone_export"`
	ZoneImport          bool `json:"zone_import"`
	Search              bool `json:"search"`
	RecordCount         bool `json:"record_count_field"`
}

// Probe определяет доступные возможности. Все пробы — только чтение.
// Ошибка возвращается лишь тогда, когда недоступен сам сервер.
func (c *Client) Probe(ctx context.Context) (Capabilities, error) {
	info, err := c.ServerInfo(ctx)
	if err != nil {
		return Capabilities{}, err
	}

	caps := Capabilities{
		Version:    info.Version,
		DaemonType: info.DaemonType,
		// Разделы, которые есть во всех поддерживаемых версиях.
		CacheFlush: true,
		ZoneImport: true,
	}

	major, minor := parseVersion(info.Version)

	// Поля, появившиеся в новых версиях.
	caps.DNSSECPublished = major > 4 || (major == 4 && minor >= 9)
	caps.DNSSECCDS = major >= 5
	caps.RecordCount = major >= 5

	// Пробуем эндпоинты: 404/403/405 => раздел недоступен.
	caps.TSIG = c.probeEndpoint(ctx, "/tsigkeys")
	caps.Supermasters = c.probeEndpoint(ctx, "/autoprimaries")
	caps.Statistics = c.probeEndpoint(ctx, "/statistics?includerings=false")
	caps.Config = c.probeEndpoint(ctx, "/config")
	caps.Search = c.probeEndpoint(ctx, "/search-data?q=probe&max=1")

	// Зональные разделы проверяем на первой доступной зоне.
	zones, err := c.ListZones(ctx)
	if err != nil || len(zones) == 0 {
		// Нет зон — считаем поддерживаемыми, чтобы не прятать UI на пустой установке.
		caps.DNSSEC, caps.Metadata, caps.ZoneExport = true, true, true
		caps.DNSSECServerEnabled = c.probeServerDNSSEC(ctx)
		return caps, nil
	}
	probeZone := zones[0].ID
	caps.DNSSEC = c.probeEndpoint(ctx, "/zones/"+url.PathEscape(probeZone)+"/cryptokeys")
	caps.Metadata = c.probeEndpoint(ctx, "/zones/"+url.PathEscape(probeZone)+"/metadata")
	caps.ZoneExport = c.probeEndpoint(ctx, "/zones/"+url.PathEscape(probeZone)+"/export")

	if caps.DNSSEC {
		if keys, err := c.ListCryptoKeys(ctx, probeZone); err == nil {
			for _, k := range keys {
				if k.Published != nil {
					caps.DNSSECPublished = true
				}
				if len(k.CDS) > 0 {
					caps.DNSSECCDS = true
				}
			}
		}
	}
	if caps.DNSSEC {
		caps.DNSSECServerEnabled = c.probeServerDNSSEC(ctx)
	}
	return caps, nil
}

// probeServerDNSSEC определяет, включён ли DNSSEC в конфигурации сервера:
// без dnssec=yes (или <backend>-dnssec=yes) создание ключей возвращает 422.
// Если настройки не найдены, считаем DNSSEC включённым (не мешаем пользователю).
func (c *Client) probeServerDNSSEC(ctx context.Context) bool {
	settings, err := c.Config(ctx)
	if err != nil || len(settings) == 0 {
		return true
	}
	genericFound, generic := false, true
	backendFound, backend := false, false
	for _, item := range settings {
		name := strings.ToLower(item.Name)
		switch {
		case name == "dnssec":
			genericFound = true
			generic = settingIsEnabled(item.Value)
		case strings.HasSuffix(name, "-dnssec") && !strings.Contains(name, "cache"):
			backendFound = true
			if settingIsEnabled(item.Value) {
				backend = true
			}
		}
	}
	if genericFound {
		return generic
	}
	if backendFound {
		return backend
	}
	return true
}

// settingIsEnabled читает булево значение настройки PowerDNS.
func settingIsEnabled(raw json.RawMessage) bool {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		switch strings.ToLower(strings.TrimSpace(text)) {
		case "no", "false", "off", "0", "":
			return false
		default:
			return true
		}
	}
	var flag bool
	if err := json.Unmarshal(raw, &flag); err == nil {
		return flag
	}
	return true
}

// probeEndpoint возвращает true, если GET-эндпоинт отвечает без 404/403/405.
func (c *Client) probeEndpoint(ctx context.Context, path string) bool {
	err := c.do(ctx, http.MethodGet, path, nil, nil)
	if err == nil {
		return true
	}
	code := StatusCode(err)
	switch code {
	case http.StatusNotFound, http.StatusForbidden, http.StatusMethodNotAllowed, http.StatusNotImplemented:
		return false
	}
	// Прочие ошибки (например, 422 на пробный поиск) означают, что эндпоинт есть.
	if code != 0 {
		return true
	}
	return false
}

// parseVersion извлекает major/minor из строки версии PowerDNS.
func parseVersion(v string) (int, int) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, 0
	}
	parts := strings.SplitN(v, ".", 3)
	major, _ := strconv.Atoi(strings.TrimFunc(parts[0], func(r rune) bool { return r < '0' || r > '9' }))
	minor := 0
	if len(parts) > 1 {
		minor, _ = strconv.Atoi(strings.TrimFunc(parts[1], func(r rune) bool { return r < '0' || r > '9' }))
	}
	return major, minor
}

// doRaw выполняет запрос и возвращает тело ответа как есть (для text/plain).
// accept позволяет управлять согласованием типа содержимого: PowerDNS меняет
// формат ответа (например, export) в зависимости от Accept.
func (c *Client) doRaw(ctx context.Context, method, path, accept string) ([]byte, string, error) {
	if strings.TrimSpace(accept) == "" {
		accept = "application/json, text/plain"
	}
	req, err := http.NewRequestWithContext(ctx, method, c.endpoint(path), nil)
	if err != nil {
		return nil, "", fmt.Errorf("powerdns: build request: %w", err)
	}
	req.Header.Set("X-API-Key", c.apiKey)
	req.Header.Set("Accept", accept)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, "", &networkError{err: err}
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, "", &networkError{err: err}
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, "", &Error{StatusCode: resp.StatusCode, Body: string(data), Message: extractMessage(data)}
	}
	return data, resp.Header.Get("Content-Type"), nil
}
