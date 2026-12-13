package handlers_test

import (
	"net/http"
	"strings"
	"testing"

	"pdns-panel/config"
	"pdns-panel/database"
)

// ---------------------------------------------------------------------------
// P2.1: комментарии к RRSet
// ---------------------------------------------------------------------------

func TestCommentsFlow(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	// Комментарий к несуществующему набору записей невозможен.
	missing := env.client.json(http.MethodPut, "/api/zones/example.org./comments", map[string]any{
		"name": "nowhere", "type": "A",
		"comments": []map[string]any{{"content": "текст"}},
	}, nil)
	if missing.status != http.StatusNotFound {
		t.Fatalf("comments for a missing rrset must be 404, got %d", missing.status)
	}

	// Комментарии к apex NS (набор существует).
	resp := env.client.json(http.MethodPut, "/api/zones/example.org./comments", map[string]any{
		"name": "@", "type": "NS",
		"comments": []map[string]any{
			{"content": "служебные NS", "account": "admin"},
			{"content": "не трогать", "account": ""},
		},
	}, nil)
	if resp.status != http.StatusOK {
		t.Fatalf("set comments: %d %s", resp.status, resp.body)
	}

	var detail struct {
		Comments []map[string]any `json:"comments"`
		Records  []map[string]any `json:"records"`
	}
	env.client.json(http.MethodGet, "/api/zones/example.org.", nil, &detail)
	if len(detail.Comments) != 2 {
		t.Fatalf("zone detail must expose comments, got %d: %v", len(detail.Comments), detail.Comments)
	}
	first := detail.Comments[0]
	if first["name"] != "example.org." || first["type"] != "NS" || first["content"] != "служебные NS" {
		t.Fatalf("unexpected comment: %v", first)
	}
	if len(detail.Records) != 2 {
		t.Fatalf("comments must not change records: %v", detail.Records)
	}

	// Пустой текст запрещён.
	empty := env.client.json(http.MethodPut, "/api/zones/example.org./comments", map[string]any{
		"name": "@", "type": "NS", "comments": []map[string]any{{"content": "   "}},
	}, nil)
	if empty.status != http.StatusUnprocessableEntity {
		t.Fatalf("empty comment must be 422, got %d", empty.status)
	}

	// Замена списка и полное удаление.
	env.client.json(http.MethodPut, "/api/zones/example.org./comments", map[string]any{
		"name": "@", "type": "NS", "comments": []map[string]any{{"content": "один"}},
	}, nil)
	env.client.json(http.MethodGet, "/api/zones/example.org.", nil, &detail)
	if len(detail.Comments) != 1 || detail.Comments[0]["content"] != "один" {
		t.Fatalf("comments must be replaced: %v", detail.Comments)
	}

	env.client.json(http.MethodPut, "/api/zones/example.org./comments", map[string]any{
		"name": "@", "type": "NS", "comments": []map[string]any{},
	}, nil)
	env.client.json(http.MethodGet, "/api/zones/example.org.", nil, &detail)
	if len(detail.Comments) != 0 {
		t.Fatalf("comments must be removed: %v", detail.Comments)
	}

	if n := len(env.auditByAction(database.ActionCommentUpdate)); n != 4 {
		t.Fatalf("want 4 comment audit rows (3 success + 1 failure), got %d", n)
	}
}

// ---------------------------------------------------------------------------
// P2.3: массовые операции с записями
// ---------------------------------------------------------------------------

