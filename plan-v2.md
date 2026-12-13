# План v2: паритет с PowerDNS-Admin / Poweradmin / DNS Admin UI

Исходное состояние: v1 реализован (см. `plan.md` и `README.md`) и проверен на реальном
PowerDNS Authoritative 4.8.3. Этот документ описывает только то, **что нужно добавить**,
в виде готового к исполнению плана: схема БД, эндпоинты, файлы, тесты, порядок и оценка.

Объём уточнён заказчиком: **исключены** Recursor, SAML, SSO (OIDC/LDAP), мультисервер и
Terraform-провайдер. Шаблоны зон — **в объёме**.

Статус: **фаза P0 реализована и проверена на реальном PowerDNS 4.8.3** (см. раздел 12),
фазы P1/P2 — план.

---

## 12. Что уже сделано в P0 (факт)

Реализованы все девять потоков P0: DNSSEC-ключи и DS, TSIG, supermasters, metadata зон,
операции зоны (notify / axfr-retrieve / rectify / export / import), обратные зоны и IPv6 PTR,
шаблоны зон с идемпотентным применением и массовым созданием, мониторинг со статистикой и
конфигурацией, глобальный поиск. Плюс `GET /api/capabilities` с ленивым определением
возможностей сервера; разделы, которых нет в версии PowerDNS, скрываются в UI.

Реальное тестирование (PowerDNS 4.8.3) выявило и заставило исправить:

1. **`size` у ring-статистик — строка**, из-за чего падал разбор всего ответа статистики.
2. **Запросы по типам** приходят как `MapStatisticItem` `response-by-qtype`, а не `qtype-*`;
   имена метрик отличаются (`qsize-q`, `servfail-packets`, `query-cache-hit/miss`), `*hitrate`
   считается из hit/miss.
3. **Экспорт зоны** отдаёт `{"zone": "..."}` при `Accept: application/json` и чистый текст при
   `text/plain` — запрашиваем текст и принимаем оба формата.
4. **Глобальный поиск** в этой версии ищет по маске (`mesh` → 0 результатов) — панель оборачивает
   запрос в `*…*`.
5. **DNSSEC без `dnssec=yes`/`gsqlite3-dnssec=yes`** даёт пустой 422: панель определяет это по
   `/config`, показывает предупреждение вместо кнопки добавления ключа и объясняет, что включить.
6. **Импорт зоны** отклоняется PowerDNS, если владельцы записей не принадлежат создаваемой зоне —
   добавлена предварительная валидация `$ORIGIN`/владельцев с понятной ошибкой.

Оценка P0 подтвердилась: ~2–3 недели одним разработчиком.

---

## 13. Что уже сделано в P1 (факт)

Реализованы все пять потоков P1:

1. **Per-zone ACL и группы** (`authz/`, `database/acl.go`, `handlers/groups.go`) — права
   `read`/`write` на конкретные зоны и на `*`, группы с участниками, эффективные права с
   источником (`user` / `group:<имя>`), фильтрация списка зон и глобального поиска,
   middleware `RequireZoneAccess` на всех зональных маршрутах, `all_zones` в объекте
   пользователя. Заметка: маски в именах зон не поддерживаются (точное совпадение или `*`).
2. **TOTP 2FA** (`auth/totp.go`, `handlers/profile.go`) — реализация RFC 6238 на stdlib
   (сверена с тестовыми векторами RFC), секрет шифруется AES-256-GCM ключом от `jwt_secret`,
   двухшаговый вход с короткоживущей кукой `totp_pending`, 10 одноразовых резервных кодов,
   QR-код через `go-qrcode`. Отклонение от плана: резервные коды хранятся как sha256-хэши
   (а не bcrypt) — они высокоэнтропийные и одноразовые, а bcrypt на десяти кодах при каждом
   входе давал бы секундные задержки и риск DoS.
3. **Сессии и rate-limit** (`handlers/profile.go`, `auth/ratelimit.go`) — список активных
   сессий по `family_id` с устройством/IP/сроком, завершение отдельной и всех прочих,
   лимит 10 попыток входа за 5 минут на пару IP+логин (отдельный лимит на код 2FA).
   Дополнительно (не было в плане, но необходимо): проверка живости цепочки refresh-токенов
   на каждом запросе, иначе завершённая сессия продолжала работать до 15 минут по access-токену.
4. **DynDNS 2** (`handlers/dyndns.go`) — публичный `GET|POST /nic/update` с Basic auth,
   ответы `good/nochg/badauth/nohost/notfqdn/abuse/911`, ограничение зоны/имени/типов,
   `offline=yes`, best-effort обновление PTR при наличии обратной зоны в PowerDNS.
5. **API-токены и OpenAPI** (`handlers/tokens.go`, `handlers/openapi.go`) — Bearer-токены с
   областями `read`/`write`/`admin` и сроком, значение показывается один раз; OpenAPI 3.1
   генерируется из кода и отдаётся на `/api/openapi.json` (60 путей, 83 операции, 57 схем),
   тест обходит реальные маршруты chi и падает, если описание разошлось с кодом.

Проверено на реальном PowerDNS 4.8.3: 2FA (setup → код → вход → резервный код → отключение),
сессии (3 сессии, `revoke-others` и немедленный 401 у отозванной), ACL (пользователь без прав
видит пустой список, с `read` — одну зону, `write` через группу даёт запись), API-токены
(read не может менять, admin видит `/api/users`), DynDNS (good → nochg → offline с реальной
записью в зоне). Все созданные во время проверки зоны, пользователи, группы и токены удалены.

---

## 14. Что уже сделано в P2 (факт)

Реализованы все шесть потоков P2:

1. **Комментарии к RRSet** (`handlers/comments.go`) — `PUT /api/zones/{zoneID}/comments`
   заменяет комментарии набора записей (текст + account), комментарии отдаются в деталях зоны
   отдельным списком и показываются индикатором в таблице записей. Заметка: комментарии
   возможны только к существующему набору записей (PowerDNS не хранит их отдельно).
2. **Массовые операции** (`handlers/bulkrecords.go`) — один эндпоинт с действиями
   `create`/`delete`/`set_ttl`/`set_disabled`, режим `dry_run` с планом и ошибками по строкам,
   до 1000 записей за запрос, применение одним `PATCH` через промежуточный `zoneEditor`
   (изменения накапливаются в копии зоны, затем проверяются CNAME-конфликты и
   apex-инварианты). Отклонение от плана: вместо CSV сделан разбор построчного списка в
   DNS-формате (ближе к zone-файлу), разбор выполняется на клиенте.
3. **Откат из аудита** (`handlers/rollback.go`) — `POST /api/audit/{id}/rollback` для
   `record.create|update|delete` и `zone.metadata.*`, только администратор, с проверкой
   состояния (409, если содержимое изменилось после операции) и флагом `force`.
   Старый RRSet для изменения берётся из `old_value`, а `new_value` (массив патчей)
   сопоставляется по имени и типу записи.
4. **SMTP-уведомления** (`notify/`, `handlers/notifications.go`) — отправка на stdlib
   (`net/smtp`), режимы `none`/`starttls`/`tls`, фоновая очередь на 32 письма (вход не
   зависит от доступности SMTP), шаблоны на русском, RFC 2047 для заголовков.
   События: вход с нового IP, сброс пароля администратором, создание учётной записи;
   плюс `POST /api/notifications/test`. Дополнительно пришлось добавить e-mail
   пользователям (миграция `0007_user_email.sql`, поля в API, профиль и список
   пользователей) — без адреса уведомления отправлять некуда.
5. **Метрики Prometheus** (`metrics/`, `handlers/metrics.go`) — собственный реестр
   (~150 строк, без зависимостей), `/metrics` включается в конфиге, опциональный
   Bearer-токен, метрики запросов к PowerDNS с низкой кардинальностью (шаблоны путей),
   счётчики HTTP/аудита/входов и gauge активных сессий.
6. **Английская локализация** — словари `ru`/`en` (по 665 ключей, паритет проверяется),
   переключатель языка в шапке с сохранением в браузере. Отклонение: вместо `vue-i18n`
   сделан собственный модуль `src/i18n` — рантайм-компиляция сообщений vue-i18n требует
   `new Function`, что запрещено строгим CSP панели (`script-src 'self'`) и приводило
   к падению SPA в браузере. Покрыт весь интерфейс; сообщения API остаются русскими.

Проверено на реальном PowerDNS 4.8.3: массовые операции (создание 2 записей + ошибка по
третьей, dry-run TTL, применение), комментарии (установка → видны в деталях зоны → снятие),
откат (`record.create` → запись удалена; повторный откат → 409 с пояснением), метрики
(401 без токена, 33 серии с токеном, корректные HELP/TYPE), SMTP (тестовое письмо и
предупреждение о входе с нового IP доставлены на тестовый SMTP-сервер), e-mail в профиле.
Все созданные зоны и артефакты удалены.




---

## 1. Цель и принципы

Цель — закрыть функциональные пробелы относительно трёх популярных панелей, не потеряв
архитектурные преимущества v1.

Принципы (не меняются):

1. **Только REST API PowerDNS, без прямого доступа к его БД.** Проверено по `PowerDNS.md`:
   DNSSEC-ключи (`cryptokeys`), TSIG, supermasters (`autoprimaries`), `metadata`, статистика,
   `export`/`import`, `rectify`, `notify`, `axfr-retrieve`, `search-data`, `cache/flush` —
   всё доступно через API. Благодаря этому панель работает с любым backend'ом PDNS
   (gsql/BIND/LMDB), а не только с SQL.
2. **Single binary.** `CGO_ENABLED=0`, фронтенд через `go:embed`, единственная внешняя
   зависимость рантайма — SQLite-файл панели (не PDNS).
3. **Graceful degradation по версии PDNS.** Разные версии отдают разные поля
   (`record_count` отсутствует в 4.8.x, `published` у cryptokeys — 4.9+, `cds` — новее,
   `type`-фильтр `search-data` — новее). Панель определяет возможности и **скрывает
   недоступные разделы**, а не падает с 500.
4. **Один PDNS-инстанс.** Мультисерверность не планируется: конфиг и клиент остаются
   однопроцессными, `server_id` — из конфига.
5. **Обратная совместимость.** Существующие эндпоинты и конфиг не ломаются; новые
   возможности — аддитивные миграции и новые роуты.
6. **Каждая фича — с аудитом и тестами.** Аудит пишется и на success, и на failure.

---

## 2. Совместимость с PowerDNS: матрица и определение возможностей

### 2.1. Матрица «фича → эндпоинт → с какой версии»

