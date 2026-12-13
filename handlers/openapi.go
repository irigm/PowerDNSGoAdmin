package handlers

import (
	"net/http"
	"strings"
)

// oaOp описывает одну операцию для OpenAPI-документа.
type oaOp struct {
	Method  string
	Path    string
	Tag     string
	Summary string
	Auth    bool
	Admin   bool
	// Public — маршрут без аутентификации (например, DynDNS).
	Public bool
	// TextPlain — ответ в виде текста, а не JSON.
	TextPlain bool
	Body      string
	Resp      string
	Params    []string
	Query     map[string]string
}

// openAPIOps — единый источник описания API. Тест сверяет его с реальными
// маршрутами chi, поэтому документ не расходится с кодом.
var openAPIOps = []oaOp{
	{Method: "get", Path: "/nic/update", Tag: "dyndns", Summary: "Обновление записи по протоколу DynDNS 2 (Basic auth: логин + токен)", Public: true, TextPlain: true, Query: map[string]string{"hostname": "имя записи (должно принадлежать зоне токена)", "myip": "новый IP-адрес (по умолчанию — адрес клиента)", "offline": "yes — удалить записи"}},
	{Method: "post", Path: "/nic/update", Tag: "dyndns", Summary: "То же, что GET /nic/update (для роутеров, использующих POST)", Public: true, TextPlain: true, Query: map[string]string{"hostname": "имя записи", "myip": "новый IP-адрес", "offline": "yes — удалить записи"}},
	{Method: "get", Path: "/health", Tag: "system", Summary: "Публичная проба живости панели", Resp: "Object"},
	{Method: "post", Path: "/auth/login", Tag: "auth", Summary: "Вход в панель (шаг 1: логин и пароль)", Body: "LoginRequest", Resp: "User"},
	{Method: "post", Path: "/auth/totp", Tag: "auth", Summary: "Вход в панель (шаг 2: код 2FA или резервный код)", Body: "TOTPVerify", Resp: "User"},
	{Method: "post", Path: "/auth/refresh", Tag: "auth", Summary: "Ротация refresh-токена", Resp: "User"},
	{Method: "post", Path: "/auth/logout", Tag: "auth", Summary: "Выход и отзыв refresh-токена"},
	{Method: "get", Path: "/auth/me", Tag: "auth", Summary: "Текущий пользователь", Auth: true, Resp: "User"},
	{Method: "post", Path: "/auth/change-password", Tag: "auth", Summary: "Смена собственного пароля", Auth: true, Body: "ChangePassword"},
	{Method: "put", Path: "/auth/me", Tag: "profile", Summary: "Обновить собственный e-mail", Auth: true, Body: "ProfileUpdate", Resp: "User"},
	{Method: "get", Path: "/auth/totp", Tag: "profile", Summary: "Состояние двухфакторной аутентификации", Auth: true, Resp: "TOTPStatus"},
	{Method: "post", Path: "/auth/totp/setup", Tag: "profile", Summary: "Начать настройку 2FA (секрет и QR)", Auth: true, Resp: "TOTPSetup"},
	{Method: "post", Path: "/auth/totp/confirm", Tag: "profile", Summary: "Подтвердить код и включить 2FA", Auth: true, Body: "TOTPVerify", Resp: "RecoveryCodes"},
	{Method: "delete", Path: "/auth/totp", Tag: "profile", Summary: "Выключить 2FA (требуется пароль)", Auth: true, Body: "Password"},
	{Method: "get", Path: "/auth/sessions", Tag: "profile", Summary: "Активные сессии пользователя", Auth: true, Resp: "SessionList"},
	{Method: "post", Path: "/auth/sessions/revoke-others", Tag: "profile", Summary: "Завершить все прочие сессии", Auth: true, Resp: "Object"},
	{Method: "delete", Path: "/auth/sessions/{familyID}", Tag: "profile", Summary: "Завершить выбранную сессию", Auth: true, Params: []string{"familyID"}},

	{Method: "get", Path: "/capabilities", Tag: "system", Summary: "Возможности подключённого PowerDNS", Auth: true, Resp: "Capabilities"},
	{Method: "get", Path: "/health/pdns", Tag: "system", Summary: "Доступность и версия PowerDNS", Auth: true, Resp: "Object"},
	{Method: "get", Path: "/openapi.json", Tag: "system", Summary: "Этот OpenAPI-документ", Auth: true, Resp: "Object"},

	{Method: "get", Path: "/server", Tag: "monitor", Summary: "Сведения о сервере PowerDNS", Auth: true, Resp: "Object"},
	{Method: "get", Path: "/server/statistics", Tag: "monitor", Summary: "Нормализованная статистика PowerDNS", Auth: true, Resp: "Statistics", Query: map[string]string{"rings": "включать ring-записи (true/false)"}},
	{Method: "get", Path: "/server/config", Tag: "monitor", Summary: "Конфигурация PowerDNS без секретов", Auth: true, Resp: "Object"},
	{Method: "post", Path: "/server/cache/flush", Tag: "monitor", Summary: "Очистка кэша PowerDNS", Auth: true, Body: "CacheFlush"},

	{Method: "get", Path: "/search", Tag: "search", Summary: "Глобальный поиск по зонам и записям", Auth: true, Resp: "Object", Query: map[string]string{"q": "строка поиска (минимум 2 символа)", "max": "максимум результатов (до 100)"}},
	{Method: "get", Path: "/tools/reverse", Tag: "tools", Summary: "PTR-имя для IP-адреса", Auth: true, Resp: "Object", Query: map[string]string{"ip": "IP-адрес"}},
	{Method: "get", Path: "/tools/prefix", Tag: "tools", Summary: "Подсказка подсети для адреса", Auth: true, Resp: "Object", Query: map[string]string{"ip": "IP-адрес"}},
	{Method: "get", Path: "/tools/reverse-zone", Tag: "tools", Summary: "Имя обратной зоны для CIDR", Auth: true, Resp: "Object", Query: map[string]string{"cidr": "подсеть, например 192.168.1.0/24"}},

	{Method: "get", Path: "/tokens", Tag: "tokens", Summary: "Список API-токенов", Auth: true, Resp: "APITokenList"},
	{Method: "post", Path: "/tokens", Tag: "tokens", Summary: "Создать API-токен (значение показывается один раз)", Auth: true, Body: "APITokenCreate", Resp: "APITokenCreated"},
	{Method: "delete", Path: "/tokens/{id}", Tag: "tokens", Summary: "Удалить API-токен", Auth: true, Params: []string{"id"}},
	{Method: "get", Path: "/dyndns/tokens", Tag: "dyndns", Summary: "Список токенов DynDNS", Auth: true, Resp: "DynDNSTokenList"},
	{Method: "post", Path: "/dyndns/tokens", Tag: "dyndns", Summary: "Создать токен DynDNS", Auth: true, Body: "DynDNSTokenCreate", Resp: "DynDNSTokenCreated"},
	{Method: "delete", Path: "/dyndns/tokens/{id}", Tag: "dyndns", Summary: "Удалить токен DynDNS", Auth: true, Params: []string{"id"}},

	{Method: "get", Path: "/zones", Tag: "zones", Summary: "Список зон (отфильтрован по правам)", Auth: true, Resp: "ZoneList", Query: map[string]string{"search": "подстрока имени/типа/аккаунта"}},
	{Method: "post", Path: "/zones", Tag: "zones", Summary: "Создать зону", Auth: true, Body: "ZoneCreate", Resp: "Zone"},
	{Method: "post", Path: "/zones/import", Tag: "zones", Summary: "Импорт зоны из AXFR-текста", Auth: true, Body: "ZoneImport", Resp: "ZoneDetail"},
	{Method: "post", Path: "/zones/bulk", Tag: "zones", Summary: "Массовое создание зон", Auth: true, Body: "ZoneBulk", Resp: "Object"},
	{Method: "get", Path: "/zones/{zoneID}", Tag: "zones", Summary: "Зона и её записи", Auth: true, Resp: "ZoneDetail", Params: []string{"zoneID"}},
	{Method: "put", Path: "/zones/{zoneID}", Tag: "zones", Summary: "Изменить kind/masters/account", Auth: true, Body: "ZoneUpdate", Resp: "Zone", Params: []string{"zoneID"}},
	{Method: "delete", Path: "/zones/{zoneID}", Tag: "zones", Summary: "Удалить зону", Auth: true, Params: []string{"zoneID"}},
	{Method: "post", Path: "/zones/{zoneID}/notify", Tag: "zones", Summary: "Отправить DNS NOTIFY", Auth: true, Params: []string{"zoneID"}},
	{Method: "post", Path: "/zones/{zoneID}/axfr-retrieve", Tag: "zones", Summary: "Запросить AXFR с мастера", Auth: true, Params: []string{"zoneID"}},
	{Method: "post", Path: "/zones/{zoneID}/rectify", Tag: "zones", Summary: "Пересчитать DNSSEC-порядок зоны", Auth: true, Params: []string{"zoneID"}},
	{Method: "get", Path: "/zones/{zoneID}/export", Tag: "zones", Summary: "Экспорт зоны в формате AXFR", Auth: true, Params: []string{"zoneID"}},
	{Method: "post", Path: "/zones/{zoneID}/apply-template", Tag: "zones", Summary: "Дополнить зону из шаблона", Auth: true, Body: "ApplyTemplate", Resp: "Object", Params: []string{"zoneID"}},
	{Method: "post", Path: "/zones/{zoneID}/records", Tag: "records", Summary: "Добавить запись", Auth: true, Body: "RecordInput", Resp: "Record", Params: []string{"zoneID"}},
	{Method: "put", Path: "/zones/{zoneID}/records", Tag: "records", Summary: "Изменить запись", Auth: true, Body: "RecordUpdate", Resp: "Record", Params: []string{"zoneID"}},
	{Method: "delete", Path: "/zones/{zoneID}/records", Tag: "records", Summary: "Удалить запись", Auth: true, Body: "RecordInput", Params: []string{"zoneID"}},
	{Method: "post", Path: "/zones/{zoneID}/records/bulk", Tag: "records", Summary: "Массовая операция над записями (create/delete/set_ttl/set_disabled, dry_run)", Auth: true, Body: "BulkRecords", Resp: "Object", Params: []string{"zoneID"}},
	{Method: "put", Path: "/zones/{zoneID}/comments", Tag: "records", Summary: "Заменить комментарии RRSet", Auth: true, Body: "CommentsSet", Resp: "Object", Params: []string{"zoneID"}},
	{Method: "get", Path: "/zones/{zoneID}/metadata", Tag: "metadata", Summary: "Метаданные зоны", Auth: true, Resp: "MetadataList", Params: []string{"zoneID"}},
	{Method: "get", Path: "/zones/{zoneID}/metadata/kinds", Tag: "metadata", Summary: "Подсказки по видам метаданных", Auth: true, Resp: "Object", Params: []string{"zoneID"}},
	{Method: "put", Path: "/zones/{zoneID}/metadata/{kind}", Tag: "metadata", Summary: "Задать значения метаданных", Auth: true, Body: "MetadataSet", Resp: "Metadata", Params: []string{"zoneID", "kind"}},
	{Method: "delete", Path: "/zones/{zoneID}/metadata/{kind}", Tag: "metadata", Summary: "Удалить метаданные", Auth: true, Params: []string{"zoneID", "kind"}},
	{Method: "get", Path: "/zones/{zoneID}/dnssec", Tag: "dnssec", Summary: "Состояние DNSSEC зоны и ключи", Auth: true, Resp: "DnssecState", Params: []string{"zoneID"}},
	{Method: "post", Path: "/zones/{zoneID}/dnssec/keys", Tag: "dnssec", Summary: "Создать DNSSEC-ключ", Auth: true, Body: "CryptoKeyCreate", Resp: "CryptoKey", Params: []string{"zoneID"}},
	{Method: "put", Path: "/zones/{zoneID}/dnssec/keys/{keyID}", Tag: "dnssec", Summary: "Активировать/деактивировать ключ", Auth: true, Body: "CryptoKeyUpdate", Resp: "CryptoKey", Params: []string{"zoneID", "keyID"}},
	{Method: "delete", Path: "/zones/{zoneID}/dnssec/keys/{keyID}", Tag: "dnssec", Summary: "Удалить ключ", Auth: true, Params: []string{"zoneID", "keyID"}},

	{Method: "get", Path: "/audit", Tag: "audit", Summary: "Журнал аудита", Auth: true, Resp: "AuditPage", Query: map[string]string{"page": "номер страницы", "limit": "размер страницы (до 200)", "user": "фильтр по логину", "zone": "фильтр по зоне", "action": "фильтр по действию", "from": "дата начала (YYYY-MM-DD)", "to": "дата конца (YYYY-MM-DD)"}},
	{Method: "get", Path: "/audit/actions", Tag: "audit", Summary: "Список действий для фильтра", Auth: true, Resp: "Object"},
	{Method: "post", Path: "/audit/{id}/rollback", Tag: "audit", Summary: "Откатить изменение по записи аудита", Auth: true, Admin: true, Body: "Rollback", Resp: "Object", Params: []string{"id"}},
	{Method: "post", Path: "/notifications/test", Tag: "system", Summary: "Отправить тестовое письмо (SMTP)", Auth: true, Admin: true, Body: "NotifyTest", Resp: "Object"},
	{Method: "get", Path: "/metrics", Tag: "system", Summary: "Метрики Prometheus (если metrics.enabled)", Public: true, TextPlain: true},

	{Method: "get", Path: "/users", Tag: "users", Summary: "Список пользователей", Auth: true, Admin: true, Resp: "UserList"},
	{Method: "post", Path: "/users", Tag: "users", Summary: "Создать пользователя", Auth: true, Admin: true, Body: "UserCreate", Resp: "User"},
	{Method: "put", Path: "/users/{userID}", Tag: "users", Summary: "Изменить пользователя", Auth: true, Admin: true, Body: "UserUpdate", Resp: "User", Params: []string{"userID"}},
	{Method: "delete", Path: "/users/{userID}", Tag: "users", Summary: "Удалить пользователя", Auth: true, Admin: true, Params: []string{"userID"}},
	{Method: "get", Path: "/users/{userID}/permissions", Tag: "acl", Summary: "Личные и эффективные права на зоны", Auth: true, Admin: true, Resp: "UserPermissions", Params: []string{"userID"}},
	{Method: "put", Path: "/users/{userID}/permissions", Tag: "acl", Summary: "Заменить личные права на зоны", Auth: true, Admin: true, Body: "ZonePermissionList", Resp: "UserPermissions", Params: []string{"userID"}},
	{Method: "get", Path: "/groups", Tag: "acl", Summary: "Список групп", Auth: true, Admin: true, Resp: "GroupList"},
	{Method: "post", Path: "/groups", Tag: "acl", Summary: "Создать группу", Auth: true, Admin: true, Body: "Group", Resp: "Group"},
	{Method: "put", Path: "/groups/{id}", Tag: "acl", Summary: "Изменить группу", Auth: true, Admin: true, Body: "Group", Resp: "Group", Params: []string{"id"}},
	{Method: "delete", Path: "/groups/{id}", Tag: "acl", Summary: "Удалить группу", Auth: true, Admin: true, Params: []string{"id"}},
	{Method: "put", Path: "/groups/{id}/members", Tag: "acl", Summary: "Заменить состав группы", Auth: true, Admin: true, Body: "GroupMembers", Resp: "Group", Params: []string{"id"}},
	{Method: "put", Path: "/groups/{id}/permissions", Tag: "acl", Summary: "Заменить права группы на зоны", Auth: true, Admin: true, Body: "ZonePermissionList", Resp: "Group", Params: []string{"id"}},

	{Method: "get", Path: "/templates", Tag: "templates", Summary: "Список шаблонов зон", Auth: true, Admin: true, Resp: "TemplateList"},
	{Method: "post", Path: "/templates", Tag: "templates", Summary: "Создать шаблон", Auth: true, Admin: true, Body: "Template", Resp: "Template"},
	{Method: "get", Path: "/templates/{id}", Tag: "templates", Summary: "Шаблон по идентификатору", Auth: true, Admin: true, Resp: "Template", Params: []string{"id"}},
	{Method: "put", Path: "/templates/{id}", Tag: "templates", Summary: "Изменить шаблон", Auth: true, Admin: true, Body: "Template", Resp: "Template", Params: []string{"id"}},
	{Method: "delete", Path: "/templates/{id}", Tag: "templates", Summary: "Удалить шаблон", Auth: true, Admin: true, Params: []string{"id"}},
	{Method: "get", Path: "/templates/{id}/preview", Tag: "templates", Summary: "Предпросмотр записей шаблона в зоне", Auth: true, Admin: true, Resp: "Object", Params: []string{"id"}, Query: map[string]string{"zone": "целевая зона"}},

	{Method: "get", Path: "/tsigkeys", Tag: "tsig", Summary: "Список TSIG-ключей", Auth: true, Admin: true, Resp: "TSIGKeyList"},
	{Method: "post", Path: "/tsigkeys", Tag: "tsig", Summary: "Создать TSIG-ключ (значение показывается один раз)", Auth: true, Admin: true, Body: "TSIGKey", Resp: "TSIGKey"},
	{Method: "put", Path: "/tsigkeys/{id}", Tag: "tsig", Summary: "Изменить TSIG-ключ", Auth: true, Admin: true, Body: "TSIGKey", Resp: "TSIGKey", Params: []string{"id"}},
	{Method: "delete", Path: "/tsigkeys/{id}", Tag: "tsig", Summary: "Удалить TSIG-ключ", Auth: true, Admin: true, Params: []string{"id"}},
	{Method: "get", Path: "/supermasters", Tag: "supermasters", Summary: "Список supermasters", Auth: true, Admin: true, Resp: "SupermasterList"},
	{Method: "post", Path: "/supermasters", Tag: "supermasters", Summary: "Добавить supermaster", Auth: true, Admin: true, Body: "Supermaster", Resp: "Supermaster"},
	{Method: "delete", Path: "/supermasters/{ip}/{nameserver}", Tag: "supermasters", Summary: "Удалить supermaster", Auth: true, Admin: true, Params: []string{"ip", "nameserver"}},
}