func TestBulkRecordsOperations(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	bulk := func(body map[string]any) (int, map[string]any) {
		var out map[string]any
		resp := env.client.json(http.MethodPost, "/api/zones/example.org./records/bulk", body, &out)
		return resp.status, out
	}

	// Сухой прогон: план без изменений.
	status, out := bulk(map[string]any{
		"action": "create", "dry_run": true,
		"records": []map[string]any{
			{"name": "www", "type": "A", "ttl": 300, "content": "192.0.2.1"},
			{"name": "www", "type": "A", "ttl": 300, "content": "192.0.2.2"},
			{"name": "bad", "type": "A", "content": "300.1.1.1"},
		},
	})
	if status != http.StatusOK {
		t.Fatalf("dry run: %d", status)
	}
	if out["dry_run"] != true || out["applied"] != float64(0) {
		t.Fatalf("dry run must not apply changes: %v", out)
	}
	if len(out["planned"].([]any)) != 2 {
		t.Fatalf("plan must contain 2 valid records: %v", out["planned"])
	}
	errorsList, _ := out["errors"].([]any)
	if len(errorsList) != 1 {
		t.Fatalf("invalid record must be reported: %v", out["errors"])
	}
	if idx := errorsList[0].(map[string]any)["index"]; idx != float64(2) {
		t.Fatalf("error must point to the row index: %v", errorsList[0])
	}

	// Зона не изменилась после сухого прогона.
	var detail struct {
		Records []map[string]any `json:"records"`
	}
	env.client.json(http.MethodGet, "/api/zones/example.org.", nil, &detail)
	if len(detail.Records) != 2 {
		t.Fatalf("dry run changed the zone: %v", detail.Records)
	}

	// Реальное создание.
	status, out = bulk(map[string]any{
		"action": "create",
		"records": []map[string]any{
			{"name": "www", "type": "A", "ttl": 300, "content": "192.0.2.1"},
			{"name": "www", "type": "A", "ttl": 300, "content": "192.0.2.2"},
			{"name": "mail", "type": "A", "ttl": 600, "content": "192.0.2.3"},
			{"name": "www", "type": "A", "ttl": 300, "content": "192.0.2.1"}, // дубликат
		},
	})
	if status != http.StatusOK || out["applied"] != float64(3) || out["skipped"] != float64(1) {
		t.Fatalf("unexpected create result: %d %v", status, out)
	}

	env.client.json(http.MethodGet, "/api/zones/example.org.", nil, &detail)
	if len(detail.Records) != 5 {
		t.Fatalf("want 5 records after bulk create, got %d", len(detail.Records))
	}

	// Смена TTL у двух наборов сразу.
	status, out = bulk(map[string]any{
		"action": "set_ttl", "ttl": 60,
		"records": []map[string]any{
			{"name": "www", "type": "A"},
			{"name": "mail", "type": "A"},
			{"name": "ghost", "type": "A"},
		},
	})
	if status != http.StatusOK || out["applied"] != float64(2) {
		t.Fatalf("unexpected set_ttl result: %d %v", status, out)
	}
	if len(out["errors"].([]any)) != 1 {
		t.Fatalf("missing rrset must be reported as an error: %v", out["errors"])
	}

	// Отключение записей.
	status, out = bulk(map[string]any{
		"action": "set_disabled", "disabled": true,
		"records": []map[string]any{{"name": "www", "type": "A"}},
	})
	if status != http.StatusOK || out["applied"] != float64(1) {
		t.Fatalf("unexpected set_disabled result: %d %v", status, out)
	}
	env.client.json(http.MethodGet, "/api/zones/example.org.", nil, &detail)
	disabled := 0
	ttl := 0
	for _, rec := range detail.Records {
		if rec["name"] == "www.example.org." {
			if rec["disabled"] == true {
				disabled++
			}
			ttl = int(rec["ttl"].(float64))
		}
	}
	if disabled != 2 || ttl != 60 {
		t.Fatalf("bulk changes not applied: disabled=%d ttl=%d", disabled, ttl)
	}

	// Удаление двух значений одним запросом.
	status, out = bulk(map[string]any{
		"action": "delete",
		"records": []map[string]any{
			{"name": "www", "type": "A", "content": "192.0.2.1"},
			{"name": "www", "type": "A", "content": "192.0.2.2"},
		},
	})
	if status != http.StatusOK || out["applied"] != float64(2) {
		t.Fatalf("unexpected delete result: %d %v", status, out)
	}
	env.client.json(http.MethodGet, "/api/zones/example.org.", nil, &detail)
	for _, rec := range detail.Records {
		if rec["name"] == "www.example.org." {
			t.Fatalf("www records must be deleted: %v", rec)
		}
	}

	// Инварианты зоны защищают apex.
	protected := env.client.json(http.MethodPost, "/api/zones/example.org./records/bulk", map[string]any{
		"action": "delete",
		"records": []map[string]any{
			{"name": "@", "type": "NS", "content": "ns1.example.org."},
		},
	}, nil)
	if protected.status != http.StatusUnprocessableEntity {
		t.Fatalf("removing the last apex NS must be 422, got %d", protected.status)
	}

	// Неизвестное действие и слишком большой список.
	if code, _ := bulk(map[string]any{"action": "drop", "records": []map[string]any{{"name": "a", "type": "A"}}}); code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown action must be 422, got %d", code)
	}
	huge := make([]map[string]any, 1001)
	for i := range huge {
		huge[i] = map[string]any{"name": "x", "type": "A", "content": "192.0.2.1"}
	}
	if code, _ := bulk(map[string]any{"action": "create", "records": huge}); code != http.StatusUnprocessableEntity {
		t.Fatalf("too many records must be 422, got %d", code)
	}

	if n := len(env.auditByAction(database.ActionRecordBulk)); n < 4 {
		t.Fatalf("bulk operations must be audited, got %d", n)
	}
}

