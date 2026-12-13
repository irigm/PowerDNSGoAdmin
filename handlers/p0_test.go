package handlers_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"pdns-panel/database"
)

// ---------------------------------------------------------------------------
// Возможности сервера
// ---------------------------------------------------------------------------

func TestCapabilitiesReflectPowerDNSVersion(t *testing.T) {
	env := newTestEnv(t)
	env.fake.setVersion("4.8.3")
	env.mustLogin(adminUser, adminPassword)

	var caps struct {
		PowerDNS map[string]any  `json:"powerdns"`
		Features map[string]bool `json:"features"`
	}
	resp := env.client.json(http.MethodGet, "/api/capabilities", nil, &caps)
	if resp.status != http.StatusOK {
		t.Fatalf("capabilities: %d %s", resp.status, resp.body)
	}
	if caps.PowerDNS["version"] != "4.8.3" {
		t.Fatalf("version not reported: %v", caps.PowerDNS)
	}
	if caps.Features["dnssec_published"] {
		t.Fatal("published must be unsupported on 4.8.x")
	}
	for _, feature := range []string{"dnssec", "tsig", "supermasters", "metadata", "statistics", "config", "search", "zone_export", "zone_import"} {
		if !caps.Features[feature] {
			t.Fatalf("feature %q must be reported as supported", feature)
		}
	}

	// Эмуляция старой версии, где нет TSIG-эндпоинта.
	env2 := newTestEnv(t)
	env2.fake.mu.Lock()
	env2.fake.disabled["tsigkeys"] = true
	env2.fake.disabled["autoprimaries"] = true
	env2.fake.mu.Unlock()
	env2.mustLogin(adminUser, adminPassword)

	var caps2 struct {
		Features map[string]bool `json:"features"`
	}
	env2.client.json(http.MethodGet, "/api/capabilities", nil, &caps2)
	if caps2.Features["tsig"] || caps2.Features["supermasters"] {
		t.Fatalf("disabled endpoints must be reported as unsupported: %v", caps2.Features)
	}
}

// ---------------------------------------------------------------------------
// P0.5: операции зоны
// ---------------------------------------------------------------------------

func TestZoneOperationsNotifyRetrieveRectifyExport(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	for _, op := range []string{"notify", "axfr-retrieve", "rectify"} {
		resp := env.client.json(http.MethodPost, "/api/zones/example.org./"+op, nil, nil)
		if resp.status != http.StatusNoContent {
			t.Fatalf("%s: want 204, got %d (%s)", op, resp.status, resp.body)
		}
	}
	if n := len(env.auditByAction(database.ActionZoneNotify)); n != 1 {
		t.Fatalf("notify must be audited, got %d", n)
	}
	if n := len(env.auditByAction(database.ActionZoneRectify)); n != 1 {
		t.Fatalf("rectify must be audited, got %d", n)
	}

	resp := env.client.do(http.MethodGet, "/api/zones/example.org./export", nil, nil)
	if resp.status != http.StatusOK {
		t.Fatalf("export: %d %s", resp.status, resp.body)
	}
	if !strings.Contains(strings.ToLower(resp.header.Get("Content-Type")), "text/plain") {
		t.Fatalf("export must be text/plain, got %q", resp.header.Get("Content-Type"))
	}
	if !strings.Contains(resp.header.Get("Content-Disposition"), "example.org.zone") {
		t.Fatalf("unexpected content disposition: %q", resp.header.Get("Content-Disposition"))
	}
	body := string(resp.body)
	if !strings.Contains(body, "$ORIGIN example.org.") || !strings.Contains(body, "IN SOA") {
		t.Fatalf("export body unexpected: %q", body)
	}

	// Несуществующая зона.
	if code := env.client.json(http.MethodPost, "/api/zones/missing.org./notify", nil, nil).status; code != http.StatusNotFound {
		t.Fatalf("notify for missing zone must be 404, got %d", code)
	}
}

func TestZoneImportFromAXFRText(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	zoneText := strings.Join([]string{
		"$ORIGIN imported.local.",
		"@ 3600 IN SOA ns1.imported.local. hostmaster.imported.local. 1 10800 3600 604800 3600",
		"@ 3600 IN NS ns1.imported.local.",
		"www 3600 IN A 192.0.2.55",
		"mail 600 IN A 192.0.2.56",
	}, "\n")

	var created struct {
		Zone        map[string]any `json:"zone"`
		RecordCount int            `json:"record_count"`
	}
	resp := env.client.json(http.MethodPost, "/api/zones/import", map[string]any{
		"name": "imported.local", "kind": "Native", "zone_text": zoneText,
	}, &created)
	if resp.status != http.StatusCreated {
		t.Fatalf("import: %d %s", resp.status, resp.body)
	}
	if created.Zone["id"] != "imported.local." {
		t.Fatalf("zone id must be normalised, got %v", created.Zone["id"])
	}
	if created.RecordCount != 4 {
		t.Fatalf("want 4 imported records, got %d", created.RecordCount)
	}

	var detail struct {
		Records []map[string]any `json:"records"`
	}
	env.client.json(http.MethodGet, "/api/zones/imported.local.", nil, &detail)
	found := false
	for _, rec := range detail.Records {
		if rec["name"] == "www.imported.local." && rec["content"] == "192.0.2.55" {
			found = true
		}
	}
	if !found {
		t.Fatalf("imported record not found: %v", detail.Records)
	}
	if n := len(env.auditByAction(database.ActionZoneImport)); n != 1 {
		t.Fatalf("import must be audited, got %d", n)
	}
}