// openAPISchemas — описания основных объектов (остальные — свободные объекты).
var openAPISchemas = map[string]any{
	"Error": map[string]any{
		"type": "object", "description": "Ошибка API",
		"properties": map[string]any{
			"error":   map[string]any{"type": "string", "description": "Текст ошибки на русском"},
			"details": map[string]any{"type": "object", "description": "Дополнительные сведения, например field"},
		},
		"required": []string{"error"},
	},
	"User": map[string]any{
		"type": "object", "description": "Пользователь панели",
		"properties": map[string]any{
			"id":                   map[string]any{"type": "integer"},
			"username":             map[string]any{"type": "string"},
			"role":                 map[string]any{"type": "string", "enum": []string{"admin", "user"}},
			"is_active":            map[string]any{"type": "boolean"},
			"must_change_password": map[string]any{"type": "boolean"},
			"totp_enabled":         map[string]any{"type": "boolean"},
			"all_zones":            map[string]any{"type": "boolean", "description": "Доступны все зоны (админ или право «*»)"},
		},
	},
	"ZonePermission": map[string]any{
		"type": "object", "description": "Право на зону",
		"properties": map[string]any{
			"zone":       map[string]any{"type": "string", "description": "FQDN с точкой или «*»"},
			"permission": map[string]any{"type": "string", "enum": []string{"read", "write"}},
			"source":     map[string]any{"type": "string", "description": "user или group:<имя> (только в effective)"},
		},
		"required": []string{"zone", "permission"},
	},
	"Record": map[string]any{
		"type": "object", "description": "Запись DNS",
		"properties": map[string]any{
			"name":     map[string]any{"type": "string", "description": "FQDN с точкой"},
			"type":     map[string]any{"type": "string"},
			"ttl":      map[string]any{"type": "integer"},
			"content":  map[string]any{"type": "string"},
			"disabled": map[string]any{"type": "boolean"},
		},
	},
	"Zone": map[string]any{
		"type": "object", "description": "Зона PowerDNS",
		"properties": map[string]any{
			"id":            map[string]any{"type": "string"},
			"name":          map[string]any{"type": "string"},
			"kind":          map[string]any{"type": "string", "enum": []string{"Native", "Master", "Slave"}},
			"account":       map[string]any{"type": "string"},
			"serial":        map[string]any{"type": "integer"},
			"edited_serial": map[string]any{"type": "integer"},
			"record_count":  map[string]any{"type": "integer", "description": "-1 — неизвестно"},
			"masters":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"dnssec":        map[string]any{"type": "boolean"},
			"soa_edit_api":  map[string]any{"type": "string"},
		},
	},
	"CryptoKey": map[string]any{
		"type": "object", "description": "DNSSEC-ключ (закрытый ключ не отдаётся)",
		"properties": map[string]any{
			"id":        map[string]any{"type": "integer"},
			"keytype":   map[string]any{"type": "string", "enum": []string{"ksk", "zsk", "csk"}},
			"active":    map[string]any{"type": "boolean"},
			"published": map[string]any{"type": "boolean"},
			"algorithm": map[string]any{"type": "string"},
			"bits":      map[string]any{"type": "integer"},
			"dnskey":    map[string]any{"type": "string"},
			"ds":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"cds":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		},
	},
}