// ---------------------------------------------------------------------------
// P2.4: откат изменения из аудита
// ---------------------------------------------------------------------------

func TestAuditRollback(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	createRecord := func(name, content string) {
		resp := env.client.json(http.MethodPost, "/api/zones/example.org./records", map[string]any{
			"name": name, "type": "A", "ttl": 300, "content": content}, nil)
		if resp.status != http.StatusCreated {
			t.Fatalf("create record: %d %s", resp.status, resp.body)
		}
	}
	rollback := func(id int64, body map[string]any) (int, map[string]any) {
		var out map[string]any
		resp := env.client.json(http.MethodPost, "/api/audit/"+itoa(id)+"/rollback", body, &out)
		return resp.status, out
	}
	recordsOf := func(name string) []string {
		var detail struct {
			Records []map[string]any `json:"records"`
		}
		env.client.json(http.MethodGet, "/api/zones/example.org.", nil, &detail)
		out := []string{}
		for _, rec := range detail.Records {
			if rec["name"] == name {
				out = append(out, rec["content"].(string))
			}
		}
		return out
	}

	// Откат создания записи удаляет её.
	createRecord("rb1", "192.0.2.10")
	creates := env.auditByAction(database.ActionRecordCreate)
	if len(creates) != 1 {
		t.Fatalf("want 1 create audit entry, got %d", len(creates))
	}
	status, out := rollback(creates[0].ID, nil)
	if status != http.StatusOK {
		t.Fatalf("rollback of create must succeed: %d %v", status, out)
	}
	if got := recordsOf("rb1.example.org."); len(got) != 0 {
		t.Fatalf("rollback must remove the record: %v", got)
	}

	// Откат изменения возвращает прежнее значение.
	createRecord("rb2", "192.0.2.20")
	upd := env.client.json(http.MethodPut, "/api/zones/example.org./records", map[string]any{
		"old": map[string]any{"name": "rb2", "type": "A", "content": "192.0.2.20"},
		"new": map[string]any{"name": "rb2", "type": "A", "ttl": 300, "content": "192.0.2.99"},
	}, nil)
	if upd.status != http.StatusOK {
		t.Fatalf("update record: %d %s", upd.status, upd.body)
	}
	updates := env.auditByAction(database.ActionRecordUpdate)
	status, out = rollback(updates[0].ID, nil)
	if status != http.StatusOK {
		t.Fatalf("rollback of update must succeed: %d %v", status, out)
	}
	if got := recordsOf("rb2.example.org."); len(got) != 1 || got[0] != "192.0.2.20" {
		t.Fatalf("rollback must restore the previous value: %v", got)
	}

	// Если состояние изменилось после операции — нужен force.
	createRecord("rb3", "192.0.2.30")
	firstUpdate := env.client.json(http.MethodPut, "/api/zones/example.org./records", map[string]any{
		"old": map[string]any{"name": "rb3", "type": "A", "content": "192.0.2.30"},
		"new": map[string]any{"name": "rb3", "type": "A", "ttl": 300, "content": "192.0.2.31"},
	}, nil)
	if firstUpdate.status != http.StatusOK {
		t.Fatalf("first update failed: %d", firstUpdate.status)
	}
	env.client.json(http.MethodPut, "/api/zones/example.org./records", map[string]any{
		"old": map[string]any{"name": "rb3", "type": "A", "content": "192.0.2.31"},
		"new": map[string]any{"name": "rb3", "type": "A", "ttl": 300, "content": "192.0.2.32"},
	}, nil)

	// Берём именно первое изменение (30 → 31): текущее состояние уже 32,
	// поэтому откат без force должен отказать.
	var target *database.AuditEntry
	for i := range env.auditByAction(database.ActionRecordUpdate) {
		entry := env.auditByAction(database.ActionRecordUpdate)[i]
		if entry.OldValue != nil && strings.Contains(*entry.OldValue, "192.0.2.30") {
			target = &entry
			break
		}
	}
	if target == nil {
		t.Fatal("audit entry for the first update not found")
	}
	status, out = rollback(target.ID, nil)
	if status != http.StatusConflict {
		t.Fatalf("changed state must give 409, got %d %v", status, out)
	}
	status, out = rollback(target.ID, map[string]any{"force": true})
	if status != http.StatusOK {
		t.Fatalf("forced rollback must succeed: %d %v", status, out)
	}
	if got := recordsOf("rb3.example.org."); len(got) != 1 || got[0] != "192.0.2.30" {
		t.Fatalf("forced rollback must restore 192.0.2.30: %v", got)
	}

	// Неподдерживаемое действие.
	zoneAudit := env.auditByAction(database.ActionZoneCreate)
	if len(zoneAudit) == 0 {
		env.client.json(http.MethodPost, "/api/zones", map[string]any{
			"name": "rb-zone.local", "kind": "Native", "nameservers": []string{"ns1.example.net."}}, nil)
		zoneAudit = env.auditByAction(database.ActionZoneCreate)
	}
	if code, _ := rollback(zoneAudit[0].ID, nil); code != http.StatusUnprocessableEntity {
		t.Fatalf("zone.create must not be rollbackable, got %d", code)
	}

	// Несуществующая запись аудита.
	if code, _ := rollback(999999, nil); code != http.StatusNotFound {
		t.Fatalf("missing audit entry must be 404, got %d", code)
	}

	// Обычный пользователь не может откатывать.
	var created map[string]any
	env.client.json(http.MethodPost, "/api/users", map[string]any{
		"username": "rb-user", "password": "rb-user-password", "role": "user"}, &created)
	plain := &testClient{t: t, srv: env.srv, cookies: map[string]string{}}
	plain.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": "rb-user", "password": "rb-user-password"}, nil)
	resp := plain.json(http.MethodPost, "/api/audit/"+itoa(creates[0].ID)+"/rollback", map[string]any{}, nil)
	if resp.status != http.StatusForbidden {
		t.Fatalf("rollback must be admin-only, got %d", resp.status)
	}

	if auditSuccessCount(env, database.ActionRollback) != 3 {
		t.Fatalf("rollbacks must be audited, got %d", auditSuccessCount(env, database.ActionRollback))
	}
}