| Возможность | Эндпоинт(ы) | Мин. версия | Поведение панели, если недоступно |
|---|---|---|---|
| Статистика | `GET /statistics?includerings=` | 4.0 | раздел «Мониторинг» скрыт |
| Конфиг сервера | `GET /config` | 4.0 | вкладка «Конфигурация» скрыта |
| Flush кэша | `PUT /cache/flush` | 4.0 | кнопка скрыта |
| TSIG | `GET/POST/PUT/DELETE /tsigkeys` | 4.1 | раздел скрыт |
| Supermasters | `GET/POST/DELETE /autoprimaries` | 4.1 | раздел скрыт |
| Metadata зон | `…/zones/{id}/metadata…` | 4.0 | блок скрыт |
| Notify / AXFR-retrieve / Rectify | `PUT …/notify`, `…/axfr-retrieve`, `…/rectify` | 4.0 | кнопки скрыты |
| Export зоны | `GET …/zones/{id}/export` | 4.0 | кнопка скрыта |
| Import зоны (AXFR-текст) | `POST /zones` c полем `zone` | 4.0 | поле импорта скрыто |
| Глобальный поиск | `GET /search-data?q=&max=` | 4.1 | поиск по загруженным зонам |
| DNSSEC-ключи | `…/cryptokeys` | 4.0 | раздел «DNSSEC» скрыт |
| DNSSEC `published` | поле в cryptokey | 4.9 | колонка «Published» скрыта |
| DNSSEC `cds` | поле в cryptokey | 4.9+ | колонка CDS скрыта |
| `record_count` | поле Zone | ~5.0 | считается по rrsets (уже реализовано) |
| EXTEND/PRUNE | `changetype` | 4.9.12 / 5.0.2 | не используется (совместимость 4.0+) |

### 2.2. Capability probe

Новый эндпоинт `GET /api/capabilities` (под `RequireAuth`) возвращает:

```json
{
  "powerdns": { "version": "4.8.3", "daemon_type": "authoritative" },
  "features": {
    "dnssec": true, "dnssec_published": false, "dnssec_cds": false,
    "tsig": true, "supermasters": true, "metadata": true,
    "statistics": true, "config": true, "cache_flush": true,
    "zone_export": true, "zone_import": true, "search": true, "record_count_field": false
  }
}
```

Реализация: `pdns.Client.Probe(ctx)` один раз при старте (в `main.go` после `checkPDNS`)
и ленивая перепроверка при 404 на «необязательном» эндпоинте. Результат кэшируется в
`Server.caps` (atomic/mutex) и отдаётся фронтенду; фронтенд скрывает разделы навигации.
Правила probe: `cryptokeys` и `tsigkeys` — по коду ответа (200/404/403); поля cryptokey
(`published`, `cds`) — по наличию ключей в JSON (использовать `map[string]json.RawMessage`
или `*bool`/`[]string` и проверять на nil).

---

## 3. Итоговая схема БД (аддитивные миграции)

Порядок: `0002_acl.sql`, `0003_totp.sql`, `0004_dyndns_tokens.sql`, `0005_api_tokens.sql`,
`0006_zone_templates.sql`. Всё создаётся идемпотентно существующим мигратором.

### 3.1. `0002_acl.sql` — RBAC и группы (P1.1)

```sql
CREATE TABLE groups (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL UNIQUE COLLATE NOCASE,
  description TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE group_members (
  group_id INTEGER NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
  user_id  INTEGER NOT NULL REFERENCES users(id)  ON DELETE CASCADE,
  PRIMARY KEY (group_id, user_id)
);

-- Точно одна из ссылок (user_id / group_id) заполнена.
-- zone: FQDN c точкой либо '*' (все зоны).
CREATE TABLE zone_permissions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id  INTEGER REFERENCES users(id)  ON DELETE CASCADE,
  group_id INTEGER REFERENCES groups(id) ON DELETE CASCADE,
  zone TEXT NOT NULL COLLATE NOCASE,
  permission TEXT NOT NULL CHECK (permission IN ('read','write')),
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  CHECK ((user_id IS NULL) <> (group_id IS NULL))
);
CREATE UNIQUE INDEX idx_zoneperm_user
  ON zone_permissions(user_id, zone, permission) WHERE user_id IS NOT NULL;
CREATE UNIQUE INDEX idx_zoneperm_group
  ON zone_permissions(group_id, zone, permission) WHERE group_id IS NOT NULL;
CREATE INDEX idx_group_members_user ON group_members(user_id);
```

Модель прав: `admin` игнорирует ACL (полный доступ). У `user` права складываются
(личные + групповые, аддитивно). `write` подразумевает `read`.
`*` означает все зоны. Владение проверяется по **точному** имени зоны; маски в именах зон
(`*.example.org`) сознательно не поддерживаются — это упрощает и проверку, и фильтрацию.

### 3.2. `0003_totp.sql` — двухфакторка (P1.2)

```sql
CREATE TABLE user_totp (
  user_id      INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  secret       TEXT NOT NULL,           -- base32, шифруется секретом панели
  confirmed_at TEXT,                    -- NULL = не подтверждён, вход без 2FA
  created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE user_recovery_codes (
  id        INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id   INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  code_hash TEXT NOT NULL,              -- bcrypt
  used_at   TEXT
);
CREATE INDEX idx_recovery_user ON user_recovery_codes(user_id);
```

`secret` шифруется ключом, производным от `jwt_secret` (AES-GCM), чтобы дамп БД не
давал готовых TOTP-секретов.

### 3.3. `0004_dyndns_tokens.sql` — DynDNS 2 (P1.4)

```sql
CREATE TABLE dyndns_tokens (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  label        TEXT NOT NULL DEFAULT '',
  token_hash   TEXT NOT NULL UNIQUE,    -- sha256(token)
  zone         TEXT NOT NULL COLLATE NOCASE,
  record_name  TEXT COLLATE NOCASE,     -- NULL = любое имя в зоне
  allowed_types TEXT NOT NULL DEFAULT 'A,AAAA',
  allow_offline INTEGER NOT NULL DEFAULT 1,  -- offline=yes => удалять запись
  update_ptr   INTEGER NOT NULL DEFAULT 1,   -- обновлять PTR, если обратная зона в панели
  last_ip      TEXT,
  last_used_at TEXT,
  created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX idx_dyndns_user ON dyndns_tokens(user_id);
```