func TestZoneImportValidation(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	cases := []struct {
		name string
		body map[string]any
	}{
		{"empty text", map[string]any{"name": "bad.local", "kind": "Native", "zone_text": "  "}},
		{"outside zone", map[string]any{"name": "bad.local", "kind": "Native",
			"zone_text": "www.other.org. 3600 IN A 192.0.2.1"}},
		{"slave", map[string]any{"name": "bad.local", "kind": "Slave", "zone_text": "@ 3600 IN NS ns1.bad.local."}},
		{"bad origin", map[string]any{"name": "bad.local", "kind": "Native",
			"zone_text": "$ORIGIN other.org.\nwww 3600 IN A 192.0.2.1"}},
		{"bad name", map[string]any{"name": "bad domain", "kind": "Native", "zone_text": "@ 3600 IN NS ns1.bad.local."}},
	}
	for _, c := range cases {
		resp := env.client.json(http.MethodPost, "/api/zones/import", c.body, nil)
		if resp.status != http.StatusUnprocessableEntity {
			t.Fatalf("%s: want 422, got %d (%s)", c.name, resp.status, resp.body)
		}
	}
}

// ---------------------------------------------------------------------------
// P0.8: мониторинг
// ---------------------------------------------------------------------------

func TestServerMonitorEndpoints(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	var info map[string]any
	if resp := env.client.json(http.MethodGet, "/api/server", nil, &info); resp.status != http.StatusOK {
		t.Fatalf("server info: %d", resp.status)
	}
	if info["version"] != "4.9.0" {
		t.Fatalf("unexpected version %v", info["version"])
	}

	var stats struct {
		UpdatedAt string             `json:"updated_at"`
		Highlight map[string]float64 `json:"highlight"`
		ByType    []struct {
			Type  string  `json:"type"`
			Count float64 `json:"count"`
		} `json:"queries_by_type"`
		Items []map[string]string `json:"items"`
		Rings []map[string]any    `json:"rings"`
	}
	resp := env.client.json(http.MethodGet, "/api/server/statistics", nil, &stats)
	if resp.status != http.StatusOK {
		t.Fatalf("statistics: %d %s", resp.status, resp.body)
	}
	if stats.Highlight["uptime"] != 3600 || stats.Highlight["latency"] != 120 {
		t.Fatalf("highlight values wrong: %v", stats.Highlight)
	}
	// hitrate отсутствует в выводе PDNS — должен быть вычислен из hit/miss.
	if stats.Highlight["packetcache_hitrate"] != 90 {
		t.Fatalf("packetcache hitrate must be derived (90), got %v", stats.Highlight["packetcache_hitrate"])
	}
	if stats.Highlight["querycache_hitrate"] != 55 {
		t.Fatalf("querycache hitrate must be taken from PDNS (55), got %v", stats.Highlight["querycache_hitrate"])
	}
	if len(stats.ByType) != 2 || stats.ByType[0].Type != "A" || stats.ByType[0].Count != 50 {
		t.Fatalf("queries_by_type must be sorted desc: %+v", stats.ByType)
	}
	if len(stats.Items) == 0 || stats.UpdatedAt == "" {
		t.Fatalf("items/updated_at missing: %+v", stats)
	}
	if len(stats.Rings) != 0 {
		t.Fatalf("rings must be empty without ?rings=true, got %d", len(stats.Rings))
	}

	var withRings struct {
		Rings []struct {
			Name    string           `json:"name"`
			Size    int              `json:"size"`
			Entries []map[string]any `json:"entries"`
		} `json:"rings"`
	}
	env.client.json(http.MethodGet, "/api/server/statistics?rings=true", nil, &withRings)
	if len(withRings.Rings) != 1 || withRings.Rings[0].Size != 2 || len(withRings.Rings[0].Entries) != 2 {
		t.Fatalf("rings not parsed: %+v", withRings.Rings)
	}

	// Конфигурация: api-key не должен попадать в ответ.
	resp = env.client.do(http.MethodGet, "/api/server/config", nil, nil)
	if resp.status != http.StatusOK {
		t.Fatalf("config: %d", resp.status)
	}
	if strings.Contains(string(resp.body), "super-secret-value") {
		t.Fatal("api-key value leaked into the config response")
	}
	var cfg struct {
		Settings []map[string]any `json:"settings"`
	}
	if err := json.Unmarshal(resp.body, &cfg); err != nil {
		t.Fatalf("decode config: %v", err)
	}
	if len(cfg.Settings) != 3 {
		t.Fatalf("api-key must be filtered out, got %d settings", len(cfg.Settings))
	}

	// Очистка кэша.
	if code := env.client.json(http.MethodPost, "/api/server/cache/flush", map[string]any{"domain": "example.org"}, nil).status; code != http.StatusNoContent {
		t.Fatalf("cache flush: want 204, got %d", code)
	}
	flushes := env.fake.snapshotCacheFlushes()
	if len(flushes) != 1 || flushes[0] != "example.org." {
		t.Fatalf("domain must be normalised before flush: %v", flushes)
	}
	if n := len(env.auditByAction(database.ActionCacheFlush)); n != 1 {
		t.Fatalf("cache flush must be audited, got %d", n)
	}
}