// ---------------------------------------------------------------------------
// P2.2 / P2.5: метрики и SMTP
// ---------------------------------------------------------------------------

func TestMetricsEndpoint(t *testing.T) {
	env := newTestEnvWith(t, func(cfg *config.Config) {
		cfg.Metrics.Enabled = true
		cfg.Metrics.Token = "metrics-token"
	})
	env.mustLogin(adminUser, adminPassword)
	env.client.json(http.MethodGet, "/api/zones", nil, nil)

	// Без токена — 401.
	if code := env.client.json(http.MethodGet, "/metrics", nil, nil).status; code != http.StatusUnauthorized {
		t.Fatalf("metrics without token must be 401, got %d", code)
	}

	resp := env.client.do(http.MethodGet, "/metrics", nil, map[string]string{"Authorization": "Bearer metrics-token"})
	if resp.status != http.StatusOK {
		t.Fatalf("metrics: %d %s", resp.status, resp.body)
	}
	if ct := resp.header.Get("Content-Type"); !strings.Contains(ct, "text/plain") {
		t.Fatalf("metrics must be text/plain, got %q", ct)
	}
	body := string(resp.body)
	for _, want := range []string{
		"# TYPE pdns_panel_build_info gauge",
		`pdns_panel_build_info{version="test"} 1`,
		"# TYPE pdns_panel_http_requests_total counter",
		`pdns_panel_http_requests_total{method="GET",path="/api/zones",status="2xx"}`,
		"# TYPE pdns_panel_pdns_requests_total counter",
		"# TYPE pdns_panel_audit_entries_total counter",
		"# TYPE pdns_panel_sessions_active gauge",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics must contain %q:\n%s", want, body)
		}
	}
	// Метрики PowerDNS должны быть с низкой кардинальностью (без имён зон).
	if strings.Contains(body, "operation=\"GET /zones/example.org.\"") {
		t.Fatalf("pdns metrics must use path templates:\n%s", body)
	}
}

func TestMetricsDisabledByDefault(t *testing.T) {
	env := newTestEnv(t)
	if code := env.client.json(http.MethodGet, "/metrics", nil, nil).status; code != http.StatusNotFound {
		t.Fatalf("metrics must be unavailable by default, got %d", code)
	}

	var caps struct {
		Features map[string]bool `json:"features"`
	}
	env.mustLogin(adminUser, adminPassword)
	env.client.json(http.MethodGet, "/api/capabilities", nil, &caps)
	if caps.Features["metrics"] || caps.Features["smtp"] {
		t.Fatalf("metrics/smtp must be reported as disabled: %v", caps.Features)
	}
}