// freeFormSchema используется для объектов, описывать которые подробно не нужно.
func freeFormSchema(description string) map[string]any {
	return map[string]any{
		"type":                 "object",
		"description":          description,
		"additionalProperties": true,
	}
}

// openAPIDocument собирает документ OpenAPI 3.1.
func openAPIDocument(version string) map[string]any {
	paths := map[string]any{}
	for _, op := range openAPIOps {
		fullPath := openAPIPath(op.Path)
		item, ok := paths[fullPath].(map[string]any)
		if !ok {
			item = map[string]any{}
			paths[fullPath] = item
		}

		operation := map[string]any{
			"tags":    []string{op.Tag},
			"summary": op.Summary,
			"responses": map[string]any{
				"200": map[string]any{"description": "Успех"},
				"401": errorResponse("Требуется аутентификация"),
				"403": errorResponse("Недостаточно прав или нет доступа к зоне"),
				"422": errorResponse("Некорректные данные"),
				"502": errorResponse("Ошибка обращения к PowerDNS"),
			},
		}
		if op.Public {
			operation["security"] = []any{}
			operation["description"] = "Публичный эндпоинт: аутентификация токеном DynDNS через Basic auth."
		} else if op.Admin {
			operation["security"] = []map[string]any{{"cookieAuth": []string{}}, {"bearerAuth": []string{"admin"}}}
			operation["description"] = "Только для роли admin (для Bearer-токена нужна область admin)."
		} else if op.Auth {
			operation["security"] = []map[string]any{{"cookieAuth": []string{}}, {"bearerAuth": []string{}}}
		}

		parameters := make([]any, 0, len(op.Params)+len(op.Query))
		for _, name := range op.Params {
			parameters = append(parameters, map[string]any{
				"name": name, "in": "path", "required": true,
				"schema": map[string]any{"type": "string"},
			})
		}
		for name, description := range op.Query {
			parameters = append(parameters, map[string]any{
				"name": name, "in": "query", "required": false, "description": description,
				"schema": map[string]any{"type": "string"},
			})
		}
		if len(parameters) > 0 {
			operation["parameters"] = parameters
		}
		if op.Body != "" {
			operation["requestBody"] = map[string]any{
				"required": true,
				"content": map[string]any{
					"application/json": map[string]any{
						"schema": schemaRef(op.Body),
					},
				},
			}
		}
		if op.TextPlain {
			operation["responses"].(map[string]any)["200"] = map[string]any{
				"description": "Статус в формате DynDNS 2: good/nochg/badauth/nohost/notfqdn/abuse/911",
				"content": map[string]any{
					"text/plain": map[string]any{"schema": map[string]any{"type": "string"}},
				},
			}
		} else if op.Resp != "" {
			operation["responses"].(map[string]any)["200"] = map[string]any{
				"description": "Успех",
				"content": map[string]any{
					"application/json": map[string]any{"schema": schemaRef(op.Resp)},
				},
			}
		}
		item[op.Method] = operation
	}

	schemas := map[string]any{
		"ZoneList":           freeFormSchema("Массив зон"),
		"ZoneDetail":         freeFormSchema("Объект {zone, records}"),
		"ZoneCreate":         freeFormSchema("{name, kind, nameservers[], masters[]}"),
		"ZoneUpdate":         freeFormSchema("{kind?, masters?, account?}"),
		"ZoneImport":         freeFormSchema("{name, kind, zone_text, nameservers[]}"),
		"ZoneBulk":           freeFormSchema("{names[], kind, nameservers[], template_id?}"),
		"ApplyTemplate":      freeFormSchema("{template_id, mode: dry_run|merge}"),
		"RecordInput":        freeFormSchema("{name, type, ttl, content, disabled?}"),
		"RecordUpdate":       freeFormSchema("{old: RecordInput, new: RecordInput}"),
		"MetadataList":       freeFormSchema("Массив {kind, values[]}"),
		"Metadata":           freeFormSchema("{kind, values[]}"),
		"MetadataSet":        freeFormSchema("{values[]}"),
		"DnssecState":        freeFormSchema("{enabled, published_supported, cds_supported, server_dnssec_enabled, keys[], ds[], cds[]}"),
		"CryptoKeyCreate":    freeFormSchema("{keytype, algorithm?, bits?, active?}"),
		"CryptoKeyUpdate":    freeFormSchema("{active?, published?}"),
		"TSIGKey":            freeFormSchema("{name, algorithm, key?}"),
		"TSIGKeyList":        freeFormSchema("Массив TSIG-ключей без значений"),
		"Supermaster":        freeFormSchema("{ip, nameserver, account}"),
		"SupermasterList":    freeFormSchema("Массив supermasters"),
		"Template":           freeFormSchema("{name, description, kind, default_ttl, nameservers[], records[], masters[]}"),
		"TemplateList":       freeFormSchema("Массив шаблонов"),
		"Group":              freeFormSchema("{name, description, members[], permissions[]}"),
		"GroupList":          freeFormSchema("Массив групп"),
		"GroupMembers":       freeFormSchema("{user_ids[]}"),
		"ZonePermissionList": freeFormSchema("{permissions: [ZonePermission]}"),
		"UserPermissions":    freeFormSchema("{permissions[], effective[]}"),
		"UserCreate":         freeFormSchema("{username, password, role}"),
		"UserUpdate":         freeFormSchema("{role?, is_active?, password?}"),
		"UserList":           freeFormSchema("Массив пользователей"),
		"APIToken":           freeFormSchema("{id, name, scopes, expires_at, last_used_at, created_at}"),
		"APITokenList":       freeFormSchema("Массив API-токенов"),
		"APITokenCreate":     freeFormSchema("{name, scopes: read|write|admin, expires_in_days?}"),
		"APITokenCreated":    freeFormSchema("Токен вместе со значением (показывается один раз)"),
		"DynDNSToken":        freeFormSchema("{id, label, zone, record_name, allowed_types, allow_offline, update_ptr, last_ip}"),
		"DynDNSTokenList":    freeFormSchema("Массив токенов DynDNS"),
		"DynDNSTokenCreate":  freeFormSchema("{label, zone, record_name?, allowed_types?, allow_offline?, update_ptr?}"),
		"DynDNSTokenCreated": freeFormSchema("Токен вместе со значением (показывается один раз)"),
		"Session":            freeFormSchema("{family_id, created_at, expires_at, ip, user_agent, current}"),
		"SessionList":        freeFormSchema("{sessions[], current_family_id}"),
		"TOTPStatus":         freeFormSchema("{enabled, confirmed, recovery_codes_left}"),
		"TOTPSetup":          freeFormSchema("{secret, otpauth_url, qr_data_url}"),
		"TOTPVerify":         freeFormSchema("{code} или {recovery_code}"),
		"RecoveryCodes":      freeFormSchema("{recovery_codes[]}"),
		"ChangePassword":     freeFormSchema("{current_password, new_password}"),
		"Password":           freeFormSchema("{password}"),
		"CacheFlush":         freeFormSchema("{domain?}"),
		"LoginRequest":       freeFormSchema("{username, password}"),
		"AuditPage":          freeFormSchema("{items[], total, page, pages}"),
		"Statistics":         freeFormSchema("{updated_at, highlight, queries_by_type[], items[], maps[], rings[]}"),
		"Capabilities":       freeFormSchema("{powerdns: {version, daemon_type}, features: {...}}"),
		"Object":             freeFormSchema("Произвольный объект"),
	}
	for name, schema := range openAPISchemas {
		schemas[name] = schema
	}

	return map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       "PowerDNS Admin API",
			"version":     version,
			"description": "REST API панели управления PowerDNS. Аутентификация — HttpOnly-куки сессии (cookieAuth) или Bearer-токен (bearerAuth).",
		},
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"cookieAuth": map[string]any{"type": "apiKey", "in": "cookie", "name": authCookieName},
				"bearerAuth": map[string]any{"type": "http", "scheme": "bearer"},
				"basicAuth":  map[string]any{"type": "http", "scheme": "basic", "description": "DynDNS: логин панели и токен DynDNS в качестве пароля"},
			},
			"schemas": schemas,
		},
		"paths": paths,
	}
}

// openAPIPath добавляет префикс /api к маршрутам панели; служебные
// маршруты (DynDNS, метрики) живут в корне.
func openAPIPath(path string) string {
	if strings.HasPrefix(path, "/nic/") || path == "/metrics" {
		return path
	}
	return "/api" + path
}

const authCookieName = "access_token"

func errorResponse(description string) map[string]any {
	return map[string]any{
		"description": description,
		"content": map[string]any{
			"application/json": map[string]any{"schema": schemaRef("Error")},
		},
	}
}

func schemaRef(name string) map[string]any {
	return map[string]any{"$ref": "#/components/schemas/" + name}
}

// HandleOpenAPI отдаёт OpenAPI-документ.
func (s *Server) HandleOpenAPI(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, openAPIDocument(s.version))
}