### 3.4. `0005_api_tokens.sql` — токены автоматизации (P1.5)

```sql
CREATE TABLE api_tokens (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name         TEXT NOT NULL,
  token_hash   TEXT NOT NULL UNIQUE,    -- sha256(token)
  scopes       TEXT NOT NULL DEFAULT 'read',  -- csv: read,write,admin
  expires_at   TEXT,
  last_used_at TEXT,
  created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX idx_apitoken_user ON api_tokens(user_id);
```

### 3.5. `0006_zone_templates.sql` — шаблоны зон (P0.7)

```sql
CREATE TABLE zone_templates (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  name          TEXT NOT NULL UNIQUE COLLATE NOCASE,
  description   TEXT NOT NULL DEFAULT '',
  kind          TEXT NOT NULL DEFAULT 'Native' CHECK (kind IN ('Native','Master','Slave')),
  default_ttl   INTEGER NOT NULL DEFAULT 3600,
  nameservers   TEXT NOT NULL DEFAULT '[]',  -- JSON array
  records       TEXT NOT NULL DEFAULT '[]',  -- JSON [{name,type,ttl,content,disabled}]
  masters       TEXT NOT NULL DEFAULT '[]',  -- JSON array (для Slave)
  created_by    TEXT,
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
```

Сессии для P1.3 **не требуют миграции**: «активная сессия» = неотозванная и неистёкшая
строка `refresh_tokens`; группируем по `family_id`, отзыв = `RevokeFamily`.

---

## 4. Новые зависимости

Только pure-Go (проверить `CGO_ENABLED=0 go build`):

| Задача | Модуль |
|---|---|
| TOTP | `github.com/pquerna/otp` (+ `otp/totp`, `otp/b32`) |
| QR-код для настройки 2FA | `github.com/skip2/go-qrcode` |
| Rate-limit логина | `golang.org/x/time/rate` |
| Метрики (опц.) | `github.com/prometheus/client_golang` |
| OpenAPI-валидация в тестах | `github.com/getkin/kin-openapi` |

Шифрование секретов (TOTP-секреты) — только stdlib: `crypto/aes` + `crypto/cipher`
(AES-256-GCM), ключ = HKDF/hmac-sha256 от `jwt_secret` с разделителем контекста.

---

## 5. Фаза P0 — паритет-минимум

### P0.1. DNSSEC (ключи, DS, rectify) — объём M

**Уточнено по документации:** PDNS сам возвращает `ds[]` и `cds[]` в объекте cryptokey,
поэтому **считать дайджесты DS нам не нужно** — это убирает самую рискованную часть.

`pdns/client.go`:

```go
type CryptoKey struct {
    ID         int      `json:"id"`
    Type       string   `json:"type"`
    KeyType    string   `json:"keytype"`   // ksk | zsk | csk
    Active     bool     `json:"active"`
    Published  *bool    `json:"published"` // nil на PDNS < 4.9
    DNSKEY     string   `json:"dnskey"`
    DS         []string `json:"ds"`
    CDS        []string `json:"cds"`
    Algorithm  string   `json:"algorithm"`
    Bits       int      `json:"bits"`
}
func (c *Client) ListCryptoKeys(ctx, zoneID) ([]CryptoKey, error)      // без privatekey
func (c *Client) CreateCryptoKey(ctx, zoneID string, req CryptoKeyRequest) (*CryptoKey, error)
func (c *Client) SetCryptoKeyActive(ctx, zoneID string, keyID int, active bool) error // PUT
func (c *Client) DeleteCryptoKey(ctx, zoneID string, keyID int) error
func (c *Client) RectifyZone(ctx, zoneID) error
```

`CryptoKeyRequest = {keytype, active, published?, algorithm?, bits?}`. Если `algorithm`/`bits`
не заданы — PDNS использует `default-ksk-*`/`default-zsk-*` из своего конфига.

Эндпоинты панели (все под `RequireAuth` + ACL `write` на зону, кроме GET — `read`):

| Метод | Путь | Поведение |
|---|---|---|
| GET | `/api/zones/{zoneID}/dnssec` | `{enabled, keys:[…], ds:[…], cds:[…]}` + флаг `published_supported` |
| POST | `/api/zones/{zoneID}/dnssec/keys` | `{keytype,algorithm?,bits?,active?}` → 201 ключ |
| PUT | `/api/zones/{zoneID}/dnssec/keys/{keyID}` | `{active?,published?}` → 200 |
| DELETE | `/api/zones/{zoneID}/dnssec/keys/{keyID}` | 204 |
| POST | `/api/zones/{zoneID}/dnssec/rectify` | 204 |
| GET | `/api/zones/{zoneID}/dnssec/ds` | `{ds:[…]}` — для регистратора (текстом) |

Аудит: `dnssec.key.create`, `dnssec.key.update`, `dnssec.key.delete`, `dnssec.rectify`,
`dnssec.enable` (активация первого ключа), `dnssec.disable`.
Важно: снятие последнего активного KSK — предупреждение, а не запрет (полагаемся на PDNS).

Фронтенд: `views/DnssecView.vue` (или вкладка в `ZoneDetailView`), `components/CryptoKeyTable.vue`,
`components/DsRecordsCard.vue` (копирование в буфер), предупреждение «после изменения ключей
выполните Rectify / зона должна быть rectified».

### P0.2. TSIG-ключи — объём S–M

`pdns`: `ListTSIGKeys`, `CreateTSIGKey({name,algorithm,key})` (пустой `key` → генерирует PDNS),
`UpdateTSIGKey(id,{name,algorithm,key})`, `DeleteTSIGKey(id)`.

