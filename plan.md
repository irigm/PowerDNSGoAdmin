# План: PowerDNSGoAdmin — панель управления PowerDNS (Go + Vue 3, single binary)

## Цель

Продакшен-готовая веб-панель управления PowerDNS Authoritative: один Go-бинарник раздаёт SPA (//go:embed) и собственный REST API, выступает прокси-слоем к PowerDNS HTTP API (X-API-Key никогда не покидает бэкенд), хранит пользователей и Audit Log в SQLite.

Рабочая директория проекта: `O:\projects\Workspace_Go\PowerDNSGoAdmin` (корень = корень проекта, БЕЗ вложенной папки `/pdns-panel` из ТЗ — отклонение согласовано структурой workspace).

Источник истины по PowerDNS API: локальная документация `PowerDNS.md` (гл. 6 «Built-in Webserver and HTTP API», ключевые факты вынесены в раздел «PDNS-клиент» ниже).

## Зафиксированные решения (из интервью)

1. **API-слой**: структурированный REST API панели (`/api/zones`, `/api/zones/{id}/records`, …), Go-клиент обёртывает PDNS HTTP API. Прозрачный raw-прокси `/api/v1/servers/*` наружу НЕ предоставляется — X-API-Key строго внутри. Аудит old/new считается на бэкенде через diff RRSet до/после (pre-fetch зоны перед PATCH).
2. **JWT**: Access (~15 мин) и Refresh (~7 дней, ротация + reuse-detection, hash в SQLite) — оба в HttpOnly Secure SameSite=Strict куках. Фронтенд не хранит токены в JS. CSRF-защита: SameSite + middleware проверки `Origin`/`Referer` на мутирующих методах.
3. **Роли**: простые глобальные роли. `admin` — всё + управление пользователями + весь Audit Log; `user` — CRUD зон/записей + просмотр Audit Log. Per-zone ACL — out of scope (схема БД не мешает добавить позже).
4. **Стек**: Go + **chi** роутер + **sqlx** + **modernc.org/sqlite** (pure-Go, без CGO → честный `CGO_ENABLED=0` single binary для Windows/Linux). Миграции — `.sql` файлы через embed, свой мини-мигратор (без тяжёлых библиотек). Фронтенд: Vue 3 (`<script setup>`), Vite, Tailwind CSS v3, Pinia, Vue Router 4, Axios.
5. **В v1 включено**: UI управления пользователями (admin), смена собственного пароля, принудительная смена дефолтного пароля при первом входе (`must_change_password`).
6. **Out of scope v1**: 2FA/TOTP, встроенный TLS (деплой за reverse proxy), мультисервер PDNS в UI, rate-limit логина (только аудит неудачных попыток), per-zone ACL, SMTP, DNSSEC-менеджмент ключами (только чтение флага).
7. **UI**: на русском (подписи из ТЗ: «Добавить запись» и т.д.).

## Архитектура и потоки данных

```
Browser (SPA, куки) ──► Go chi-сервер :3000
   │  /            → embed frontend/dist, SPA-fallback на index.html
   │  /api/auth/*  → auth handlers (login/refresh/logout/me/change-password)
   │  /api/*       → RequireAuth middleware (JWT из access-куки, Origin-проверка)
   ▼
handlers → pdns.Client (net/http, таймауты, X-API-Key из config) → PowerDNS http://127.0.0.1:8081
   │           ▲ до мутации: GET зоны → diff RRSet → после успеха: INSERT в audit_logs
   ▼
database (sqlx, SQLite WAL): users, refresh_tokens, audit_logs, schema_migrations
```

Mutation-поток записи: handler → `pdns.GetZone` (старое состояние) → валидация → вычислить целевой RRSet → `pdns.PatchZone` (changetype REPLACE/DELETE) → при успехе аудит old/new + ответ фронту. Ошибки PDNS (4xx) мапятся в понятные ошибки API.

## Структура файлов (что создаём)

```
main.go                      # запуск: config → db → migrate → seed admin → router → graceful shutdown
go.mod                       # module pdns-panel; chi, sqlx, modernc.org/sqlite, golang-jwt/jwt/v5, bcrypt
config.json                  # пример конфига (реальный — gitignore)
config/config.go             # загрузка JSON + env-оверрайды + дефолты + автогенерация jwt_secret
database/db.go               # sqlx.Open("sqlite"), PRAGMAs (WAL, busy_timeout, foreign_keys), пинг
database/migrate.go          # embed migrations/*.sql, порядок по имени, таблица schema_migrations
database/migrations/0001_init.sql
database/users.go            # CRUD, по username, last-active-admin guard
database/refresh_tokens.go   # store(hash), rotate(family), revoke, purge expired
database/audit.go            # Append(entry), List(filters, page)
auth/password.go             # bcrypt cost 12, ValidatePassword
auth/jwt.go                  # выдача/верификация access JWT; куки: SetAccess/SetRefresh/Clear
auth/middleware.go           # RequireAuth, RequireAdmin, OriginGuard, RequestID, security headers
pdns/client.go               # типизированный клиент PDNS API (структуры Zone/RRSet/Record, Get/Patch/Post/Delete/Health)
handlers/router.go           # chi Mux, роуты, middleware-цепочки
handlers/auth.go             # login, refresh, logout, me, change-password
handlers/zones.go            # list/create/get/update/delete zone (+ record search по зоне на стороне фронта)
handlers/records.go          # add/update/delete записи в зоне + diff/аудит
handlers/audit.go            # GET /api/audit с фильтрами и пагинацией
handlers/users.go            # admin: list/create/update/deactivate/delete/reset-password
handlers/health.go           # /api/health (публичный), /api/health/pdns (auth)
handlers/spa.go              # //go:embed all:frontend/dist, http.FS + SPA-фallback
handlers/respond.go          # единый JSON-ответ/ошибки {error, details}, writeJSON/writeErr
frontend/                    # Vite-проект (package.json, vite.config.js, tailwind.config.js, postcss.config.js, index.html)
frontend/dist/.gitkeep       # placeholder, чтобы go:embed не падал до первой сборки фронта
frontend/src/…               # см. раздел «Фронтенд»
README.md                    # сборка, конфиг, деплой за reverse proxy с TLS
```

## База данных (SQLite)

PRAGMAs при открытии: `journal_mode=WAL, busy_timeout=5000, foreign_keys=ON`.

```sql
-- 0001_init.sql
CREATE TABLE users (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  username TEXT NOT NULL UNIQUE COLLATE NOCASE,
  password_hash TEXT NOT NULL,
  role TEXT NOT NULL CHECK (role IN ('admin','user')) DEFAULT 'user',
  is_active INTEGER NOT NULL DEFAULT 1,
  must_change_password INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE refresh_tokens (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_hash TEXT NOT NULL UNIQUE,          -- sha256(refresh jwt), сам токен не храним
  family_id TEXT NOT NULL,                  -- цепочка ротации; reuse → revoke всей семьи
  expires_at TEXT NOT NULL,
  revoked_at TEXT,
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  ip TEXT, user_agent TEXT
);
CREATE INDEX idx_refresh_user ON refresh_tokens(user_id);

CREATE TABLE audit_logs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  user_id INTEGER, username TEXT NOT NULL,      -- денормализация: лог переживает удаление юзера
  action TEXT NOT NULL,                          -- zone.create|zone.delete|zone.update|
                                                 -- record.create|record.update|record.delete|
                                                 -- auth.login|auth.logout|auth.login_failed|auth.refresh_reuse|
                                                 -- user.create|user.update|user.delete|user.reset_password
  zone TEXT, record_name TEXT, record_type TEXT,
  old_value TEXT,                                -- JSON до изменения (для record.* — затронутый RRSet)
  new_value TEXT,                                -- JSON после изменения
  status TEXT NOT NULL DEFAULT 'success',        -- success|failure
  details TEXT,                                  -- текст ошибки при failure
  ip TEXT, user_agent TEXT
);
CREATE INDEX idx_audit_created ON audit_logs(created_at);
CREATE INDEX idx_audit_zone ON audit_logs(zone);

CREATE TABLE schema_migrations (
  version TEXT PRIMARY KEY, applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
```

Seed на первом запуске: если `users` пуста — создать `admin` / `admin_password` (bcrypt, role=admin, **must_change_password=1**) и вывести в лог предупреждение. Попытка сменить роль/удалить последнего активного админа блокируется.

## REST API панели (контракт)

Общий формат ошибок: `{"error": "сообщение", "details": {...}}` (400/401/403/404/409/422/502 для ошибок PDNS). Все `/api/*` кроме login/refresh/health — за `RequireAuth`; `/api/users*` — `RequireAdmin`.

| Метод | Путь | Тело/параметры | Поведение |
|---|---|---|---|
| POST | /api/auth/login | `{username,password}` | 200 `{id,username,role,must_change_password}` + Set-Cookie access&refresh; failure → аудит + 401 (без различия «нет юзера/неверный пароль»; constant-time) |
| POST | /api/auth/refresh | — (refresh-кука) | ротация refresh (новая family-запись), повторное использование отозванного → revoke всей семьи + аудит `auth.refresh_reuse` |
| POST | /api/auth/logout | — | revoke refresh, clear cookies |
| GET | /api/auth/me | — | текущий пользователь |
| POST | /api/auth/change-password | `{current_password,new_password}` | min 8 символов, сброс must_change_password, аудит |
| GET | /api/zones | `?search=` | PDNS `GET /servers/{id}/zones` → `[{id,name,kind,serial,record_count,masters,dnssec}]`, фильтр по подстроке на бэке |
| POST | /api/zones | `{name,kind,nameservers[],masters[]?}` | нормализация имени (trailing dot), валидация FQDN/kind∈{Native,Master,Slave}; PDNS `POST zones`; аудит old=null/new=zone |
| GET | /api/zones/{zoneID} | — | PDNS GET zone → `{zone meta, records: [...]}` — rrsets развёрнуты в плоский список `{name,type,ttl,content,disabled}` (фронт не знает про RRSet-семантику) |
| PUT | /api/zones/{zoneID} | `{kind?,masters?,account?}` | только поля, которые PDNS разрешает менять через PUT zone; аудит diff |
| DELETE | /api/zones/{zoneID} | — | PDNS DELETE (204); аудит old=zone snapshot |
| POST | /api/zones/{zoneID}/records | `{name,type,ttl,content,disabled}` | валидация по типу (см. ниже), CNAME-конфликт проверка; pre-fetch → append record в целевой RRSet → PATCH REPLACE; аудит old=RRSet до, new=RRSet после |
| PUT | /api/zones/{zoneID}/records | `{old:{name,type,content}, new:{name,type,ttl,content,disabled}}` | PATCH с 1–2 REPLACE-rrsets; аудит |
| DELETE | /api/zones/{zoneID}/records | `{name,type,content}` | удалить запись из RRSet; если RRSet опустел → changetype DELETE; аудит |
| GET | /api/audit | `?page&limit&user&zone&action&from&to` | пагинация `{items,total,page,pages}`, limit ≤ 200 |
| GET | /api/users | — | список без password_hash |
| POST | /api/users | `{username,password,role}` | |
| PUT | /api/users/{id} | `{role?,is_active?,password?}` | self-demotion/last-admin guard; сброс пароля → must_change_password=1 |
| DELETE | /api/users/{id} | — | нельзя себя и последнего админа; refresh-токены каскадно |
| GET | /api/health | — | 200 `{status:"ok",version}` (публичный, для прокси-проб) |
| GET | /api/health/pdns | auth | версия/доступность PDNS |

### Валидация записей (дублируется клиент+сервер, сервер — источник истины)

- Имя: FQDN (доп. `@` и пустое → apex zone), нормализация в trailing-dot; не короче и не вне зоны.
- `A` — `net.ParseIP` v4; `AAAA` — v6; `CNAME/NS/PTR/SRV-target/MX-exchange` — валидный FQDN; `TXT` — непустая строка, авто-обёртка в кавычки при отсутствии (PDNS хранит content как есть); `MX` — `priority host.` (10 mail…); `CAA` — `0 issue "…"`; `SRV` — `prio weight port target.`.
- TTL: int 30…86400*7, дефолт из config.
- Запрет второго типа рядом с CNAME на том же имени (409 с понятным сообщением).
- SOA/NS apex записи: редактирование SOA разрешено (REPLACE), удаление NS apex/SOA — запрет (422) во избежание «осиротевшей» зоны.

## PDNS-клиент (факты из PowerDNS.md)

- База: `{api_url}/api/v1/servers/{server_id}` (server_id по умолчанию `localhost`), заголовок `X-API-Key: {key}` (docs, стр. ~13697–13705).
- Zone id/name — **всегда с trailing dot**, при подстановке в URL — `url.PathEscape` (`example.org.` → `example.org%2E`? нет: точка в path безопасна, но `%2F`-подобные случаи и пустые сегменты исключены валидацией имени).
- `GET /zones` → массив зон `{id,name,kind,serial,edited_serial,masters,dnssec,url,…}` (стр. ~14670).
- `POST /zones` body `{name:"example.org.",kind:"Native",masters:[],nameservers:["ns1…","ns2…"]}` → 201 c полной зоной и автосгенерированной SOA (стр. ~14677–14698). Для зоны передаём `soa_edit_api: "DEFAULT"` (серийник обновляется API автоматически).
- `GET /zones/{id}` → зона с `rrsets[]` `{name,type,ttl,records[{content,disabled}],comments[]}` (стр. ~14160–14210).
- Мутации записей: `PATCH /zones/{id}` body `{rrsets:[{name,type,ttl,changetype,records[]}]}` → 204; ошибки → 422 с текстом (стр. ~14251–14317).
- `changetype`: **REPLACE** (перезаписать RRSet целиком) и **DELETE** (удалить RRSet; records/ttl не передавать). **EXTEND/PRUNE не используем** — они требуют PDNS ≥ 4.9.12/5.0.2 (стр. ~14588–14602, 14756). Совместимость с REPLACE/DELETE — с 4.0+.
- `PUT /zones/{id}` — редактируемые поля ТОЛЬКО `kind, masters, catalog, account, soa_edit, soa_edit_api, api_rectify, dnssec, nsec3param`; `serial/notified_serial` в body НЕ отправлять никогда (стр. ~14318–14323, 14640).
- Опционально (не v1, заложено в клиенте): `GET /search-data?q=&max=` (глобальный поиск, стр. 16349), `PUT /zones/{id}/notify` (стр. 14433), `PUT /zones/{id}/axfr-retrieve` (стр. 14387).
- Клиент: общий timeout 10s из config, one retry на сетевые ошибки GET, не-2xx → typed error `{Status, Body}`; тело ответов PDNS в наши ошибки транслируется, X-API-Key в логах/ответах не фигурирует.

## Backend — порядок задач

1. **Каркас**: `go mod init pdns-panel`, зависимости (chi/v5, sqlx, modernc.org/sqlite, golang-jwt/v5, crypto/bcrypt). `config/config.go`: struct-конфиг + `Load()` (JSON, env-оверрайды `PANEL_LISTEN`, `PANEL_DB_PATH`, `PANEL_PDNS_API_URL`, `PANEL_PDNS_API_KEY`, `PANEL_JWT_SECRET`, `PANEL_COOKIE_SECURE`), дефолты, автогенерация и запись `jwt_secret` (32 байта base64) если пуст; создание `config.json`-примера при отсутствии.
2. **database/**: `db.go` (+PRAGMA), `migrate.go` (embed, лексикографический порядок, идемпотентно через schema_migrations), `0001_init.sql`, репозитории users/refresh_tokens/audit (sqlx, named queries). Юнит-тесты на `tempfile` БД.
3. **auth/**: bcrypt-wrapper; jwt.go — claims `{sub,username,role,typ:"access"|"refresh",fam(для refresh)}`, подпись HS256; cookie-helpers: `access_token` (Max-Age = TTL, Path=/), `refresh_token` (Path=/api/auth — минимальная поверхность!), обе HttpOnly, SameSite=Strict, Secure из config. middleware.go: `OriginGuard` (на POST/PUT/PATCH/DELETE сравнивать Origin/Referer с Host), `RequireAuth` (парсинг access-куки → user в `context.Context`, проверка is_active), `RequireAdmin`.
4. **pdns/client.go** + тесты на `httptest` mock-сервере (list/create/get/patch/delete/put zone, 422-mapping, таймаут).
5. **handlers/**: respond.go, health.go, auth.go (login: аудит success/failure; refresh c reuse-detection; logout), затем zones.go/records.go c diff-аудитом (сервис-функция `applyRecordChange(ctx, zone, before, desiredRRSets, auditEntry)`), audit.go, users.go. Зоны — `chi.RouteParam` с валидацией формата zone id (FQDN + trailing dot) до обращения к PDNS.
6. **handlers/spa.go + main.go**: `//go:embed all:frontend/dist` (директива `all:` обязательна — иначе Vite-файлы, начинающиеся с `_`, пропускаются); SPA-handler: `fs.Sub` + проверка `fs.Stat` → есть файл: отдать (assets по пути `/assets/*` → `Cache-Control: public, max-age=31536000, immutable`), нет: `index.html` с `no-cache`. API-пути под fallback НЕ попадают (405/404 JSON). main.go: slog (JSON), RequestID middleware, Recoverer, security-headers (`X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy`, CSP `default-src 'self'; …`), http.Server c timeouts, graceful shutdown 10s, `http.MaxBytesReader` 1 MiB на /api.
7. **Проверка**: `go vet ./...`, `go test ./...`, `CGO_ENABLED=0 go build`.

## Фронтенд (Vue 3 + Vite + Tailwind)

```
frontend/vite.config.js       # base:'/', build.outDir 'dist', server.proxy {'/api': {target:'http://127.0.0.1:3000', changeOrigin:true}}
frontend/src/api/client.js    # axios instance: baseURL '/api', withCredentials:true,
                              #   интерсептор 401 → одиночный POST /auth/refresh (очередь параллельных запросов) → retry; повторный 401 → logout+router guard
frontend/src/stores/auth.js   # pinia: user, login/logout/fetchMe; флаг must_change_password → редирект на Profile
frontend/src/router/index.js  # history-режим; guard: нет user → /login; admin-only роуты /users
frontend/src/views/: LoginView, DashboardView (зоны), ZoneDetailView (записи), AuditLogView, UsersView, ProfileView
frontend/src/components/: AppLayout (сайдбар+topbar), ZoneTable, ZoneCreateModal, RecordTable, RecordFormModal, ConfirmDialog (удаление зоны — ввод имени для подтверждения), Pagination, SearchInput, Toast, FieldError
```

- **LoginView**: форма username/password, ошибки сервера в inline-алерт, после входа — редирект на исходный роут; при `must_change_password` — модалка обязательной смены пароля.
- **DashboardView**: таблица зон (Имя, Kind, Serial, Кол-во записей, DNSSEC-бейдж), клиентский+серверный поиск, кнопка «Создать зону» (модалка: имя, kind Native/Master/Slave, список NS из defaults config с возможностью правки, masters для Slave), «Удалить» через ConfirmDialog c вводом имени зоны.
- **ZoneDetailView**: плоская таблица записей (Имя — отображается относительно зоны, Тип, TTL, Значение, disabled-бейдж), сортировка/поиск локально, модалка «Добавить/Редактировать запись» c per-type валидацией (identical правила как на бэке: A/AAAA через regex/IP-парсер на JS, FQDN-проверка, TTL range) и понятными русскими сообщениями; удаление записи c confirm; отдельная секция/фильтр для SOA+NS apex (read-only NS apex, SOA редактируется формой из полей).
- **AuditLogView**: таблица (Время, Пользователь, Действие, Зона, Запись, old→new развёрнутые в diff-карточке, IP), фильтры user/zone/action + период, серверная пагинация.
- **UsersView** (admin): список, создание, смена роли, active-toggle, сброс пароля (генерация временного + must_change), удаление c guard-ошибками от бэка.
- **ProfileView**: смена своего пароля, текущая роль.
- UI: Tailwind, тёмная/светлая тема (класс на `<html>`), адаптивная сетка, скелетоны загрузки, toast-уведомления об успехе/ошибке mutations.
- Dev-процесс: `npm run dev` (:5173, proxy /api → :3000); `npm run build` → `dist/` → `go build` подбирает через embed. В README — порядок: сначала build фронта, потом go build.

## Конфигурация и сборка

`config.json` (пример поставляется; реальный содержит секрет — в .gitignore):

```json
{
  "listen": ":3000",
  "cookie_secure": false,
  "database_path": "panel.db",
  "jwt_secret": "",
  "access_ttl_minutes": 15,
  "refresh_ttl_days": 7,
  "powerdns": { "api_url": "http://127.0.0.1:8081", "api_key": "CHANGE_ME", "server_id": "localhost", "timeout_seconds": 10 },
  "defaults": { "nameservers": ["ns1.example.net.", "ns2.example.net."], "record_ttl": 3600 }
}
```

Сборка (README + Makefile-опционально): `cd frontend && npm ci && npm run build`; `CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o pdns-panel.exe .` (Linux-вариант аналогично). Запуск: `./pdns-panel` — читает config.json из CWD или `-config path`.

## Безопасность — итоговый чеклист (критерии приёмки)

- X-API-Key PDNS только в config/env, никогда в ответах/логах/фронтенде (grep-проверка).
- Пароли: bcrypt cost 12; логины — constant-time сравнение через bcrypt; единая ошибка 401.
- Куки: HttpOnly, SameSite=Strict, Secure (config), refresh Path=/api/auth; токены не хранятся в JS.
- Refresh rotation + reuse-detection c revocation семьи + аудит.
- Origin/Referer guard на всех мутирующих /api-запросах.
- Security headers + CSP; body limit 1 MiB; panic-recovery; structured logging без чувствительных полей.
- Все write-эндпоинты пишут аудит (success и failure) c old/new JSON.
- Дефолтный admin имеет must_change_password=1; последний admin неудаляем/непонижаемая роль.

## Валидация / тесты

1. `go vet ./...` + `go test ./...`: database (migration/seed/репозитории), auth (jwt roundtrip, cookie flags, origin-guard), pdns-client (httptest: успехи, 422, 404, timeout), handlers (httptest: login-flow, refresh-rotation+reuse, record add/update/delete → корректный PATCH body и audit-строки, zone create normalizes trailing dot).
2. Фронт: `npm run build` без ошибок/warnings (vue-tsc не заводим — проект на JS с JSDoc типами, eslint опционально); смоук вручную.
3. Интеграционный сценарий (читается как чеклист в README): start → login admin/admin_password → forced password change → create zone → add A/AAAA/CNAME/MX/TXT записи (+ негатив: невалидный IP, CNAME-конфликт) → edit/delete → audit log shows old/new → create user, login as user, проверить права → delete zone c confirm → logout/login again.
4. Финальная сборка single-binary и проверка SPA deep-link refresh (`/zones/example.org.` → F5 → не 404).

## Риски и примечания

- `//go:embed` падает на пустой/несуществующей папке → коммитим `frontend/dist/.gitkeep`... **внимание**: `all:frontend/dist` с единственным `.gitkeep` валиден; до первой npm-сборки Go-бинарь соберётся с пустым SPA.
- SQLite + много конкурентных записей аудита: WAL + busy_timeout достаточно для масштаба панели (десятки пользователей).
- PDNS < 4.x или выключенный API → `/api/health/pdns` красный баннер в UI вместо молчаливых 502.
- Serial/SOA-EDIT-API: полагаемся на `soa_edit_api=DEFAULT`; при kind Slave изменение записей запрещено панелью (422 + подсказка «зона secondary»).
- Zone id в URL панели — передаём как есть с trailing dot; роутер chi корректно матчит `%2E` не требуется (точка легальна в segment).
