package handlers_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"pdns-panel/auth"
	"pdns-panel/database"
)

// ---------------------------------------------------------------------------
// P1.2: двухфакторная аутентификация
// ---------------------------------------------------------------------------

func TestTOTPFullFlow(t *testing.T) {
	env := newTestEnv(t)

	// Флаг обязательной смены пароля проверяется отдельным тестом; здесь
	// снимаем его, чтобы тестировать именно двухфакторную аутентификацию.
	if _, err := env.db.Exec("UPDATE users SET must_change_password = 0 WHERE username = ?", adminUser); err != nil {
		t.Fatalf("reset must_change_password: %v", err)
	}

	var login map[string]any
	env.client.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": adminUser, "password": adminPassword}, &login)
	if login["totp_enabled"] != false {
		t.Fatalf("2FA must be off initially: %v", login)
	}

	// Настройка: секрет и QR.
	var setup struct {
		Secret     string `json:"secret"`
		OtpauthURL string `json:"otpauth_url"`
		QRDataURL  string `json:"qr_data_url"`
	}
	resp := env.client.json(http.MethodPost, "/api/auth/totp/setup", nil, &setup)
	if resp.status != http.StatusOK {
		t.Fatalf("setup: %d %s", resp.status, resp.body)
	}
	if setup.Secret == "" || !strings.HasPrefix(setup.OtpauthURL, "otpauth://totp/") ||
		!strings.HasPrefix(setup.QRDataURL, "data:image/png;base64,") {
		t.Fatalf("unexpected setup response: %+v", setup)
	}

	// Пока не подтверждено — вход без 2FA.
	var stillPlain map[string]any
	env.client.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": adminUser, "password": adminPassword}, &stillPlain)
	if stillPlain["totp_required"] == true {
		t.Fatal("unconfirmed secret must not require 2FA")
	}

	// Неверный код не подтверждает.
	bad := env.client.json(http.MethodPost, "/api/auth/totp/confirm", map[string]string{"code": "000000"}, nil)
	if bad.status != http.StatusUnprocessableEntity {
		t.Fatalf("wrong code must be 422, got %d", bad.status)
	}

	code, err := auth.TOTPCode(setup.Secret, time.Now())
	if err != nil {
		t.Fatalf("totp code: %v", err)
	}
	var confirmed struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	resp = env.client.json(http.MethodPost, "/api/auth/totp/confirm", map[string]string{"code": code}, &confirmed)
	if resp.status != http.StatusOK {
		t.Fatalf("confirm: %d %s", resp.status, resp.body)
	}
	if len(confirmed.RecoveryCodes) != 10 {
		t.Fatalf("want 10 recovery codes, got %d", len(confirmed.RecoveryCodes))
	}

	var status struct {
		Enabled           bool `json:"enabled"`
		Confirmed         bool `json:"confirmed"`
		RecoveryCodesLeft int  `json:"recovery_codes_left"`
	}
	env.client.json(http.MethodGet, "/api/auth/totp", nil, &status)
	if !status.Enabled || !status.Confirmed || status.RecoveryCodesLeft != 10 {
		t.Fatalf("unexpected 2FA status: %+v", status)
	}

	// Теперь вход требует второй фактор.
	env.client.cookies = map[string]string{}
	var step1 map[string]any
	resp = env.client.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": adminUser, "password": adminPassword}, &step1)
	if resp.status != http.StatusOK || step1["totp_required"] != true {
		t.Fatalf("login must require 2FA: %d %v", resp.status, step1)
	}
	if env.client.cookies[auth.AccessCookieName] != "" {
		t.Fatal("no session cookie must be issued before the second factor")
	}

	// Неверный код — 401 и запись в аудите.
	wrong := env.client.json(http.MethodPost, "/api/auth/totp", map[string]string{"code": "123456"}, nil)
	if wrong.status != http.StatusUnauthorized {
		t.Fatalf("wrong 2FA code must be 401, got %d", wrong.status)
	}
	if len(env.auditByAction(database.ActionTOTPFailed)) != 1 {
		t.Fatal("failed 2FA must be audited")
	}

	// Верный код.
	code, _ = auth.TOTPCode(setup.Secret, time.Now())
	var user map[string]any
	resp = env.client.json(http.MethodPost, "/api/auth/totp", map[string]string{"code": code}, &user)
	if resp.status != http.StatusOK {
		t.Fatalf("2FA login: %d %s", resp.status, resp.body)
	}
	if user["totp_enabled"] != true {
		t.Fatalf("user must report 2FA enabled: %v", user)
	}
	if env.client.cookies[auth.AccessCookieName] == "" {
		t.Fatal("session cookie must be issued after 2FA")
	}

	// Резервный код работает один раз.
	env.client.cookies = map[string]string{}
	env.client.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": adminUser, "password": adminPassword}, nil)
	resp = env.client.json(http.MethodPost, "/api/auth/totp",
		map[string]string{"recovery_code": strings.ToLower(confirmed.RecoveryCodes[0])}, &user)
	if resp.status != http.StatusOK {
		t.Fatalf("recovery code login: %d %s", resp.status, resp.body)
	}
	env.client.json(http.MethodGet, "/api/auth/totp", nil, &status)
	if status.RecoveryCodesLeft != 9 {
		t.Fatalf("recovery code must be consumed, left %d", status.RecoveryCodesLeft)
	}

	env.client.cookies = map[string]string{}
	env.client.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": adminUser, "password": adminPassword}, nil)
	reused := env.client.json(http.MethodPost, "/api/auth/totp",
		map[string]string{"recovery_code": confirmed.RecoveryCodes[0]}, nil)
	if reused.status != http.StatusUnauthorized {
		t.Fatalf("recovery code must not be reusable, got %d", reused.status)
	}

	// Отключение 2FA с неверным паролем запрещено.
	env.mustLogin(adminUser, adminPassword)
	if code, err := auth.TOTPCode(setup.Secret, time.Now()); err == nil {
		env.client.json(http.MethodPost, "/api/auth/totp", map[string]string{"code": code}, nil)
	}
	wrongPass := env.client.json(http.MethodDelete, "/api/auth/totp", map[string]any{"password": "nope"}, nil)
	if wrongPass.status != http.StatusForbidden {
		t.Fatalf("disable with wrong password must be 403, got %d", wrongPass.status)
	}

	resp = env.client.json(http.MethodDelete, "/api/auth/totp", map[string]any{"password": adminPassword}, nil)
	if resp.status != http.StatusNoContent {
		t.Fatalf("disable 2FA: %d %s", resp.status, resp.body)
	}
	env.client.cookies = map[string]string{}
	var after map[string]any
	env.client.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": adminUser, "password": adminPassword}, &after)
	if after["totp_required"] == true {
		t.Fatal("login must not require 2FA after disabling")
	}
	if auditSuccessCount(env, database.ActionTOTPEnable) != 1 || auditSuccessCount(env, database.ActionTOTPDisable) != 1 {
		t.Fatalf("2FA enable/disable must be audited (enable=%d, disable=%d)",
			auditSuccessCount(env, database.ActionTOTPEnable),
			auditSuccessCount(env, database.ActionTOTPDisable))
	}
}