// ---------------------------------------------------------------------------
// P0.9: поиск и утилиты
// ---------------------------------------------------------------------------

func TestGlobalSearch(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	var out struct {
		Items []struct {
			ObjectType string `json:"object_type"`
			Name       string `json:"name"`
			ZoneID     string `json:"zone_id"`
		} `json:"items"`
		Truncated bool `json:"truncated"`
	}
	resp := env.client.json(http.MethodGet, "/api/search?q=example", nil, &out)
	if resp.status != http.StatusOK {
		t.Fatalf("search: %d %s", resp.status, resp.body)
	}
	if len(out.Items) != 2 || out.Items[0].ObjectType != "zone" || out.Items[1].ZoneID != "example.org." {
		t.Fatalf("unexpected search items: %+v", out.Items)
	}

	var truncated struct {
		Items     []map[string]any `json:"items"`
		Truncated bool             `json:"truncated"`
	}
	env.client.json(http.MethodGet, "/api/search?q=example&max=1", nil, &truncated)
	if len(truncated.Items) != 1 || !truncated.Truncated {
		t.Fatalf("truncated flag must be set: %+v", truncated)
	}

	// Слишком короткий запрос не идёт в PowerDNS.
	var short struct {
		Items []map[string]any `json:"items"`
	}
	env.client.json(http.MethodGet, "/api/search?q=e", nil, &short)
	if len(short.Items) != 0 {
		t.Fatalf("short query must return nothing, got %+v", short.Items)
	}
}

func TestReverseZoneTools(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	var reverse struct {
		IP      string `json:"ip"`
		PtrName string `json:"ptr_name"`
		Family  string `json:"family"`
	}
	env.client.json(http.MethodGet, "/api/tools/reverse?ip=192.168.200.5", nil, &reverse)
	if reverse.PtrName != "5.200.168.192.in-addr.arpa." || reverse.Family != "ipv4" {
		t.Fatalf("unexpected reverse: %+v", reverse)
	}

	var v6 struct {
		PtrName string `json:"ptr_name"`
		Family  string `json:"family"`
	}
	env.client.json(http.MethodGet, "/api/tools/reverse?ip=2001:db8::1", nil, &v6)
	if v6.Family != "ipv6" || !strings.HasSuffix(v6.PtrName, ".ip6.arpa.") {
		t.Fatalf("unexpected ipv6 reverse: %+v", v6)
	}

	var zone struct {
		Zone string `json:"zone"`
	}
	env.client.json(http.MethodGet, "/api/tools/reverse-zone?cidr=192.168.200.0/24", nil, &zone)
	if zone.Zone != "200.168.192.in-addr.arpa." {
		t.Fatalf("unexpected reverse zone %q", zone.Zone)
	}
	env.client.json(http.MethodGet, "/api/tools/reverse-zone?cidr=2001:db8::/32", nil, &zone)
	if zone.Zone != "8.b.d.0.1.0.0.2.ip6.arpa." {
		t.Fatalf("unexpected ipv6 reverse zone %q", zone.Zone)
	}

	var prefix struct {
		SuggestedCIDR string `json:"suggested_cidr"`
	}
	env.client.json(http.MethodGet, "/api/tools/prefix?ip=192.168.200.5", nil, &prefix)
	if prefix.SuggestedCIDR != "192.168.200.0/24" {
		t.Fatalf("unexpected prefix %q", prefix.SuggestedCIDR)
	}

	if code := env.client.json(http.MethodGet, "/api/tools/reverse?ip=nope", nil, nil).status; code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid ip must be 422, got %d", code)
	}
	if code := env.client.json(http.MethodGet, "/api/tools/reverse-zone?cidr=192.168.200.0/25", nil, nil).status; code != http.StatusUnprocessableEntity {
		t.Fatalf("misaligned cidr must be 422, got %d", code)
	}
}