func TestNotificationTestEndpoint(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	// SMTP выключен — понятная ошибка.
	resp := env.client.json(http.MethodPost, "/api/notifications/test", map[string]any{"to": "admin@example.org"}, nil)
	if resp.status != http.StatusNotImplemented {
		t.Fatalf("disabled SMTP must be 501, got %d", resp.status)
	}
	if !strings.Contains(string(resp.body), "SMTP") {
		t.Fatalf("error must explain SMTP configuration: %s", resp.body)
	}

	// Обычному пользователю недоступно.
	var created map[string]any
	env.client.json(http.MethodPost, "/api/users", map[string]any{
		"username": "mailer-user", "password": "mailer-password", "role": "user"}, &created)
	plain := &testClient{t: t, srv: env.srv, cookies: map[string]string{}}
	plain.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": "mailer-user", "password": "mailer-password"}, nil)
	if code := plain.json(http.MethodPost, "/api/notifications/test", map[string]any{"to": "a@b.c"}, nil).status; code != http.StatusForbidden {
		t.Fatalf("notification test must be admin-only, got %d", code)
	}

	// Ошибки конфигурации/валидации на включённом SMTP проверяются отдельно:
	// SMTP включён, но сервер недоступен → 502 с пояснением.
	broken := newTestEnvWith(t, func(cfg *config.Config) {
		cfg.SMTP.Enabled = true
		cfg.SMTP.Host = "127.0.0.1"
		cfg.SMTP.Port = 1 // заведомо закрытый порт
		cfg.SMTP.From = "panel@example.org"
		cfg.SMTP.TLS = "none"
		cfg.SMTP.TimeoutSeconds = 2
	})
	broken.mustLogin(adminUser, adminPassword)
	bad := broken.client.json(http.MethodPost, "/api/notifications/test", map[string]any{"to": "not-an-email"}, nil)
	if bad.status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid address must be 422, got %d", bad.status)
	}
	failed := broken.client.json(http.MethodPost, "/api/notifications/test", map[string]any{"to": "admin@example.org"}, nil)
	if failed.status != http.StatusBadGateway {
		t.Fatalf("unreachable SMTP must be 502, got %d (%s)", failed.status, failed.body)
	}

	var caps struct {
		Features map[string]bool `json:"features"`
	}
	broken.client.json(http.MethodGet, "/api/capabilities", nil, &caps)
	if !caps.Features["smtp"] {
		t.Fatal("smtp capability must be reported as enabled")
	}
}

// ---------------------------------------------------------------------------
// P2: e-mail пользователя
// ---------------------------------------------------------------------------

func TestUserEmailSupport(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	// Создание пользователя с адресом и проверка в списке.
	var created map[string]any
	resp := env.client.json(http.MethodPost, "/api/users", map[string]any{
		"username": "mail-user", "password": "mail-user-password", "role": "user",
		"email": "mail-user@example.org",
	}, &created)
	if resp.status != http.StatusCreated {
		t.Fatalf("create user: %d %s", resp.status, resp.body)
	}
	if created["email"] != "mail-user@example.org" {
		t.Fatalf("email must be returned: %v", created)
	}

	// Некорректный адрес.
	bad := env.client.json(http.MethodPost, "/api/users", map[string]any{
		"username": "bad-mail", "password": "bad-mail-password", "role": "user", "email": "no-at-sign"}, nil)
	if bad.status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid email must be 422, got %d", bad.status)
	}

	// Изменение адреса администратором.
	userID := int64(created["id"].(float64))
	updated := env.client.json(http.MethodPut, "/api/users/"+itoa(userID), map[string]any{
		"email": "new-mail@example.org"}, nil)
	if updated.status != http.StatusOK || !strings.Contains(string(updated.body), "new-mail@example.org") {
		t.Fatalf("admin must update email: %d %s", updated.status, updated.body)
	}

	// Пользователь меняет свой адрес сам.
	own := &testClient{t: t, srv: env.srv, cookies: map[string]string{}}
	var me map[string]any
	own.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": "mail-user", "password": "mail-user-password"}, &me)
	if me["email"] != "new-mail@example.org" {
		t.Fatalf("login response must contain email: %v", me)
	}
	profile := own.json(http.MethodPut, "/api/auth/me", map[string]any{"email": "self@example.org"}, nil)
	if profile.status != http.StatusOK || !strings.Contains(string(profile.body), "self@example.org") {
		t.Fatalf("profile email update failed: %d %s", profile.status, profile.body)
	}
	if code := own.json(http.MethodPut, "/api/auth/me", map[string]any{"email": "broken"}, nil).status; code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid profile email must be 422, got %d", code)
	}
}