Эндпоинты: `GET/POST /api/tsigkeys`, `PUT/DELETE /api/tsigkeys/{id}` — только `admin`
(ключи серверные, не зональные). Аудит: `tsig.create|update|delete`.
Фронтенд: `views/TsigKeysView.vue`, `components/TsigKeyModal.vue`.
Замечание безопасности: `GET /tsigkeys` не отдаёт сам ключ — после создания показываем его
**один раз** и пишем в аудит только имя/алгоритм, никогда значение.

### P0.3. Supermasters (autoprimaries) — объём S

`pdns`: `ListAutoprimaries`, `CreateAutoprimary({ip,nameserver,account})`,
`DeleteAutoprimary(ip,nameserver)`.

Эндпоинты: `GET/POST /api/supermasters`, `DELETE /api/supermasters/{ip}/{nameserver}` — `admin`.
Валидация: `ip` — IP или CIDR (PDNS 4.2+ допускает подсети), `nameserver` — FQDN.
Аудит: `supermaster.create|delete`. Фронтенд: `views/SupermastersView.vue`.

### P0.4. Metadata зон — объём S–M

`pdns`: `ListZoneMetadata(zoneID)`, `SetZoneMetadata(zoneID, kind, values)`,
`DeleteZoneMetadata(zoneID, kind)`. PDNS отдаёт только заданные kinds — показываем известный
список как «подсказку» (ALLOW-AXFR-FROM, AXFR-SOURCE, SOA-EDIT, SOA-EDIT-API, ALLOW-DNSUPDATE-FROM,
NOTIFY-DNSUPDATE, FORWARD-DNSUPDATE, TSIG-ALLOW-AXFR, PUBLISH-CDNSKEY, PUBLISH-CDS) плюс
«произвольный kind».

Эндпоинты: `GET /api/zones/{zoneID}/metadata`, `PUT /api/zones/{zoneID}/metadata/{kind}`
(`{values:[…]}`), `DELETE …/{kind}`. ACL: read/write.
Аудит: `zone.metadata.update|delete` с old/new.
Фронтенд: вкладка «Metadata» в `ZoneDetailView` (`components/MetadataEditor.vue`).

### P0.5. Операции зоны: notify / axfr-retrieve / rectify / export / import — объём S

Клиент частично готов (`NotifyZone`, `RetrieveAXFR`, `SearchData` есть; добавить
`ExportZone`, `CreateZoneFromAXFR`).

| Метод | Путь | Действие |
|---|---|---|
| POST | `/api/zones/{zoneID}/notify` | `PUT /notify` |
| POST | `/api/zones/{zoneID}/axfr-retrieve` | `PUT /axfr-retrieve` (`{primary?}`) |
| GET | `/api/zones/{zoneID}/export` | `text/plain` (Content-Disposition), без JSON-обёртки |
| POST | `/api/zones/import` | `{name, kind, zone_text, nameservers[]?}` → создание через `POST /zones` с полем `zone` |

Валидация импорта: нормализация имени, ограничение размера (5 MiB — поднять
`MaxBytesReader` только для этого роута), проверка, что `$ORIGIN`/имена не выходят за зону,
аудит `zone.import` с числом записей. UI: кнопки «Notify», «Retrieve», «Rectify» в
`ZoneDetailView`; «Экспорт» (скачивание) и «Импорт зоны» (загрузка файла) в `DashboardView`.
Отдельный роут импорта ставим **вне** общего лимита 1 MiB.

### P0.6. Обратные зоны и IPv6 PTR — объём S

Новый пакет `dnsutil/reverse.go` (чистый stdlib, покрывается табличными тестами):

```go
func ReverseName(ip net.IP) (string, error)              // 192.168.200.5 -> 5.200.168.192.in-addr.arpa.
                                                         // 2001:db8::1 -> 1.0.0.…ip6.arpa.
func ReverseZoneFromPrefix(cidr string) (string, error)  // 192.168.200.0/24 -> 200.168.192.in-addr.arpa.
                                                         // 2001:db8::/32   -> 8.b.d.0.1.0.0.2.ip6.arpa.
func PrefixOf(ip net.IP) string                          // подсказка: /24 для v4, /64 для v6
func ForwardNameFromReverse(ptr string) (string, error)  // обратная операция (для A-записей)
```

Эндпоинты: `GET /api/tools/reverse?ip=` и `GET /api/tools/prefix?cidr=` (под auth, без ACL —
чистые вычисления).
UI: в `RecordFormModal` при типе `PTR` — поле IP + автоподстановка имени и валидация
соответствия IP↔имени; в `DashboardView` — «Создать обратную зону» (CIDR → имя зоны).
Аудит: обычные `zone.create`/`record.create`.

### P0.7. Шаблоны зон и массовое создание — объём M (в объёме по решению заказчика)

Репозиторий `database/templates.go` (CRUD + `Apply`).
Эндпоинты (admin):
| Метод | Путь | Действие |
|---|---|---|
| GET/POST | `/api/templates` | список / создание |
| GET/PUT/DELETE | `/api/templates/{id}` | чтение / изменение / удаление |
| GET | `/api/templates/{id}/preview?zone=example.org` | рендер имён в целевую зону |
| POST | `/api/zones` | расширяется необязательным `template_id` |
| POST | `/api/zones/{zoneID}/apply-template` | `{template_id, mode:"merge"}` — дополнить существующую зону (по решению заказчика это нужно) |
| POST | `/api/zones/bulk` | `{names:[…], kind, nameservers[], template_id?}` |

Правила:
- **Не** отправляем `rrsets` в `POST /zones`: сначала создаём зону с `nameservers`
  (PDNS генерирует SOA), затем `PatchZone` добавляет остальные записи шаблона — так
  надёжнее на всех версиях PDNS.