// ---------------------------------------------------------------------------
// P0.3 / P0.2: admin-разделы
// ---------------------------------------------------------------------------

func TestSupermastersCRUD(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	var list []map[string]any
	env.client.json(http.MethodGet, "/api/supermasters", nil, &list)
	if len(list) != 1 || list[0]["nameserver"] != "ns1.example.org." {
		t.Fatalf("unexpected initial list: %v", list)
	}

	resp := env.client.json(http.MethodPost, "/api/supermasters", map[string]any{
		"ip": "192.0.2.0/24", "nameserver": "Ns2.Example.org", "account": "lab",
	}, nil)
	if resp.status != http.StatusCreated {
		t.Fatalf("create supermaster: %d %s", resp.status, resp.body)
	}
	env.client.json(http.MethodGet, "/api/supermasters", nil, &list)
	if len(list) != 2 {
		t.Fatalf("want 2 supermasters, got %d", len(list))
	}
	found := false
	for _, item := range list {
		if item["ip"] == "192.0.2.0/24" && item["nameserver"] == "ns2.example.org." {
			found = true
		}
	}
	if !found {
		t.Fatalf("created supermaster not normalised: %v", list)
	}

	// Некорректный IP.
	bad := env.client.json(http.MethodPost, "/api/supermasters", map[string]any{
		"ip": "not-an-ip", "nameserver": "ns1.example.org.",
	}, nil)
	if bad.status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid ip must be 422, got %d", bad.status)
	}

	if code := env.client.json(http.MethodDelete, "/api/supermasters/192.0.2.0%2F24/ns2.example.org.", nil, nil).status; code != http.StatusNoContent {
		t.Fatalf("delete supermaster: want 204, got %d", code)
	}
	if n := len(env.auditByAction(database.ActionSupermasterAdd)); n != 1 {
		t.Fatalf("supermaster add must be audited, got %d", n)
	}
	if n := len(env.auditByAction(database.ActionSupermasterDel)); n != 1 {
		t.Fatalf("supermaster delete must be audited, got %d", n)
	}
}

func TestTsigKeysCRUD(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	var list []map[string]any
	env.client.json(http.MethodGet, "/api/tsigkeys", nil, &list)
	if len(list) != 1 || list[0]["name"] != "tsig-main" {
		t.Fatalf("unexpected tsig list: %v", list)
	}
	if _, hasKey := list[0]["key"]; hasKey {
		t.Fatal("list must never return key material")
	}

	var created map[string]any
	resp := env.client.json(http.MethodPost, "/api/tsigkeys", map[string]any{
		"name": "tsig-lab", "algorithm": "hmac-sha512",
	}, &created)
	if resp.status != http.StatusCreated {
		t.Fatalf("create tsig: %d %s", resp.status, resp.body)
	}
	if created["key"] == "" || created["key"] == nil {
		t.Fatal("created key must be shown once")
	}
	if strings.Contains(string(resp.body), "created_at") == false && created["id"] == nil {
		t.Fatalf("unexpected create response: %v", created)
	}

	// Значение ключа не попадает в аудит.
	for _, entry := range env.auditByAction(database.ActionTSIGCreate) {
		if entry.NewValue != nil && strings.Contains(*entry.NewValue, created["key"].(string)) {
			t.Fatal("tsig key material leaked into the audit log")
		}
	}

	updated := env.client.json(http.MethodPut, "/api/tsigkeys/tsig-lab", map[string]any{
		"algorithm": "hmac-sha256",
	}, nil)
	if updated.status != http.StatusOK {
		t.Fatalf("update tsig: %d %s", updated.status, updated.body)
	}

	badAlgo := env.client.json(http.MethodPost, "/api/tsigkeys", map[string]any{
		"name": "tsig-bad", "algorithm": "md5",
	}, nil)
	if badAlgo.status != http.StatusUnprocessableEntity {
		t.Fatalf("bad algorithm must be 422, got %d", badAlgo.status)
	}

	if code := env.client.json(http.MethodDelete, "/api/tsigkeys/tsig-lab", nil, nil).status; code != http.StatusNoContent {
		t.Fatalf("delete tsig: want 204, got %d", code)
	}
}