// ---------------------------------------------------------------------------
// P1.3: сессии и лимит попыток входа
// ---------------------------------------------------------------------------

func TestSessionsListAndRevokeOthers(t *testing.T) {
	env := newTestEnv(t)

	// Первая сессия.
	env.mustLogin(adminUser, adminPassword)
	var first struct {
		Sessions []struct {
			FamilyID string `json:"family_id"`
			Current  bool   `json:"current"`
			IP       string `json:"ip"`
		} `json:"sessions"`
		CurrentFamilyID string `json:"current_family_id"`
	}
	env.client.json(http.MethodGet, "/api/auth/sessions", nil, &first)
	if len(first.Sessions) != 1 || !first.Sessions[0].Current {
		t.Fatalf("want 1 current session: %+v", first)
	}

	// Вторая сессия через отдельный клиент (другой браузер).
	second := &testClient{t: t, srv: env.srv, cookies: map[string]string{}}
	var user map[string]any
	second.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": adminUser, "password": adminPassword}, &user)

	env.client.json(http.MethodGet, "/api/auth/sessions", nil, &first)
	if len(first.Sessions) != 2 {
		t.Fatalf("want 2 sessions, got %d", len(first.Sessions))
	}

	// Текущую сессию завершить нельзя.
	current := first.CurrentFamilyID
	if code := env.client.json(http.MethodDelete, "/api/auth/sessions/"+current, nil, nil).status; code != http.StatusConflict {
		t.Fatalf("revoking the current session must be 409, got %d", code)
	}

	// Завершаем все прочие.
	var revoked struct {
		Revoked int `json:"revoked"`
	}
	resp := env.client.json(http.MethodPost, "/api/auth/sessions/revoke-others", nil, &revoked)
	if resp.status != http.StatusOK || revoked.Revoked == 0 {
		t.Fatalf("revoke others: %d %+v", resp.status, revoked)
	}
	// Второй клиент потерял сессию.
	if code := second.json(http.MethodGet, "/api/zones", nil, nil).status; code != http.StatusUnauthorized {
		t.Fatalf("revoked session must not access the API, got %d", code)
	}
	if len(env.auditByAction(database.ActionSessionRevoke)) != 1 {
		t.Fatal("session revoke must be audited")
	}
}