- `apply-template` в режиме `merge` идемпотентен: существующие записи не дублируются
  (сравнение по name+type+content), конфликты (CNAME рядом с другими типами) возвращают 422
  со списком несовместимых записей **до** мутации (dry-run по pre-fetch зоны).
- Плейсхолдеры в шаблоне: `@` — apex целевой зоны, `*` — wildcard apex, относительные
  имена дополняются зоной (как в `dnsvalidate`).
- Массовое создание: не более 50 имён за запрос, результат по каждому имени
  `[{name, status:"created"|"failed", error?}]`, аудит на каждую зону.
- Аудит: `template.create|update|delete`, `zone.apply_template`, `zone.bulk_create`.

UI: `views/TemplatesView.vue`, `components/TemplateFormModal.vue` (редактор записей как в
`RecordTable`), в `DashboardView` — «Из шаблона», «Массовое создание»; в `ZoneDetailView` —
«Дополнить из шаблона» с предпросмотром.

### P0.8. Мониторинг и статистика — объём M

`pdns`: `ServerInfo` (есть), `ListStatistics(ctx, includeRings bool)`, `GetConfig(ctx)`,
`FlushCache(ctx, domain)`.

| Метод | Путь | Ответ |
|---|---|---|
| GET | `/api/server` | `{id,version,daemon_type,url}` |
| GET | `/api/server/statistics?rings=false` | нормализованный `{uptime, latency, qsize, udp_queries, tcp_queries, packetcache_hitrate, querycache_hitrate, queries_by_type:[{type,count}], rings:{…}}` |
| GET | `/api/server/config` | массив `{name,type,value}` (поле `api-key` вырезаем) |
| POST | `/api/server/cache/flush` | `{domain?}` (пусто → весь кэш) |

Кэш на стороне панели: статистика опрашивается не чаще 1 раза в 15 с (in-memory,
`sync.Mutex` + `time.Time`), иначе открытый дашборд будет молотить PDNS.
Аудит: `server.cache_flush`. UI: `views/MonitorView.vue` (карточки метрик, таблица
статистик, ring-записи, «Очистить кэш»), в `AppLayout` — индикатор доступности PDNS
(опрос `/api/health/pdns` раз в 30 с, красный баннер при недоступности).

### P0.9. Глобальный поиск — объём S

`pdns.SearchData` уже есть. Эндпоинт `GET /api/search?q=&max=` (max ≤ 100), ACL: результаты
фильтруются по правам пользователя.
UI: поле поиска в топбаре (`AppLayout`), результаты — `components/GlobalSearch.vue` с
переходом в зону и подсветкой записи (`/zones/{id}?name=…&type=…`, `ZoneDetailView` читает
query и подсвечивает строку).

### Итог P0

Потоки: **9**. Оценка ~10–14 рабочих дней одним разработчиком (S: 4, M: 5).
Закрывает функциональную разницу с Poweradmin полностью и большую часть PowerDNS-Admin,
кроме RBAC/DynDNS (это P1).

---

## 6. Фаза P1 — корпоративный уровень

### P1.1. Per-zone ACL + группы — объём L

`database/acl.go` + `authz/authz.go`:

```go
type Permission string // "read" | "write"
type Policy struct { allZones bool; zones map[string]Permission }

func LoadPolicy(db *sqlx.DB, user *database.User) (*Policy, error) // admin => allZones, write
func (p *Policy) Can(zone string, perm Permission) bool
func (p *Policy) Filter(zones []string) []string
```

Enforcement: middleware `RequireZoneAccess(perm)` для роутов с `{zoneID}` (для мутаций —
`write`), плюс явные проверки в `zones.go`/`records.go` через `authz.FromContext(r)`.
Политика грузится один раз на запрос в `RequireAuth` (один SQL: личные права + права групп).

- `GET /api/zones` — список из PDNS фильтруется по policy (`read`).
- `GET /api/zones/{id}`, экспорт, DNSSEC GET, metadata GET — `read`.
- POST/PUT/DELETE зон и записей, импорт, DNSSEC/mutate, metadata/mutate, notify/retrieve,
  apply-template — `write`.

Управление (admin): `GET/POST /api/groups`, `PUT/DELETE /api/groups/{id}`,
`GET/PUT /api/groups/{id}/members` (`{user_ids:[…]}`),
`GET/PUT /api/users/{id}/zone-permissions` (`{permissions:[{zone,permission}]}`),
`GET /api/groups/{id}/zone-permissions`.
Аудит: `acl.group.*`, `acl.permission.*`.
UI: `views/GroupsView.vue`, `components/ZonePermissionEditor.vue` (автодополнение имён зон +
«все зоны»), в `UsersView` — кнопка «Права на зоны».
Пользователь без единого права видит пустой список зон и подсказку «обратитесь к администратору».

### P1.2. TOTP 2FA — объём M

Поток входа (сосуществует с текущим):

1. `POST /api/auth/login` → если 2FA подтверждена, **не** выдаём access/refresh, а ставим
   куку `totp_pending` (JWT, `typ:"totp"`, TTL 5 мин, HttpOnly, `SameSite=Strict`) и
   возвращаем `200 {totp_required:true}`.
2. `POST /api/auth/totp` `{code}` или `{recovery_code}` → проверяем TOTP
   (`totp.ValidateCustom` с окном ±1 шаг) или bcrypt-резервный код → выдаём сессию как сейчас.
3. Ошибка → 401, аудит `auth.totp_failed` (rate-limit общий с логином, P1.3).