func TestAdminSectionsRequireAdminRole(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)
	var created map[string]any
	env.client.json(http.MethodPost, "/api/users", map[string]any{
		"username": "viewer", "password": "viewer-password", "role": "user",
	}, &created)

	env.mustLogin("viewer", "viewer-password")

	for _, path := range []string{"/api/templates", "/api/tsigkeys", "/api/supermasters"} {
		if code := env.client.json(http.MethodGet, path, nil, nil).status; code != http.StatusForbidden {
			t.Fatalf("%s must be 403 for a regular user, got %d", path, code)
		}
	}
	for _, path := range []string{"/api/capabilities", "/api/server", "/api/zones", "/api/tools/reverse?ip=192.0.2.1"} {
		if code := env.client.json(http.MethodGet, path, nil, nil).status; code != http.StatusOK {
			t.Fatalf("%s must be available to a regular user, got %d", path, code)
		}
	}
	if code := env.client.json(http.MethodGet, "/api/server/config", nil, nil).status; code != http.StatusOK {
		t.Fatalf("monitor config must be available to a regular user, got %d", code)
	}
}

// ---------------------------------------------------------------------------
// P0.4: metadata зоны
// ---------------------------------------------------------------------------

func TestZoneMetadataCRUD(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	var kinds struct {
		Kinds []map[string]string `json:"kinds"`
	}
	env.client.json(http.MethodGet, "/api/zones/example.org./metadata/kinds", nil, &kinds)
	if len(kinds.Kinds) == 0 {
		t.Fatal("metadata kinds suggestions must not be empty")
	}

	var list []map[string]any
	env.client.json(http.MethodGet, "/api/zones/example.org./metadata", nil, &list)
	if len(list) != 0 {
		t.Fatalf("zone must start without metadata, got %v", list)
	}

	resp := env.client.json(http.MethodPut, "/api/zones/example.org./metadata/allow-axfr-from",
		map[string]any{"values": []string{"192.0.2.0/24", " 198.51.100.7 "}}, nil)
	if resp.status != http.StatusOK {
		t.Fatalf("set metadata: %d %s", resp.status, resp.body)
	}
	env.client.json(http.MethodGet, "/api/zones/example.org./metadata", nil, &list)
	if len(list) != 1 || list[0]["kind"] != "ALLOW-AXFR-FROM" {
		t.Fatalf("kind must be uppercased: %v", list)
	}
	values, _ := list[0]["values"].([]any)
	if len(values) != 2 || values[1] != "198.51.100.7" {
		t.Fatalf("values must be trimmed: %v", values)
	}

	// Замена значений.
	env.client.json(http.MethodPut, "/api/zones/example.org./metadata/ALLOW-AXFR-FROM",
		map[string]any{"values": []string{"AUTO-NS"}}, nil)
	env.client.json(http.MethodGet, "/api/zones/example.org./metadata", nil, &list)
	values, _ = list[0]["values"].([]any)
	if len(values) != 1 || values[0] != "AUTO-NS" {
		t.Fatalf("values must be replaced: %v", values)
	}

	if code := env.client.json(http.MethodPut, "/api/zones/example.org./metadata/ALLOW-AXFR-FROM",
		map[string]any{"values": []string{"  "}}, nil).status; code != http.StatusUnprocessableEntity {
		t.Fatalf("empty values must be 422, got %d", code)
	}

	if code := env.client.json(http.MethodDelete, "/api/zones/example.org./metadata/ALLOW-AXFR-FROM", nil, nil).status; code != http.StatusNoContent {
		t.Fatalf("delete metadata: want 204, got %d", code)
	}
	env.client.json(http.MethodGet, "/api/zones/example.org./metadata", nil, &list)
	if len(list) != 0 {
		t.Fatalf("metadata must be removed, got %v", list)
	}

	updates := env.auditByAction(database.ActionZoneMetadataSet)
	if len(updates) != 2 {
		t.Fatalf("want 2 metadata.update audit rows, got %d", len(updates))
	}
	if updates[0].NewValue == nil || !strings.Contains(*updates[0].NewValue, "AUTO-NS") {
		t.Fatalf("second update must audit new values: %+v", updates[0].NewValue)
	}
	if len(env.auditByAction(database.ActionZoneMetadataDel)) != 1 {
		t.Fatal("metadata.delete must be audited")
	}
}

// ---------------------------------------------------------------------------
// P0.1: DNSSEC
// ---------------------------------------------------------------------------