func TestLoginRateLimit(t *testing.T) {
	env := newTestEnv(t)

	var last int
	for i := 0; i < 12; i++ {
		last = env.client.json(http.MethodPost, "/api/auth/login", map[string]string{
			"username": "nobody", "password": "wrong-password"}, nil).status
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("after many failures the limiter must return 429, got %d", last)
	}

	// Другой логин не заблокирован.
	resp := env.client.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": adminUser, "password": adminPassword}, nil)
	if resp.status != http.StatusOK {
		t.Fatalf("other login must not be limited, got %d", resp.status)
	}
}

// ---------------------------------------------------------------------------
// P1.5: API-токены
// ---------------------------------------------------------------------------

func TestAPITokensScopes(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	var readToken map[string]any
	resp := env.client.json(http.MethodPost, "/api/tokens", map[string]any{
		"name": "read-only", "scopes": "read",
	}, &readToken)
	if resp.status != http.StatusCreated {
		t.Fatalf("create token: %d %s", resp.status, resp.body)
	}
	plain, _ := readToken["token"].(string)
	if !strings.HasPrefix(plain, "pdnsp_") {
		t.Fatalf("token must have the pdnsp_ prefix, got %q", plain)
	}
	// Значение токена не должно попадать в аудит.
	for _, entry := range env.auditByAction(database.ActionAPITokenCreate) {
		if entry.NewValue != nil && strings.Contains(*entry.NewValue, plain) {
			t.Fatal("token value leaked into the audit log")
		}
	}

	// Bearer-запрос без CSRF-заголовков работает.
	bearer := &testClient{t: t, srv: env.srv, cookies: map[string]string{}}
	req := func(method, path string, body any) response {
		return bearer.do(method, path, body, map[string]string{"Authorization": "Bearer " + plain})
	}
	if code := req(http.MethodGet, "/api/zones", nil).status; code != http.StatusOK {
		t.Fatalf("read token must list zones, got %d", code)
	}
	// Токену read запрещены изменения.
	write := req(http.MethodPost, "/api/zones", map[string]any{"name": "token-test.local", "kind": "Native"})
	if write.status != http.StatusForbidden {
		t.Fatalf("read token must not mutate, got %d", write.status)
	}
	// Админ-раздел недоступен.
	if code := req(http.MethodGet, "/api/users", nil).status; code != http.StatusForbidden {
		t.Fatalf("read token must not access /users, got %d", code)
	}

	// Токен с областью admin получает доступ к админ-разделам.
	var adminToken map[string]any
	env.client.json(http.MethodPost, "/api/tokens", map[string]any{
		"name": "full", "scopes": "admin", "expires_in_days": 1,
	}, &adminToken)
	plainAdmin, _ := adminToken["token"].(string)
	bearer.cookies = map[string]string{}
	if code := bearer.do(http.MethodGet, "/api/users", nil, map[string]string{"Authorization": "Bearer " + plainAdmin}).status; code != http.StatusOK {
		t.Fatalf("admin token must access /users, got %d", code)
	}

	// Недействительный токен.
	bad := env.client.do(http.MethodGet, "/api/zones", nil, map[string]string{"Authorization": "Bearer pdnsp_deadbeef"})
	if bad.status != http.StatusUnauthorized {
		t.Fatalf("invalid token must be 401, got %d", bad.status)
	}

	// Удаление токена сразу его отключает.
	id := int64(readToken["id"].(float64))
	if code := env.client.json(http.MethodDelete, "/api/tokens/"+itoa(id), nil, nil).status; code != http.StatusNoContent {
		t.Fatalf("delete token: got %d", code)
	}
	if code := req(http.MethodGet, "/api/zones", nil).status; code != http.StatusUnauthorized {
		t.Fatalf("deleted token must stop working, got %d", code)
	}
	if len(env.auditByAction(database.ActionAPITokenDelete)) != 1 {
		t.Fatal("token deletion must be audited")
	}
}