Эндпоинты: `POST /api/auth/totp/setup` (секрет + `otpauth://` URI + PNG-QR),
`POST /api/auth/totp/confirm` `{code}` → подтверждение + 8 резервных кодов (показ один раз),
`DELETE /api/auth/totp` `{password}`.
Правила: неподтверждённый секрет не влияет на вход; при `must_change_password` сначала смена
пароля, потом 2FA; секрет — AES-GCM.
UI: `components/TotpSetup.vue` в `ProfileView`, шаг «код» в `LoginView`,
`components/RecoveryCodesCard.vue`.

### P1.3. Сессии и rate-limit логина — объём S–M

- `GET /api/auth/sessions` → активные сессии из `refresh_tokens`
  (`revoked_at IS NULL AND expires_at > now`), по `family_id`:
  `{family_id, created_at, expires_at, ip, user_agent, current:bool}`.
- `DELETE /api/auth/sessions/{familyID}` → `RevokeFamily`; `POST /api/auth/sessions/revoke-others`.
- Rate-limit: `golang.org/x/time/rate`, in-memory по ключу `ip|username`
  (10 попыток / 5 мин, burst 5) + уже существующий аудит `auth.login_failed`; при превышении
  — 429 с `Retry-After`. Лимитер не персистентный.
- UI: `components/SessionList.vue` в `ProfileView`.

### P1.4. DynDNS 2 — объём M

Публичный роут **вне** `/api`, Basic-auth по токену:
`GET|POST /nic/update?hostname=<fqdn>&myip=<ip>&offline=&wildcard=&mx=&backmx=`
Ответ `text/plain`: `good <ip>` / `nochg <ip>` / `badauth` / `nohost` / `notfqdn` / `abuse` / `911`.

Правила: токен ∈ `dyndns_tokens` (sha256 + `subtle.ConstantTimeCompare`); зона токена и
`record_name` определяют допустимое имя (иначе `nohost`); `myip` валидируется (иначе
`X-Forwarded-For`/`RemoteAddr`); тип записи — A/AAAA по `allowed_types`.
Обновление: pre-fetch зоны → REPLACE RRSet → аудит `dyndns.update`. `offline=yes` при
`allow_offline=1` удаляет запись. При `update_ptr=1` и наличии обратной зоны в панели
обновляется и PTR (если на неё есть `write`-право).
Управление: `GET/POST /api/dyndns/tokens`, `DELETE /api/dyndns/tokens/{id}`.
Аудит: `dyndns.token.create|delete`, `dyndns.update`.
UI: `views/DyndnsTokensView.vue` с примером команды для роутера.
`OriginGuard` для `/nic/update` не применяется (свой роут, аутентификация токеном).

### P1.5. API-токены + OpenAPI — объём M

- `Authorization: Bearer <token>` в `RequireAuth`: если заголовок есть — проверяем `api_tokens`
  (sha256, срок, scopes), кладём пользователя в контекст, помечаем `auth.kind = "token"`.
  `OriginGuard` для Bearer-запросов не применяется (куки не участвуют → нет CSRF-риска).
- Scopes: `read` (GET), `write` (+ мутации зон/записей по ACL), `admin` (+ пользователи,
  TSIG, supermasters, шаблоны, группы).
- `GET/POST /api/tokens`, `DELETE /api/tokens/{id}` (свои; admin видит все).
- `docs/openapi.yaml` — OpenAPI 3.1 на все эндпоинты; в тестах — валидация спеки
  `kin-openapi` и проверка, что каждый зарегистрированный роут есть в спеке.
- Аудит: `token.create|delete`; для запросов по токену `username` в аудите — `token:<name>`.

### Итог P1

Потоки: **5**. Оценка ~12–16 дней. После P0+P1 панель функционально не уступает
PowerDNS-Admin (кроме SSO, который исключён), а по аудиту и single-binary — превосходит.

---

## 7. Фаза P2 — прочее (UX и автоматизация)

Крупные инфраструктурные потоки (OIDC/LDAP/SAML, мультисервер, Recursor, Terraform)
**исключены из объёма** по решению заказчика.

| Поток | Объём | Ключевые моменты |
|---|---|---|
| Комментарии к RRSet | S | `comments` уже поддержаны в клиенте PDNS; UI в `ZoneDetailView`, аудит `record.comment.*` |
| Массовые операции с записями | M | Импорт CSV/текста в зону, «удалить выбранные», «сменить TTL у выбранных»; dry-run и отчёт по строкам |
| Откат изменения из аудита | M | Применить `old_value` как REPLACE для `record.*` и `zone.metadata.*`; только `admin`, с подтверждением и новым аудитом `record.rollback` |
| SMTP-уведомления | M | Сброс пароля, вход с нового IP; конфиг `smtp.*`; шаблоны писем; отправка асинхронно |
| Английская локализация | M | `vue-i18n`, вынос строк из компонентов; ru — по умолчанию |
| Prometheus `/metrics` | S | Метрики панели (запросы, ошибки PDNS, latency) без чувствительных меток |

Оценка P2: ~5–8 дней. Выполняется после P0/P1 по остаточному принципу.

---

## 8. Общие изменения инфраструктуры

1. **`config/config.go`**: новые секции — `features` (тумблеры разделов), `auth.totp`,
   `dyndns`, `smtp`, `metrics`, `trusted_proxies` (для корректного `X-Forwarded-For`
   при rate-limit). Новые env-оверрайды. Отсутствующие секции = выключено,
   обратная совместимость сохраняется.