func TestDnssecKeyLifecycle(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	var initial struct {
		Enabled bool             `json:"enabled"`
		Keys    []map[string]any `json:"keys"`
		DS      []string         `json:"ds"`
	}
	env.client.json(http.MethodGet, "/api/zones/example.org./dnssec", nil, &initial)
	if initial.Enabled || len(initial.Keys) != 0 {
		t.Fatalf("zone must start without DNSSEC keys: %+v", initial)
	}

	var created struct {
		ID      int      `json:"id"`
		KeyType string   `json:"keytype"`
		Active  bool     `json:"active"`
		DNSKEY  string   `json:"dnskey"`
		DS      []string `json:"ds"`
	}
	resp := env.client.json(http.MethodPost, "/api/zones/example.org./dnssec/keys",
		map[string]any{"keytype": "KSK"}, &created)
	if resp.status != http.StatusCreated {
		t.Fatalf("create key: %d %s", resp.status, resp.body)
	}
	if created.ID == 0 || created.KeyType != "ksk" || !created.Active || len(created.DS) == 0 {
		t.Fatalf("unexpected created key: %+v", created)
	}
	// Закрытый ключ не должен попадать в ответ.
	if strings.Contains(strings.ToLower(string(resp.body)), "privatekey") {
		t.Fatal("private key material must never be exposed")
	}

	var state struct {
		Enabled bool `json:"enabled"`
		Keys    []struct {
			ID        int  `json:"id"`
			Active    bool `json:"active"`
			Published bool `json:"published"`
		} `json:"keys"`
		DS []string `json:"ds"`
	}
	env.client.json(http.MethodGet, "/api/zones/example.org./dnssec", nil, &state)
	if !state.Enabled || len(state.Keys) != 1 || len(state.DS) != 1 {
		t.Fatalf("dnssec state unexpected: %+v", state)
	}
	if !state.Keys[0].Published {
		t.Fatal("published must be reported as supported on 4.9")
	}

	deactivated := env.client.json(http.MethodPut, "/api/zones/example.org./dnssec/keys/1",
		map[string]any{"active": false}, nil)
	if deactivated.status != http.StatusOK {
		t.Fatalf("deactivate: %d %s", deactivated.status, deactivated.body)
	}

	if code := env.client.json(http.MethodDelete, "/api/zones/example.org./dnssec/keys/1", nil, nil).status; code != http.StatusNoContent {
		t.Fatalf("delete key: want 204, got %d", code)
	}
	env.client.json(http.MethodGet, "/api/zones/example.org./dnssec", nil, &state)
	if state.Enabled {
		t.Fatal("zone must report DNSSEC disabled after key deletion")
	}

	if code := env.client.json(http.MethodPost, "/api/zones/example.org./dnssec/keys",
		map[string]any{"keytype": "bogus"}, nil).status; code != http.StatusUnprocessableEntity {
		t.Fatalf("bogus keytype must be 422, got %d", code)
	}
	if code := env.client.json(http.MethodPost, "/api/zones/example.org./dnssec/keys",
		map[string]any{"keytype": "zsk", "algorithm": "rot13"}, nil).status; code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown algorithm must be 422, got %d", code)
	}

	for _, action := range []string{database.ActionDNSSECKeyCreate, database.ActionDNSSECKeyUpdate, database.ActionDNSSECKeyDelete} {
		if len(env.auditByAction(action)) == 0 {
			t.Fatalf("%s must be audited", action)
		}
	}
}

func TestDnssecPublishedUnsupportedOnOldPowerDNS(t *testing.T) {
	env := newTestEnv(t)
	env.fake.setVersion("4.8.3")
	env.mustLogin(adminUser, adminPassword)

	var state struct {
		Enabled            bool `json:"enabled"`
		PublishedSupported bool `json:"published_supported"`
	}
	env.client.json(http.MethodGet, "/api/zones/example.org./dnssec", nil, &state)
	if state.Enabled {
		t.Fatal("no keys expected")
	}
	if state.PublishedSupported {
		t.Fatal("published must be unsupported on 4.8.x")
	}

	env.client.json(http.MethodPost, "/api/zones/example.org./dnssec/keys",
		map[string]any{"keytype": "ksk"}, nil)
	env.client.json(http.MethodGet, "/api/zones/example.org./dnssec", nil, &state)

	code := env.client.json(http.MethodPut, "/api/zones/example.org./dnssec/keys/1",
		map[string]any{"published": false}, nil).status
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("published toggle must be 422 on 4.8.x, got %d", code)
	}

	// Обычная активация при этом работает.
	if code := env.client.json(http.MethodPut, "/api/zones/example.org./dnssec/keys/1",
		map[string]any{"active": false}, nil).status; code != http.StatusOK {
		t.Fatalf("active toggle must work on 4.8.x, got %d", code)
	}
}

func TestDnssecBlockedWhenServerHasDnssecDisabled(t *testing.T) {
	env := newTestEnv(t)
	env.fake.mu.Lock()
	env.fake.serverDNSSECOff = true
	env.fake.mu.Unlock()
	env.mustLogin(adminUser, adminPassword)

	var state struct {
		ServerDNSSECEnabled bool `json:"server_dnssec_enabled"`
	}
	env.client.json(http.MethodGet, "/api/zones/example.org./dnssec", nil, &state)
	if state.ServerDNSSECEnabled {
		t.Fatal("server DNSSEC must be reported as disabled")
	}

	resp := env.client.json(http.MethodPost, "/api/zones/example.org./dnssec/keys",
		map[string]any{"keytype": "ksk"}, nil)
	if resp.status != http.StatusUnprocessableEntity {
		t.Fatalf("key creation must be rejected with 422, got %d", resp.status)
	}
	var payload struct {
		Details map[string]any `json:"details"`
	}
	_ = json.Unmarshal(resp.body, &payload)
	if payload.Details["field"] != "server" {
		t.Fatalf("error must point at the server setting: %s", resp.body)
	}
	if !strings.Contains(string(resp.body), "dnssec=yes") {
		t.Fatalf("error must explain how to enable DNSSEC: %s", resp.body)
	}

	var caps struct {
		Features map[string]bool `json:"features"`
	}
	env.client.json(http.MethodGet, "/api/capabilities", nil, &caps)
	if caps.Features["dnssec_server_enabled"] {
		t.Fatal("capabilities must report server DNSSEC as disabled")
	}
}