// ---------------------------------------------------------------------------
// P1.1: per-zone ACL и группы
// ---------------------------------------------------------------------------

func TestZoneACLForRegularUser(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	// Вторая зона, к которой доступа не будет.
	env.client.json(http.MethodPost, "/api/zones", map[string]any{
		"name": "secret.local", "kind": "Native", "nameservers": []string{"ns1.example.net."},
	}, nil)

	var created map[string]any
	env.client.json(http.MethodPost, "/api/users", map[string]any{
		"username": "limited", "password": "limited-password", "role": "user",
	}, &created)
	limitedID := int64(created["id"].(float64))

	// По умолчанию прав нет вообще.
	limited := &testClient{t: t, srv: env.srv, cookies: map[string]string{}}
	limited.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": "limited", "password": "limited-password"}, nil)

	var zones []map[string]any
	limited.json(http.MethodGet, "/api/zones", nil, &zones)
	if len(zones) != 0 {
		t.Fatalf("user without permissions must see no zones, got %v", zones)
	}
	if code := limited.json(http.MethodGet, "/api/zones/example.org.", nil, nil).status; code != http.StatusForbidden {
		t.Fatalf("no access must be 403, got %d", code)
	}

	// Право read только на example.org.
	env.client.json(http.MethodPut, "/api/users/"+itoa(limitedID)+"/permissions", map[string]any{
		"permissions": []map[string]string{{"zone": "example.org.", "permission": "read"}},
	}, nil)

	limited.json(http.MethodGet, "/api/zones", nil, &zones)
	if len(zones) != 1 || zones[0]["id"] != "example.org." {
		t.Fatalf("read permission must expose exactly one zone: %v", zones)
	}

	var detail map[string]any
	if code := limited.json(http.MethodGet, "/api/zones/example.org.", nil, &detail).status; code != http.StatusOK {
		t.Fatalf("read must allow zone details, got %d", code)
	}
	if code := limited.json(http.MethodGet, "/api/zones/secret.local.", nil, nil).status; code != http.StatusForbidden {
		t.Fatalf("read must not open other zones, got %d", code)
	}
	// read не даёт изменений.
	if code := limited.json(http.MethodPost, "/api/zones/example.org./records", map[string]any{
		"name": "www", "type": "A", "content": "192.0.2.1"}, nil).status; code != http.StatusForbidden {
		t.Fatalf("read must not allow record changes, got %d", code)
	}
	if code := limited.json(http.MethodGet, "/api/zones/example.org./export", nil, nil).status; code != http.StatusOK {
		t.Fatalf("read must allow export, got %d", code)
	}

	// Право write даёт изменения.
	env.client.json(http.MethodPut, "/api/users/"+itoa(limitedID)+"/permissions", map[string]any{
		"permissions": []map[string]string{{"zone": "example.org.", "permission": "write"}},
	}, nil)
	if code := limited.json(http.MethodPost, "/api/zones/example.org./records", map[string]any{
		"name": "www", "type": "A", "ttl": 300, "content": "192.0.2.1"}, nil).status; code != http.StatusCreated {
		t.Fatalf("write must allow record creation, got %d", code)
	}

	// Эффективные права видны администратору с источником.
	var perms struct {
		Permissions []map[string]string `json:"permissions"`
		Effective   []map[string]string `json:"effective"`
	}
	env.client.json(http.MethodGet, "/api/users/"+itoa(limitedID)+"/permissions", nil, &perms)
	if len(perms.Permissions) != 1 || len(perms.Effective) != 1 {
		t.Fatalf("unexpected permissions: %+v", perms)
	}
	if perms.Effective[0]["source"] != "user" {
		t.Fatalf("effective permission must point to its source: %+v", perms.Effective)
	}

	// Поиск тоже фильтруется по правам.
	var search struct {
		Items []map[string]any `json:"items"`
	}
	limited.json(http.MethodGet, "/api/search?q=local", nil, &search)
	for _, item := range search.Items {
		zone, _ := item["zone_id"].(string)
		if zone == "secret.local." {
			t.Fatalf("search must not leak zones without access: %v", item)
		}
	}
}