2. **`handlers/router.go`**: новые группы — `/api/server/*`, `/api/zones/{zoneID}/dnssec|metadata`,
   `/api/tsigkeys`, `/api/supermasters`, `/api/templates`, `/api/zones/bulk`,
   `/api/zones/{zoneID}/apply-template`, `/api/search`, `/api/tools/*`, `/api/capabilities`,
   `/api/tokens`, `/api/dyndns/*`, `/api/groups`, `/api/auth/totp/*`, `/api/auth/sessions`;
   отдельный роут `/nic/update` (вне `/api`, без `MaxBody` 1 MiB и без `OriginGuard`).
   Лимит тела: 1 MiB по умолчанию, 5 MiB для `/api/zones/import` и массовых операций.
3. **`pdns/client.go`**: ~20 новых методов; ни один не логирует и не возвращает `X-API-Key`;
   все ошибки мапятся существующим `failPDNS`; для «необязательных» разделов — обработка
   404/403 и сообщение «не поддерживается этой версией PowerDNS».
4. **`database/`**: репозитории `acl.go`, `totp.go`, `tokens.go`, `templates.go`, `dyndns.go`;
   новые константы действий аудита (`dnssec.*`, `tsig.*`, `supermaster.*`, `zone.metadata.*`,
   `zone.import`, `zone.bulk_create`, `zone.apply_template`, `template.*`, `acl.*`, `token.*`,
   `dyndns.*`, `server.cache_flush`, `auth.totp_*`, `record.comment.*`, `record.rollback`).
5. **`handlers/audit.go`**: `GET /api/audit/actions` — список действий для фильтра, чтобы
   фронтенд не хардкодил его (сейчас список зашит в `AuditLogView.vue`).
6. **Фронтенд**: новые views (Dnssec, TsigKeys, Supermasters, Monitor, Templates, Groups,
   DyndnsTokens, ApiTokens), компоненты (CryptoKeyTable, DsRecordsCard, MetadataEditor,
   ZonePermissionEditor, TemplateFormModal, GlobalSearch, TotpSetup, SessionList, Tabs,
   CodeBlock), скрытие разделов по `/api/capabilities` и по правам, i18n-каркас
   (даже пока только ru), чтобы P2 не переписывал UI.
7. **Тесты**: мок-PDNS (`internal/pdnstest`) расширяется cryptokeys/tsigkeys/autoprimaries/
   metadata/statistics/export; табличные тесты `dnsutil`; ACL — «без прав 403 / пустой список»;
   TOTP — фиксированные time-step; DynDNS — таблица ответов; шаблоны — идемпотентность merge
   и конфликты.
8. **Документация**: README (новые возможности, матрица версий PDNS из §2.1, обновлённый
   чеклист), `docs/openapi.yaml`.
9. **CI-минимум** (если появится): `gofmt -l`, `go vet`, `go test ./...`,
   `CGO_ENABLED=0 go build`, `npm --prefix frontend ci && npm --prefix frontend run build`.

---

## 9. Порядок работ

Внутри фазы — по возрастанию риска, чтобы раньше получить пользу.

**P0:** P0.5 (операции зоны, S) → P0.3 (supermasters, S) → P0.6 (обратные зоны, S) →
P0.9 (поиск, S) → P0.2 (TSIG, S–M) → P0.4 (metadata, S–M) → P0.1 (DNSSEC, M) →
P0.7 (шаблоны, M) → P0.8 (мониторинг, M).

**P1:** P1.3 (сессии+лимит, S–M) → P1.2 (TOTP, M) → P1.4 (DynDNS, M) → P1.5 (токены+OpenAPI, M) →
P1.1 (ACL+группы, L — последним, т.к. затрагивает все существующие роуты).

**P2:** комментарии → Prometheus → массовые операции → откат из аудита → SMTP → i18n.

Оценка: **P0 ~2–3 недели, P1 ~2,5–3 недели, P2 ~1–1,5 недели** (один разработчик).

---

## 10. Критерии приёмки (Definition of Done)

Для каждого потока:

1. `gofmt -l` чисто, `go vet ./...` без замечаний, `go test ./...` зелёный,
   `CGO_ENABLED=0 go build` собирается.
2. Мок-PDNS тесты на success + 404/422 + недоступность PDNS; для ACL — тесты прав.
3. Все мутации (и неудачи) пишут аудит с old/new; в аудите нет секретов
   (TOTP-секрет, TSIG-ключ, API-токен, `api-key`, пароли).
4. Эндпоинты добавлены в `docs/openapi.yaml` и проверены тестом (для P1.5+).
5. Проверка на реальном PDNS 4.8.3: раздел либо работает, либо корректно скрыт через
   `/api/capabilities` (без 500 и пустых экранов).
6. Фронтенд: `npm run build` без ошибок и предупреждений, ручной смоук по обновлённому
   чеклисту в README (включая негативные сценарии).

---

## 11. Принятые решения и исключённый объём

**Исключено по решению заказчика (не реализуем):**
- PowerDNS Recursor (управление кэшем/форвардерами) — нужен только Authoritative.
- SAML.
- SSO: OIDC/OAuth2 и LDAP/Active Directory — вход только по локальным учётным записям панели.
- Мультисерверность (несколько PDNS-инстансов из одной панели) — один инстанс из конфига.
- Terraform-провайдер — вместо него Bearer-токены (P1.5) + `docs/openapi.yaml`.

**Решения по ранее открытым вопросам:**
1. **Шаблоны зон** — в объёме, применяются и при создании, и к существующей зоне
   (`apply-template`, режим `merge`, идемпотентно, с dry-run проверкой конфликтов).
2. **ACL** — точное совпадение имени зоны и `*` (все зоны); маски в именах не поддерживаем.
3. **DynDNS** — A/AAAA; `offline=yes` удаляет запись (флаг на токене); PTR обновляется
   при `update_ptr=1` и наличии обратной зоны с правом `write`.
4. **Права по умолчанию** для новой учётной записи `user` — нет прав ни на одну зону
   (выдаются явно администратором).