// ---------------------------------------------------------------------------
// P0.7: шаблоны зон, применение и массовое создание
// ---------------------------------------------------------------------------

func TestZoneTemplatesCRUDAndPreview(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	var created map[string]any
	resp := env.client.json(http.MethodPost, "/api/templates", map[string]any{
		"name":        "web-basic",
		"description": "Базовая веб-зона",
		"kind":        "Native",
		"default_ttl": 600,
		"nameservers": []string{"ns1.example.net.", "ns2.example.net."},
		"records": []map[string]any{
			{"name": "www", "type": "A", "content": "192.0.2.9"},
			{"name": "@", "type": "MX", "content": "10 mail.example.net."},
			{"name": "@", "type": "TXT", "content": "v=spf1 -all"},
		},
	}, &created)
	if resp.status != http.StatusCreated {
		t.Fatalf("create template: %d %s", resp.status, resp.body)
	}
	if created["name"] != "web-basic" || created["default_ttl"] != float64(600) {
		t.Fatalf("unexpected template: %v", created)
	}
	records, _ := created["records"].([]any)
	if len(records) != 3 {
		t.Fatalf("want 3 records, got %d", len(records))
	}
	first, _ := records[0].(map[string]any)
	if first["ttl"] != float64(600) {
		t.Fatalf("record ttl must fall back to template default: %v", first)
	}
	templateID := int64(created["id"].(float64))

	duplicate := env.client.json(http.MethodPost, "/api/templates", map[string]any{
		"name": "WEB-BASIC", "kind": "Native",
	}, nil)
	if duplicate.status != http.StatusConflict {
		t.Fatalf("duplicate name must be 409, got %d", duplicate.status)
	}

	bad := env.client.json(http.MethodPost, "/api/templates", map[string]any{
		"name": "broken", "kind": "Native",
		"records": []map[string]any{{"name": "www", "type": "A", "content": "300.1.1.1"}},
	}, nil)
	if bad.status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid record must be 422, got %d", bad.status)
	}

	var preview struct {
		Zone    string `json:"zone"`
		Records []struct {
			Name    string `json:"name"`
			Type    string `json:"type"`
			Content string `json:"content"`
		} `json:"records"`
	}
	env.client.json(http.MethodGet, "/api/templates/"+itoa(templateID)+"/preview?zone=example.org", nil, &preview)
	if preview.Zone != "example.org." {
		t.Fatalf("unexpected preview zone %q", preview.Zone)
	}
	foundA, foundNS := false, false
	for _, rec := range preview.Records {
		if rec.Name == "www.example.org." && rec.Type == "A" {
			foundA = true
		}
		if rec.Name == "example.org." && rec.Type == "NS" {
			foundNS = true
		}
	}
	if !foundA || !foundNS {
		t.Fatalf("preview must render relative names and apex NS: %+v", preview.Records)
	}

	updated := env.client.json(http.MethodPut, "/api/templates/"+itoa(templateID), map[string]any{
		"name": "web-basic", "kind": "Native", "default_ttl": 300,
		"records": []map[string]any{{"name": "www", "type": "A", "content": "192.0.2.10"}},
	}, nil)
	if updated.status != http.StatusOK {
		t.Fatalf("update template: %d %s", updated.status, updated.body)
	}

	if code := env.client.json(http.MethodDelete, "/api/templates/"+itoa(templateID), nil, nil).status; code != http.StatusNoContent {
		t.Fatalf("delete template: want 204, got %d", code)
	}
	if code := env.client.json(http.MethodGet, "/api/templates/"+itoa(templateID), nil, nil).status; code != http.StatusNotFound {
		t.Fatalf("deleted template must be 404, got %d", code)
	}
	for _, action := range []string{database.ActionTemplateCreate, database.ActionTemplateUpdate, database.ActionTemplateDelete} {
		if len(env.auditByAction(action)) == 0 {
			t.Fatalf("%s must be audited", action)
		}
	}
}