func TestGroupsGrantZoneAccess(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	var user map[string]any
	env.client.json(http.MethodPost, "/api/users", map[string]any{
		"username": "groupie", "password": "groupie-password", "role": "user",
	}, &user)
	userID := int64(user["id"].(float64))

	var group map[string]any
	resp := env.client.json(http.MethodPost, "/api/groups", map[string]any{
		"name": "dns-operators", "description": "Дежурная смена",
	}, &group)
	if resp.status != http.StatusCreated {
		t.Fatalf("create group: %d %s", resp.status, resp.body)
	}
	groupID := int64(group["id"].(float64))

	// Дубликат имени.
	if code := env.client.json(http.MethodPost, "/api/groups", map[string]any{
		"name": "DNS-OPERATORS"}, nil).status; code != http.StatusConflict {
		t.Fatalf("duplicate group name must be 409, got %d", code)
	}

	// Участники + права через группу.
	if code := env.client.json(http.MethodPut, "/api/groups/"+itoa(groupID)+"/members", map[string]any{
		"user_ids": []int64{userID}}, nil).status; code != http.StatusOK {
		t.Fatalf("set members failed: %d", code)
	}
	if code := env.client.json(http.MethodPut, "/api/groups/"+itoa(groupID)+"/permissions", map[string]any{
		"permissions": []map[string]string{{"zone": "example.org.", "permission": "write"}},
	}, nil).status; code != http.StatusOK {
		t.Fatalf("set group permissions failed: %d", code)
	}

	member := &testClient{t: t, srv: env.srv, cookies: map[string]string{}}
	member.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": "groupie", "password": "groupie-password"}, nil)

	var zones []map[string]any
	member.json(http.MethodGet, "/api/zones", nil, &zones)
	if len(zones) != 1 || zones[0]["id"] != "example.org." {
		t.Fatalf("group permission must expose the zone: %v", zones)
	}
	if code := member.json(http.MethodPost, "/api/zones/example.org./records", map[string]any{
		"name": "grp", "type": "A", "ttl": 300, "content": "192.0.2.55"}, nil).status; code != http.StatusCreated {
		t.Fatalf("group write must allow record creation, got %d", code)
	}

	// Эффективные права помечены источником-группой.
	var perms struct {
		Effective []map[string]string `json:"effective"`
	}
	env.client.json(http.MethodGet, "/api/users/"+itoa(userID)+"/permissions", nil, &perms)
	if len(perms.Effective) != 1 || perms.Effective[0]["source"] != "group:dns-operators" {
		t.Fatalf("effective permissions must point to the group: %+v", perms.Effective)
	}

	// Право «*» открывает все зоны.
	member.cookies = map[string]string{}
	env.client.json(http.MethodPut, "/api/groups/"+itoa(groupID)+"/permissions", map[string]any{
		"permissions": []map[string]string{{"zone": "*", "permission": "read"}},
	}, nil)
	env.client.json(http.MethodPost, "/api/zones", map[string]any{
		"name": "third.local", "kind": "Native", "nameservers": []string{"ns1.example.net."}}, nil)
	member.cookies = map[string]string{}
	member.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": "groupie", "password": "groupie-password"}, nil)
	member.json(http.MethodGet, "/api/zones", nil, &zones)
	if len(zones) != 2 {
		t.Fatalf("'*' permission must expose all zones, got %d", len(zones))
	}

	// Удаление группы отзывает права.
	if code := env.client.json(http.MethodDelete, "/api/groups/"+itoa(groupID), nil, nil).status; code != http.StatusNoContent {
		t.Fatalf("delete group: got %d", code)
	}
	member.cookies = map[string]string{}
	member.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": "groupie", "password": "groupie-password"}, nil)
	member.json(http.MethodGet, "/api/zones", nil, &zones)
	if len(zones) != 0 {
		t.Fatalf("after group removal no zones must remain: %v", zones)
	}

	for _, action := range []string{
		database.ActionGroupCreate, database.ActionGroupMembers,
		database.ActionPermissionSet, database.ActionGroupDelete,
	} {
		if len(env.auditByAction(action)) == 0 {
			t.Fatalf("%s must be audited", action)
		}
	}
}

func TestAdminSectionsStillAdminOnly(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	var user map[string]any
	env.client.json(http.MethodPost, "/api/users", map[string]any{
		"username": "plain", "password": "plain-password", "role": "user"}, &user)

	plain := &testClient{t: t, srv: env.srv, cookies: map[string]string{}}
	plain.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": "plain", "password": "plain-password"}, nil)

	for _, path := range []string{"/api/groups", "/api/users", "/api/templates", "/api/tsigkeys", "/api/supermasters"} {
		if code := plain.json(http.MethodGet, path, nil, nil).status; code != http.StatusForbidden {
			t.Fatalf("%s must be 403 for a regular user, got %d", path, code)
		}
	}
	// Свои токены и сессии доступны.
	for _, path := range []string{"/api/tokens", "/api/dyndns/tokens", "/api/auth/sessions", "/api/auth/totp"} {
		if code := plain.json(http.MethodGet, path, nil, nil).status; code != http.StatusOK {
			t.Fatalf("%s must be available to a regular user, got %d", path, code)
		}
	}
}

// ---------------------------------------------------------------------------
// P1.4: DynDNS 2
// ---------------------------------------------------------------------------

func TestDynDNSTokenFlow(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	var created map[string]any
	resp := env.client.json(http.MethodPost, "/api/dyndns/tokens", map[string]any{
		"label": "роутер", "zone": "example.org.", "record_name": "home",
	}, &created)
	if resp.status != http.StatusCreated {
		t.Fatalf("create dyndns token: %d %s", resp.status, resp.body)
	}
	token, _ := created["token"].(string)
	if token == "" {
		t.Fatal("token value must be returned once")
	}
	if created["record_name"] != "home.example.org." {
		t.Fatalf("record name must be normalised: %v", created["record_name"])
	}

	update := func(query string, user, pass string) (int, string) {
		req, err := http.NewRequest(http.MethodGet, env.srv.URL+"/nic/update?"+query, nil)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		if user != "" || pass != "" {
			req.SetBasicAuth(user, pass)
		}
		resp, err := env.srv.Client().Do(req)
		if err != nil {
			t.Fatalf("call: %v", err)
		}
		defer resp.Body.Close()
		buf := make([]byte, 256)
		n, _ := resp.Body.Read(buf)
		return resp.StatusCode, strings.TrimSpace(string(buf[:n]))
	}

	// Неверный токен.
	if code, body := update("hostname=home.example.org&myip=192.0.2.10", adminUser, "wrong"); code != http.StatusUnauthorized || body != "badauth" {
		t.Fatalf("bad token: %d %q", code, body)
	}
	// Имя вне зоны токена.
	if _, body := update("hostname=www.other.org&myip=192.0.2.10", adminUser, token); body != "nohost" {
		t.Fatalf("foreign hostname must be nohost, got %q", body)
	}
	// Другое имя в зоне (токен привязан к home).
	if _, body := update("hostname=other.example.org&myip=192.0.2.10", adminUser, token); body != "nohost" {
		t.Fatalf("token bound to a record must reject other names, got %q", body)
	}
	// Некорректный IP.
	if _, body := update("hostname=home.example.org&myip=nope", adminUser, token); body != "911" {
		t.Fatalf("invalid ip must be 911, got %q", body)
	}

	// Успешное обновление.
	code, body := update("hostname=home.example.org&myip=192.0.2.10", adminUser, token)
	if code != http.StatusOK || body != "good 192.0.2.10" {
		t.Fatalf("update failed: %d %q", code, body)
	}

	// Повтор — nochg.
	if _, body := update("hostname=home.example.org&myip=192.0.2.10", adminUser, token); body != "nochg 192.0.2.10" {
		t.Fatalf("repeat must be nochg, got %q", body)
	}

	// Проверяем запись в PowerDNS.
	var detail struct {
		Records []map[string]any `json:"records"`
	}
	env.client.json(http.MethodGet, "/api/zones/example.org.", nil, &detail)
	found := false
	for _, rec := range detail.Records {
		if rec["name"] == "home.example.org." && rec["content"] == "192.0.2.10" {
			found = true
		}
	}
	if !found {
		t.Fatalf("record must be created by dyndns: %v", detail.Records)
	}

	// myip не указан — берём адрес клиента.
	if _, body := update("hostname=home.example.org", adminUser, token); body != "good 127.0.0.1" {
		t.Fatalf("missing myip must fall back to the client address, got %q", body)
	}

	// Токен по умолчанию разрешает и AAAA.
	if _, body := update("hostname=home.example.org&myip=2001:db8::1", adminUser, token); body != "good 2001:db8::1" {
		t.Fatalf("default token must accept AAAA, got %q", body)
	}

	// Токен, разрешающий только A, отклоняет IPv6.
	var v4Only map[string]any
	env.client.json(http.MethodPost, "/api/dyndns/tokens", map[string]any{
		"label": "v4-only", "zone": "example.org.", "record_name": "v4", "allowed_types": "A",
	}, &v4Only)
	v4Token, _ := v4Only["token"].(string)
	if _, body := update("hostname=v4.example.org&myip=2001:db8::1", adminUser, v4Token); body != "abuse" {
		t.Fatalf("AAAA must be rejected when not allowed, got %q", body)
	}
	if _, body := update("hostname=v4.example.org&myip=192.0.2.20", adminUser, v4Token); body != "good 192.0.2.20" {
		t.Fatalf("A must be accepted, got %q", body)
	}

	// offline=yes удаляет запись.
	if _, body := update("hostname=home.example.org&offline=yes", adminUser, token); body != "good 0.0.0.0" {
		t.Fatalf("offline must report good, got %q", body)
	}
	env.client.json(http.MethodGet, "/api/zones/example.org.", nil, &detail)
	for _, rec := range detail.Records {
		if rec["name"] == "home.example.org." {
			t.Fatalf("offline must remove the record: %v", rec)
		}
	}

	// Токен без права записи в зону создать нельзя.
	var user map[string]any
	env.client.json(http.MethodPost, "/api/users", map[string]any{
		"username": "norights", "password": "norights-password", "role": "user"}, &user)
	plain := &testClient{t: t, srv: env.srv, cookies: map[string]string{}}
	plain.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": "norights", "password": "norights-password"}, nil)
	if code := plain.json(http.MethodPost, "/api/dyndns/tokens", map[string]any{
		"zone": "example.org."}, nil).status; code != http.StatusForbidden {
		t.Fatalf("token for a foreign zone must be 403, got %d", code)
	}

	if len(env.auditByAction(database.ActionDynDNSUpdate)) == 0 {
		t.Fatal("dyndns updates must be audited")
	}
	if auditSuccessCount(env, database.ActionDynDNSTokenAdd) != 2 {
		t.Fatalf("both dyndns tokens must be audited, got %d", auditSuccessCount(env, database.ActionDynDNSTokenAdd))
	}
	// Значение токена не должно попасть в аудит.
	for _, entry := range env.auditByAction(database.ActionDynDNSTokenAdd) {
		if entry.NewValue != nil && strings.Contains(*entry.NewValue, token) {
			t.Fatal("dyndns token value leaked into the audit log")
		}
	}
}