func TestApplyTemplateIsIdempotent(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	var created map[string]any
	env.client.json(http.MethodPost, "/api/templates", map[string]any{
		"name":        "merge-test",
		"kind":        "Native",
		"default_ttl": 600,
		"nameservers": []string{"ns1.example.net."},
		"records": []map[string]any{
			{"name": "www", "type": "A", "content": "192.0.2.9"},
			{"name": "@", "type": "MX", "content": "10 mail.example.net."},
		},
	}, &created)
	templateID := int64(created["id"].(float64))

	// Сухой прогон ничего не меняет.
	var dryRun struct {
		Added   int  `json:"added"`
		DryRun  bool `json:"dry_run"`
		Skipped int  `json:"skipped"`
	}
	resp := env.client.json(http.MethodPost, "/api/zones/example.org./apply-template",
		map[string]any{"template_id": templateID, "mode": "dry_run"}, &dryRun)
	if resp.status != http.StatusOK {
		t.Fatalf("dry run: %d %s", resp.status, resp.body)
	}
	if !dryRun.DryRun || dryRun.Added != 3 {
		t.Fatalf("dry run must plan 3 records (NS+MX+A), got %+v", dryRun)
	}

	// Применение.
	var applied struct {
		Added   int `json:"added"`
		Skipped int `json:"skipped"`
	}
	resp = env.client.json(http.MethodPost, "/api/zones/example.org./apply-template",
		map[string]any{"template_id": templateID, "mode": "merge"}, &applied)
	if resp.status != http.StatusOK {
		t.Fatalf("apply: %d %s", resp.status, resp.body)
	}
	if applied.Added != 3 || applied.Skipped != 0 {
		t.Fatalf("want 3 added / 0 skipped, got %+v", applied)
	}

	var detail struct {
		Records []map[string]any `json:"records"`
	}
	env.client.json(http.MethodGet, "/api/zones/example.org.", nil, &detail)
	contents := map[string]bool{}
	for _, rec := range detail.Records {
		contents[rec["name"].(string)+"|"+rec["type"].(string)+"|"+rec["content"].(string)] = true
	}
	for _, want := range []string{
		"www.example.org.|A|192.0.2.9",
		"example.org.|MX|10 mail.example.net.",
		"example.org.|NS|ns1.example.net.",
	} {
		if !contents[want] {
			t.Fatalf("record %q missing after apply: %v", want, contents)
		}
	}

	// Повторное применение идемпотентно.
	env.client.json(http.MethodPost, "/api/zones/example.org./apply-template",
		map[string]any{"template_id": templateID, "mode": "merge"}, &applied)
	if applied.Added != 0 || applied.Skipped != 3 {
		t.Fatalf("second apply must be a no-op, got %+v", applied)
	}

	// Аудит пишется только на реальную мутацию: dry-run и повторный
	// no-op merge в журнал не попадают.
	if n := len(env.auditByAction(database.ActionZoneApplyTpl)); n != 1 {
		t.Fatalf("only the real mutation must be audited (1), got %d", n)
	}
}

func TestBulkCreateZones(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	var out struct {
		Created int `json:"created"`
		Failed  int `json:"failed"`
		Results []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
			Error  string `json:"error"`
		} `json:"results"`
	}
	resp := env.client.json(http.MethodPost, "/api/zones/bulk", map[string]any{
		"names":       []string{"one.local", "two.local", "bad..name"},
		"kind":        "Native",
		"nameservers": []string{"ns1.example.net."},
	}, &out)
	if resp.status != http.StatusOK {
		t.Fatalf("bulk: %d %s", resp.status, resp.body)
	}
	if out.Created != 2 || out.Failed != 1 || len(out.Results) != 3 {
		t.Fatalf("unexpected bulk result: %+v", out)
	}
	if out.Results[0].Status != "created" || out.Results[2].Status != "failed" || out.Results[2].Error == "" {
		t.Fatalf("per-name results wrong: %+v", out.Results)
	}

	var zones []map[string]any
	env.client.json(http.MethodGet, "/api/zones", nil, &zones)
	if len(zones) != 3 {
		t.Fatalf("want 3 zones after bulk create, got %d", len(zones))
	}
	if len(env.auditByAction(database.ActionZoneBulkCreate)) != 1 {
		t.Fatal("bulk create must be audited")
	}
	if len(env.auditByAction(database.ActionZoneCreate)) != 3 {
		t.Fatal("each created zone (and the failure) must be audited")
	}

	// Превышение лимита имён.
	tooMany := make([]string, 51)
	for i := range tooMany {
		tooMany[i] = "z" + itoa(int64(i)) + ".local"
	}
	if code := env.client.json(http.MethodPost, "/api/zones/bulk", map[string]any{
		"names": tooMany, "kind": "Native",
	}, nil).status; code != http.StatusUnprocessableEntity {
		t.Fatalf("more than 50 names must be 422, got %d", code)
	}
}