// ---------------------------------------------------------------------------
// OpenAPI: документ не должен расходиться с маршрутами
// ---------------------------------------------------------------------------

func TestOpenAPIDocumentCoversRoutes(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	resp := env.client.do(http.MethodGet, "/api/openapi.json", nil, nil)
	if resp.status != http.StatusOK {
		t.Fatalf("openapi: %d %s", resp.status, resp.body)
	}
	var doc struct {
		OpenAPI string                    `json:"openapi"`
		Info    map[string]any            `json:"info"`
		Paths   map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(resp.body, &doc); err != nil {
		t.Fatalf("decode openapi: %v", err)
	}
	if doc.OpenAPI != "3.1.0" {
		t.Fatalf("unexpected openapi version %q", doc.OpenAPI)
	}
	if doc.Info["title"] == "" || doc.Info["version"] == "" {
		t.Fatalf("info must be filled: %v", doc.Info)
	}

	// Каждый реальный маршрут панели должен быть описан в документе.
	documented := map[string]bool{}
	for path, methods := range doc.Paths {
		for method := range methods {
			documented[strings.ToUpper(method)+" "+normalizeRoute(path)] = true
		}
	}

	actual := []string{}
	err := chi.Walk(env.router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		route = normalizeRoute(route)
		if route == "/" { // SPA-fallback
			return nil
		}
		actual = append(actual, method+" "+route)
		return nil
	})
	if err != nil {
		t.Fatalf("walk routes: %v", err)
	}

	missing := []string{}
	for _, route := range actual {
		if !documented[route] {
			missing = append(missing, route)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("маршруты отсутствуют в OpenAPI: %v", missing)
	}
	if len(actual) < 70 {
		t.Fatalf("неожиданно мало маршрутов: %d", len(actual))
	}
}

// normalizeRoute убирает завершающий слэш (chi описывает /users как /users/).
func normalizeRoute(route string) string {
	if len(route) > 1 && strings.HasSuffix(route, "/") {
		return strings.TrimSuffix(route, "/")
	}
	return route
}

// auditSuccessCount считает успешные записи аудита по действию.
func auditSuccessCount(env *testEnv, action string) int {
	n := 0
	for _, entry := range env.auditByAction(action) {
		if entry.Status == database.StatusSuccess {
			n++
		}
	}
	return n
}
