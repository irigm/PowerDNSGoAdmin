# PowerDNSGoAdmin

[English](README.md) | **Русский**

<div align="center">

<img src="https://img.shields.io/badge/Go-1.24-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go 1.24">
<img src="https://img.shields.io/badge/Vue-3-4FC08D?style=for-the-badge&logo=vuedotjs&logoColor=white" alt="Vue 3">
<img src="https://img.shields.io/badge/Vite-5-646CFF?style=for-the-badge&logo=vite&logoColor=white" alt="Vite 5">
<img src="https://img.shields.io/badge/Tailwind_CSS-3-06B6D4?style=for-the-badge&logo=tailwindcss&logoColor=white" alt="Tailwind CSS 3">
<img src="https://img.shields.io/badge/SQLite-WAL-003B57?style=for-the-badge&logo=sqlite&logoColor=white" alt="SQLite">
<img src="https://img.shields.io/badge/PowerDNS-4.x-E32A26?style=for-the-badge" alt="PowerDNS 4.x">
<img src="https://img.shields.io/badge/Docker-ready-2496ED?style=for-the-badge&logo=docker&logoColor=white" alt="Docker">
<img src="https://img.shields.io/badge/License-Apache_2.0-D22128?style=for-the-badge&logo=apache&logoColor=white" alt="License: Apache-2.0">

</div>

Веб-панель управления **PowerDNS Authoritative**: один Go-бинарник раздаёт SPA
(встроен через `//go:embed`) и собственный REST API, выступая прокси-слоем к
HTTP API PowerDNS. **X-API-Key PowerDNS никогда не покидает бэкенд** — фронтенд
о нём не знает.

- Бэкенд: Go 1.24, [chi](https://github.com/go-chi/chi), [sqlx](https://github.com/jmoiron/sqlx),
  [modernc.org/sqlite](https://modernc.org/sqlite) (pure-Go, **без CGO** → честный
  single binary для Windows и Linux), `golang-jwt/jwt/v5`, bcrypt.
- Хранилище: SQLite (WAL) — пользователи, refresh-токены, журнал аудита, миграции.
- Фронтенд: Vue 3 (`<script setup>`), Vite 5, Tailwind CSS v3, Pinia, Vue Router 4, Axios.
- Интерфейс — на русском и английском (английский по умолчанию), переключатель в шапке.

## Возможности

| Раздел | Что умеет |
|---|---|
|---|---|
| Зоны | список с поиском и счётчиком записей, создание (Native/Master/Slave), просмотр, изменение kind/masters/account, удаление с подтверждением по имени зоны, **экспорт (AXFR) и импорт из файла**, **Notify / Retrieve AXFR / Rectify** |
| Записи | плоская таблица записей зоны, добавление/изменение/удаление с per-type валидацией (A, AAAA, CNAME, MX, TXT, NS, PTR, SRV, CAA, SOA), проверка CNAME-конфликтов, **помощник для PTR по IP** |
| DNSSEC | ключи зоны (KSK/ZSK/CSK), активация/деактивация, генерация с выбором алгоритма, DS/CDS для регистратора, Rectify, предупреждение о выключенном DNSSEC на сервере |
| Metadata зон | редактор метаданных PowerDNS (ALLOW-AXFR-FROM, SOA-EDIT-API, ALLOW-DNSUPDATE-FROM и др.) с подсказками |
| TSIG | ключи сервера: создание (значение показывается один раз), смена алгоритма, удаление |
| Supermasters | autoprimary-записи (IP/CIDR + nameserver + account) для авто-провижининга secondary-зон |
| Шаблоны зон | шаблоны записей и NS, создание зоны из шаблона, **дополнение существующей зоны (идемпотентный merge с предпросмотром)**, массовое создание до 50 зон |
| Обратные зоны | вычисление `in-addr.arpa`/`ip6.arpa` из IP и CIDR, создание обратной зоны одной кнопкой |
| Мониторинг | статистика PowerDNS (аптайм, латентность, очереди, запросы по типам, кэши, ring-записи), конфигурация сервера (без секретов), очистка кэша |
| Поиск | глобальный поиск по зонам и записям (в т.ч. по содержимому записи) из топбара |
| Комментарии к RRSet | комментарии к набору записей (текст + account), показываются в таблице записей и в деталях зоны |
| Массовые операции | разбор списка записей построчно, массовое создание/удаление, смена TTL и вкл/выкл пачкой, выбор строк в таблице, предпросмотр (dry-run) с отчётом и ошибками по строкам |
| Откат изменений | восстановление состояния по записи журнала аудита (создание/изменение/удаление записи, metadata) с защитой от перезаписи чужих правок (`force`) |
| Уведомления по почте | SMTP: тестовое письмо, вход с нового IP, сброс пароля администратором, создание учётной записи; e-mail хранится в профиле пользователя |
| Метрики Prometheus | `/metrics` (включается в конфиге, опционально Bearer-токен): HTTP-запросы, запросы к PowerDNS, входы, аудит, активные сессии |
| Локализация | английский (по умолчанию) и русский интерфейс, переключатель в шапке, выбор сохраняется в браузере |
| Аудит | журнал всех мутаций и входов с `old`/`new` (diff-карточка), фильтры по пользователю/зоне/действию/периоду, серверная пагинация, список действий приходит из API |
| Пользователи | роли `admin`/`user`, включение/отключение, сброс пароля с принудительной сменой, защита последнего администратора |
| Права на зоны (ACL) | права `read`/`write` на конкретные зоны и на все зоны (`*`), группы пользователей, эффективные права с указанием источника, фильтрация списка зон и поиска по правам |
| Двухфакторная аутентификация | TOTP (RFC 6238) с QR-кодом, 10 резервных кодов, вход в два шага, отключение по паролю |
| Сессии | список активных сессий (устройство, IP, срок), завершение отдельной сессии и всех прочих; завершённая сессия перестаёт работать немедленно |
| DynDNS 2 | токены для роутеров и скриптов, обновление A/AAAA (и PTR при наличии обратной зоны), `offline=yes`, ограничение зоны/имени/типов |
| API-токены | Bearer-токены с областями `read`/`write`/`admin` и сроком действия, значение показывается один раз |
| Документация API | `GET /api/openapi.json` — OpenAPI 3.1 по всем эндпоинтам (генерируется из кода, тест сверяет с маршрутами) |
| Профиль | смена собственного пароля, принудительная смена пароля по умолчанию |

Возможности PowerDNS определяются автоматически (`GET /api/capabilities`): разделы,
не поддерживаемые версией сервера, скрываются в интерфейсе, а не дают ошибку.

## Безопасность

- Пароли — bcrypt cost 12; при несуществующем пользователе выполняется
  фиктивное сравнение (constant-time), поэтому вход отвечает одинаково
  независимо от наличия логина.
- JWT access (~15 мин) и refresh (~7 дней) живут **только в HttpOnly-куках**
  (`SameSite=Strict`, `Secure` из конфига). Access — `Path=/`,
  refresh — `Path=/api/auth` (минимальная поверхность). JS токенов не видит.
- Refresh-токены хранятся в БД как `sha256`-хэш, ротация при каждом обновлении,
  **reuse-detection**: повторное использование отозванного токена отзывает всю
  цепочку (`family_id`) и пишется в аудит как `auth.refresh_reuse`.
- CSRF: `SameSite=Strict` + middleware проверки `Origin`/`Referer` на всех
  мутирующих запросах `/api/*`.
- Security headers + CSP, `http.MaxBytesReader` 1 MiB на `/api`, panic-recovery,
  structured logging (`slog` JSON) без секретов.
- Все write-эндпоинты (включая неудачи) пишут запись в журнал аудита с `old`/`new`.
- Дефолтный администратор создаётся с `must_change_password=1`; последний
  активный администратор не может быть удалён, понижен или отключён
  (в том числе self-demotion).
- **Per-zone ACL**: пользователь `user` не видит и не меняет зоны, на которые ему
  не выдали право; проверка идёт и в списке зон, и в поиске, и на каждом
  зональном эндпоинте (403 с именем зоны). Права `write` включают `read`.
- **2FA (TOTP)**: секрет хранится зашифрованным (AES-256-GCM, ключ из `jwt_secret`),
  между паролем и кодом выдаётся короткоживущая кука `totp_pending` (5 минут),
  сессия появляется только после верного кода; резервные коды хранятся как
  sha256-хэши и одноразовы.
- **Завершение сессии действует немедленно**: кроме подписи access-токена
  проверяется, что его цепочка refresh-токенов ещё жива (иначе `401`), поэтому
  отзыв сессии не ждёт истечения access-токена.
- **API-токены** (Bearer) ограничены областями: `read` не может менять данные,
  `admin` требуется для админ-разделов; для Bearer-запросов CSRF-проверка не
  применяется (куки не участвуют). Значения токенов не пишутся в аудит.
- **Rate-limit входа**: 10 попыток за 5 минут на пару IP+логин (отдельный лимит
  на ввод кода 2FA), при превышении — `429` с `Retry-After`.
- **Метрики** отдаются только если включены (`metrics.enabled`); при заданном
  `metrics.token` требуется Bearer-токен, а метрики запросов к PowerDNS имеют
  низкую кардинальность (шаблоны путей, без имён зон).
- **Почтовые уведомления** отправляются асинхронно через очередь, поэтому вход
  в панель не зависит от доступности SMTP; при переполнении очереди письмо
  отбрасывается с предупреждением в лог. Пароли и токены в письма не попадают.
- **Откат изменений** доступен только администратору и защищён проверкой
  состояния: если содержимое зоны изменилось после записанной операции,
  откат отклоняется (`409`) до явного подтверждения `force`.

## Быстрый старт

Требования: Go 1.24+, Node.js 18+ (только для сборки фронтенда).

Проверено против реального **PowerDNS Authoritative 4.8.3**
(`api=yes`, `webserver=yes`) — используется только `REPLACE`/`DELETE`, поэтому
совместимость начинается с PowerDNS 4.0.

PowerDNS должен быть собран/запущен с включённым API (`pdns.conf`):

```ini
api=yes
api-key=СЕКРЕТ
webserver=yes
webserver-address=127.0.0.1
webserver-port=8081
webserver-allow-from=127.0.0.1
```

На сервере PowerDNS веб-сервер должен принимать подключения с хоста панели
(`webserver-address` и `webserver-allow-from`), иначе панель покажет
«PowerDNS недоступен».

Сборка и запуск (Windows, PowerShell):

```powershell
cd O:\projects\Workspace_Go\PowerDNSGoAdmin

# 1) SPA -> frontend/dist (попадает в бинарник через go:embed)
npm --prefix frontend ci
npm --prefix frontend run build

# 2) единый бинарник
$env:CGO_ENABLED = "0"
$buildDate = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
go build -trimpath -ldflags "-s -w -X main.Version=1.0.0 -X main.BuildDate=$buildDate" -o pdns-panel.exe .

# 3) запуск (config.yaml создастся автоматически при первом запуске)
.\pdns-panel.exe -config config.yaml
```

При первом запуске создаётся `config.yaml` (и падает валидация с сообщением
`config: powerdns.api_key is empty`) — впишите ключ и запустите снова:

```json
{
  "listen": ":3000",
  "powerdns": {
    "api_url": "http://192.168.200.85:8081",
    "api_key": "40c89f2a-e2f3-4ff8-a245-3547111f6677",
    "server_id": "localhost"
  }
}
```

В логе появятся `powerdns connected version=4.8.3` и `panel listening`, панель
доступна на `http://<хост>:3000`; вход — `admin` / `admin_password` со
обязательной сменой пароля. Для доступа только с локальной машины укажите
`"listen": "127.0.0.1:3000"`.

Автозапуск: Linux — unit `systemd` (`ExecStart=/opt/pdns-panel/pdns-panel -config /opt/pdns-panel/config.yaml`,
`User=pdns-panel`, `Restart=always`); Windows — «Планировщик заданий» (триггер
«при запуске компьютера», действие — путь к `pdns-panel.exe`, рабочий каталог —
папка с `config.yaml`) или `nssm install pdns-panel`.

Рядом с бинарником живут только два файла: `config.yaml` (настройки, создаётся
сам) и `panel.db` (SQLite с пользователями, сессиями и аудитом). Миграции БД
применяются автоматически при старте, поэтому обновление — это замена бинарника
и перезапуск.
Linux/macOS:

```bash
make build          # или: CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.BuildDate=$(date -u +%Y-%m-%dT%H:%M:%SZ)" -o pdns-panel .
./pdns-panel -config config.yaml
```

При первом запуске создаётся `config.yaml` со сгенерированным `jwt_secret`,
пустым `powerdns.api_key` и понятной ошибкой — впишите ключ и запустите снова.

При первом запуске на пустой БД создаётся администратор из секции `admin`
конфигурации — по умолчанию **`admin` / `admin_password`** (панель хранит только
bcrypt-хэш и требует сменить пароль при первом входе). Значения можно задать в
`config.yaml` (`admin.username` / `admin.password`) или переменными
`PANEL_ADMIN_USERNAME` / `PANEL_ADMIN_PASSWORD` — они имеют приоритет над файлом.

```yaml
admin:
  username: "admin"
  password: "admin_password"   # первое заполнение БД и аварийный сброс
  reset_password: false        # true — аварийный сброс при старте
```

После создания администратора поле `admin.password` можно удалить, если не
планируете пользоваться аварийным сбросом. Для сброса пароль должен оставаться
в конфиге.

### Если забыли пароль администратора

1. В `config.yaml` задайте `admin.username`, новый `admin.password` и
   `admin.reset_password: true`.
2. Перезапустите панель.
3. Войдите с паролем из `admin.password` — панель потребует его сменить.
4. Поставьте `admin.reset_password: false` и перезапустите панель.

При `reset_password: true` панель при **каждом** старте делает пользователя
`admin.username` активным администратором, завершает все его сессии, отключает
2FA и резервные коды. Если пользователя нет, он будет создан. Пока флаг
включён, сброс повторяется при каждом перезапуске, поэтому после восстановления
его нужно выключить вручную.

Флага `PANEL_ADMIN_RESET_PASSWORD` нет: `admin.reset_password` читается только
из файла конфигурации. `admin.password` хранится в открытом виде — ограничьте
доступ к файлу (режим `0600`).

Панель слушает `http://127.0.0.1:3000` (см. `listen` в конфиге).

## Установка на Linux (рядом с powerdns-admin)

Панель не конфликтует с `powerdns-admin`: у неё свой порт, своя БД (SQLite) и
собственный доступ к PowerDNS через API. Ничего общего, кроме самого PowerDNS,
она не занимает.

### Вариант A: Docker (как у powerdns-admin)

В репозитории есть `Dockerfile` (multi-stage: Node → Go → alpine, ~30 МБ,
без CGO) и пример `docker-compose.yml`. Порт по умолчанию — **3001**, чтобы не
пересекаться с 9191.

```bash
# на сервере, где уже работает powerdns-admin
git clone <репозиторий> pdns-go-admin   # или скопируйте каталог проекта
cd pdns-go-admin

# проверьте адрес и ключ PowerDNS в docker-compose.yml
docker compose up -d --build
docker compose logs -f pdns-go-admin
```

Панель будет на `http://<сервер>:3001`. Настройки и БД лежат в `./data-pdns-go`
(создастся автоматически, пользователь 1000:1000 — как у powerdns-admin).
`config.yaml` создаётся сам; переменные `PANEL_*` из compose имеют приоритет
над файлом.

Важно про `api_url`: внутри контейнера `127.0.0.1` — это сам контейнер, поэтому
нужен реальный адрес PowerDNS (`http://192.168.200.85:8081`). Если PowerDNS
слушает только localhost хоста, добавьте `extra_hosts: host.docker.internal:host-gateway`
и используйте `http://host.docker.internal:8081`.

### Вариант B: systemd (без Docker)

```bash
sudo useradd -r -s /usr/sbin/nologin -d /opt/pdns-panel pdns-panel
sudo mkdir -p /opt/pdns-panel && sudo chown pdns-panel: /opt/pdns-panel

# сборка (нужны Go 1.24+ и Node 18+)
make build
sudo install -m 0755 pdns-panel /opt/pdns-panel/pdns-panel
```

`/etc/systemd/system/pdns-panel.service`:

```ini
[Unit]
Description=PowerDNS Admin (Go)
After=network-online.target

[Service]
User=pdns-panel
Group=pdns-panel
WorkingDirectory=/opt/pdns-panel
ExecStart=/opt/pdns-panel/pdns-panel -config /opt/pdns-panel/config.yaml
Restart=always
RestartSec=3
# Дополнительная изоляция
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/opt/pdns-panel
AmbientCapabilities=CAP_NET_BIND_SERVICE

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now pdns-panel
sudo systemctl status pdns-panel
```

### Что дальше (оба варианта)

1. Зайти на `http://<сервер>:3001`, войти `admin` / `admin_password`, сменить пароль.
2. Создать пользователей и группы, выдать права на зоны.
3. Для доступа по HTTPS поставить панель за nginx/Caddy (см. раздел выше) и
   выставить `PANEL_COOKIE_SECURE=true`.
4. Обновление: `docker compose up -d --build` (или замена бинарника и
   `systemctl restart`) — миграции БД применятся сами.

## Конфигурация

`config.yaml` (пример — `config.example.yaml`; реальный файл в `.gitignore`).
YAML с комментариями генерируется автоматически при первом запуске; JSON тоже
принимается (YAML 1.2 — его надмножество):

```yaml
# Адрес панели: ":3000" — все интерфейсы, "127.0.0.1:3000" — только локально.
listen: ":3000"

# true — если панель доступна по HTTPS (через reverse proxy).
cookie_secure: false

# Файл базы панели: пользователи, сессии, аудит.
database_path: "panel.db"

# Публичный адрес панели — подставляется в письма уведомлений.
public_url: ""

access_ttl_minutes: 15
refresh_ttl_days: 7

powerdns:
  api_url: "http://127.0.0.1:8081"
  api_key: "CHANGE_ME"
  server_id: "localhost"
  timeout_seconds: 10

# Администратор, создаваемый при первом запуске на пустой базе.
admin:
  username: "admin"
  password: "admin_password"
  reset_password: false

defaults:
  nameservers: ["ns1.example.net.", "ns2.example.net."]
  record_ttl: 3600

# Пусто → сгенерируется и запишется в файл.
jwt_secret: ""

metrics:
  enabled: false
  path: "/metrics"
  token: ""

smtp:
  enabled: false
  host: ""
  port: 587
  username: ""
  password: ""
  from: ""
  tls: "starttls"          # none | starttls | tls
  insecure_skip_verify: false
  timeout_seconds: 15
  notify_on_login_new_ip: true
  notify_on_password_reset: true
  notify_on_user_created: true
```

| Поле | Смысл |
|---|---|
| `listen` | адрес панели |
| `cookie_secure` | ставить `Secure` на куки — **включите `true` при работе за HTTPS-прокси** |
| `database_path` | файл SQLite (`:memory:` для тестов) |
| `jwt_secret` | HS256-ключ; пусто → сгенерируется 32 случайных байта (base64) и запишется в файл |
| `access_ttl_minutes` / `refresh_ttl_days` | время жизни токенов |
| `powerdns.api_url` | базовый URL веб-сервера PowerDNS |
| `powerdns.api_key` | X-API-Key (обязателен) |
| `powerdns.server_id` | обычно `localhost` |
| `powerdns.timeout_seconds` | таймаут запросов к PowerDNS (GET повторяется один раз при сетевой ошибке) |
| `admin.username` / `admin.password` | администратор для первичного заполнения БД и аварийного сброса (минимум 8 символов в пароле); `password` используется и при `reset_password: true` |
| `admin.reset_password` | `true` — при каждом запуске сбросить пароль/сессии/2FA пользователя `admin.username` и выдать роль `admin`; после восстановления обязательно `false` |
| `defaults.nameservers` | NS по умолчанию для новых зон |
| `defaults.record_ttl` | TTL по умолчанию и дефолт для записей |
| `public_url` | адрес панели для ссылок в письмах |
| `metrics.enabled`, `metrics.path`, `metrics.token` | экспорт метрик Prometheus и необязательный токен доступа |
| `smtp.*` | отправка уведомлений: `tls` — `none`, `starttls` или `tls`; `notify_on_*` включают события |

Переменные окружения переопределяют файл:

```
PANEL_LISTEN, PANEL_DB_PATH, PANEL_PDNS_API_URL, PANEL_PDNS_API_KEY,
PANEL_PDNS_SERVER_ID, PANEL_JWT_SECRET, PANEL_COOKIE_SECURE,
PANEL_ADMIN_USERNAME, PANEL_ADMIN_PASSWORD, PANEL_PUBLIC_URL,
PANEL_METRICS_ENABLED, PANEL_METRICS_TOKEN,
PANEL_SMTP_ENABLED, PANEL_SMTP_HOST, PANEL_SMTP_PORT,
PANEL_SMTP_USERNAME, PANEL_SMTP_PASSWORD, PANEL_SMTP_FROM
```

`PANEL_JWT_SECRET` и `PANEL_ADMIN_PASSWORD` в файл не записываются.
`admin.reset_password` намеренно не имеет env-переопределения и читается только
из файла.

## Деплой за reverse proxy с TLS

TLS-терминация — на прокси (панель сама TLS не умеет; так задумано), панель
слушает localhost.

**nginx**

```nginx
server {
    listen 443 ssl http2;
    server_name pdns-admin.example.com;

    ssl_certificate     /etc/letsencrypt/live/pdns-admin.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/pdns-admin.example.com/privkey.pem;

    client_max_body_size 2m;

    location / {
        proxy_pass http://127.0.0.1:3000;
        proxy_http_version 1.1;
        proxy_set_header Host              $host;
        proxy_set_header X-Real-IP         $remote_addr;
        proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 60s;
    }
}
```

**Caddy**

```
pdns-admin.example.com {
    reverse_proxy 127.0.0.1:3000
}
```

Важно: `Host` должен доходить до панели (используется в `OriginGuard` и для
кук), а `X-Forwarded-For` — чтобы в аудите был реальный IP клиента.
В `config.yaml` при работе за HTTPS поставьте `cookie_secure: true`.

## REST API

Формат ошибок: `{"error": "сообщение", "details": {...}}`. Все `/api/*` кроме
`/api/health`, `/api/auth/login`, `/api/auth/refresh` — под `RequireAuth`;
`/api/users*` — под `RequireAdmin`.

| Метод | Путь | Назначение |
|---|---|---|
| POST | `/api/auth/login` | вход, ставит куки access+refresh |
| POST | `/api/auth/refresh` | ротация refresh-токена |
| POST | `/api/auth/logout` | отзыв refresh, очистка кук |
| GET | `/api/auth/me` | текущий пользователь |
| POST | `/api/auth/change-password` | смена собственного пароля |
| GET | `/api/zones?search=` | список зон |
| POST | `/api/zones` | создание зоны |
| GET | `/api/zones/{zoneID}` | зона + плоский список записей |
| PUT | `/api/zones/{zoneID}` | kind / masters / account |
| DELETE | `/api/zones/{zoneID}` | удаление зоны |
| POST | `/api/zones/{zoneID}/records` | добавление записи |
| PUT | `/api/zones/{zoneID}/records` | изменение записи (`old`/`new`) |
| DELETE | `/api/zones/{zoneID}/records` | удаление записи |
| POST | `/api/zones/{zoneID}/records/bulk` | массовые операции (create/delete/set_ttl/set_disabled, `dry_run`) |
| PUT | `/api/zones/{zoneID}/comments` | замена комментариев RRSet |
| POST | `/api/audit/{id}/rollback` | откат изменения по записи аудита (admin, `force`) |
| POST | `/api/notifications/test` | тестовое письмо (admin) |
| PUT | `/api/auth/me` | обновление собственного e-mail |
| GET | `/metrics` | метрики Prometheus (если `metrics.enabled`) |
| GET | `/api/audit` | журнал аудита (`page`, `limit`, `user`, `zone`, `action`, `from`, `to`) |
| GET | `/api/audit/actions` | список действий для фильтра журнала |
| GET | `/api/capabilities` | какие разделы поддерживает подключённый PowerDNS |
| GET | `/api/zones/{zoneID}/export` | экспорт зоны в формате AXFR (`text/plain`) |
| POST | `/api/zones/import` | импорт зоны из AXFR-текста (лимит тела 5 МиБ) |
| POST | `/api/zones/bulk` | массовое создание зон (до 50 имён за запрос) |
| POST | `/api/zones/{zoneID}/apply-template` | дополнить зону из шаблона (`dry_run`/`merge`) |
| POST | `/api/zones/{zoneID}/notify` \| `/axfr-retrieve` \| `/rectify` | операции зоны |
| GET/PUT/DELETE | `/api/zones/{zoneID}/metadata[/{kind}]` | метаданные зоны (`/metadata/kinds` — подсказки) |
| GET/POST | `/api/zones/{zoneID}/dnssec[/keys]` | DNSSEC: состояние и создание ключей |
| PUT/DELETE | `/api/zones/{zoneID}/dnssec/keys/{keyID}` | активация/публикация и удаление ключа |
| GET/POST/PUT/DELETE | `/api/tsigkeys[/{id}]` | TSIG-ключи (admin) |
| GET/POST/DELETE | `/api/supermasters[/{ip}/{nameserver}]` | supermasters/autoprimary (admin) |
| GET/POST/PUT/DELETE | `/api/templates[/{id}]` | шаблоны зон (admin; `/{id}/preview?zone=`) |
| GET | `/api/server` \| `/statistics` \| `/config` | мониторинг PowerDNS |
| POST | `/api/server/cache/flush` | очистка кэша PowerDNS |
| GET | `/api/search?q=&max=` | глобальный поиск |
| GET | `/api/tools/reverse` \| `/prefix` \| `/reverse-zone` | вычисления обратных зон |
| GET/POST | `/api/users` | список / создание (admin) |
| PUT/DELETE | `/api/users/{id}` | изменение / удаление (admin) |
| GET/PUT | `/api/users/{id}/permissions` | личные права на зоны (admin) |
| GET/POST/PUT/DELETE | `/api/groups[/{id}]` | группы (admin) |
| PUT | `/api/groups/{id}/members` \| `/permissions` | состав группы и её права (admin) |
| POST | `/api/auth/totp` | второй шаг входа (код 2FA или резервный код) |
| GET/POST/DELETE | `/api/auth/totp` (+`/setup`, `/confirm`) | состояние, настройка, подтверждение, отключение 2FA |
| GET | `/api/auth/sessions` | активные сессии |
| DELETE | `/api/auth/sessions/{familyID}` \| POST `/revoke-others` | завершение сессий |
| GET/POST/DELETE | `/api/tokens[/{id}]` | API-токены (Bearer) |
| GET/POST/DELETE | `/api/dyndns/tokens[/{id}]` | токены DynDNS |
| GET/POST | `/nic/update` | протокол DynDNS 2 (Basic auth: логин + токен) |
| GET | `/api/openapi.json` | OpenAPI 3.1 документ |
| GET | `/api/health` | публичная проба живости |
| GET | `/api/health/pdns` | доступность и версия PowerDNS |

## Тесты

```bash
go vet ./...
go test ./...
CGO_ENABLED=0 go build -o pdns-panel .
```

Покрытие: миграции/репозитории SQLite, bcrypt и JWT (roundtrip, подделка,
истечение), флаги кук, `OriginGuard`, security headers, лимит тела, PDNS-клиент
на `httptest` (успехи, 422, 404, таймаут, повтор GET, отсутствие утечки ключа),
валидация записей, обратные зоны (`dnsutil`: PTR, ip6.arpa, round-trip), раздача
SPA (deep-link fallback, immutable-кэш ассетов, 404 на отсутствующие статические
файлы, защита от path traversal), а также интеграционные сценарии через реальный
роутер с мок-PowerDNS: login-флоу, ротация refresh + reuse, CRUD зон и записей,
аудит `old`/`new`, права ролей, guard последнего администратора, операции зоны
(export/import/notify/rectify), metadata, DNSSEC-ключи (включая сервер без
`dnssec=yes`), TSIG, supermasters, шаблоны (идемпотентный merge), массовое
создание, мониторинг (нормализация статистики) и глобальный поиск.
Дополнительно (P2): комментарии к RRSet, массовые операции с записями (включая
dry-run, ошибки по строкам и защиту apex-инвариантов), откат из аудита
(включая конфликт 409 и принудительный откат), метрики Prometheus (формат,
экранирование меток, кардинальность), SMTP (приём писем на тестовый
SMTP-сервер, кодирование заголовков, фоновая очередь, шаблоны) и e-mail
пользователей.
Дополнительно (P1): TOTP (сверка с тестовыми векторами RFC 6238 и полный сценарий
входа/резервных кодов), шифрование секретов 2FA, лимит попыток входа, жизненный
цикл сессий, права на зоны (unit-тесты политики + интеграционные проверки
403/фильтрации), группы, области API-токенов, протокол DynDNS 2 (good/nochg/
badauth/nohost/abuse/offline) и сверка OpenAPI-документа с реальными маршрутами.

### Ручной приёмочный сценарий

1. `./pdns-panel` → `http://127.0.0.1:3000` → вход `admin` / `admin_password`.
2. Принудительная смена пароля (модалка/страница профиля).
3. Создать зону `example.org` (NS подставляются из конфига).
4. Добавить `A`, `AAAA`, `CNAME`, `MX`, `TXT` — и негативные проверки:
   невалидный IP (422), конфликт с CNAME (409), дубликат (409).
5. Изменить запись, удалить её, удалить последнюю запись в RRSet.
6. Журнал аудита: видны `old`/`new` для каждой мутации.
7. Создать пользователя `user`, войти им: зоны доступны, `/users` — нет.
8. Удалить зону с подтверждением по имени.
9. Выйти и войти снова; проверить deep-link `/zones/example.org.` + F5 (не 404).
10. Экспорт зоны (скачивание AXFR-файла) и импорт его обратно под новым именем.
11. Вкладка «Metadata»: задать `ALLOW-AXFR-FROM`, изменить и удалить.
12. Вкладка «DNSSEC»: добавить KSK, скопировать DS, выполнить Rectify.
13. Мониторинг: метрики, запросы по типам, вкладка «Конфигурация», очистка кэша.
14. Шаблон зоны → «Дополнить из шаблона» (повторно — 0 добавленных).
15. Массовое создание 2–3 зон; «Создать обратную зону» из `192.168.1.0/24`.
16. Глобальный поиск в топбаре по имени и по содержимому записи.
17. Профиль: включить 2FA (QR + код), сохранить резервные коды, выйти и войти
    с кодом; проверить вход резервным кодом и отключение 2FA по паролю.
18. Профиль: список сессий, «Завершить все другие» — второй браузер теряет доступ.
19. Группы: создать группу, добавить пользователя, выдать `write` на зону;
    проверить, что участник видит только свои зоны и может в них писать.
20. Пользователи → «Права»: выдать `read` на одну зону и убедиться, что список
    зон ограничился, а чужая зона отдаёт 403.
21. API-токены: создать `read`-токен и проверить `curl -H "Authorization: Bearer …"`;
    убедиться, что `POST` и админ-разделы ему запрещены.
22. DynDNS: создать токен, выполнить `/nic/update` (good → nochg → offline) и
    увидеть изменение записи в зоне.
23. Открыть `/api/openapi.json` и убедиться, что документ описывает все разделы.
24. Комментарии: добавить комментарий к записи, увидеть индикатор в таблице,
    очистить комментарии.
25. Массовые операции: вставить список записей в «Импорт списком», нажать
    «Проверить» (план и ошибки по строкам), затем «Применить»; выделить строки
    и сменить TTL пачкой.
26. Аудит: раскрыть запись `record.update` и нажать «Откатить изменение»;
    проверить, что значение вернулось, а повторный откат даёт конфликт.
27. Метрики: включить `metrics.enabled`, открыть `/metrics` (с токеном) и
    убедиться в наличии `pdns_panel_*` серий.
28. SMTP: указать адрес в профиле, нажать «Тестовое письмо» в мониторинге,
    затем войти с другого `X-Forwarded-For` и получить предупреждение о новом IP.
29. Переключить язык RU/EN в шапке и перезагрузить страницу — выбор сохраняется.

## Совместимость с PowerDNS: что выяснено на реальном сервере

Панель проверена против PowerDNS Authoritative **4.8.3**. Отличия версий, которые
уже учтены в коде:

| Что | Поведение 4.8.3 | Как решено |
|---|---|---|
| Счётчик записей | поля `record_count` нет | считается по RRSet (см. заметку 2) |
| `size` у ring-статистик | строка (`"6"`), не число | поле не разбирается, размер берётся из длины массива |
| Запросы по типам | не `qtype-A`, а `response-by-qtype` (`MapStatisticItem`) | разбираются map-статистики |
| Имена метрик | `qsize-q`, `servfail-packets`, `nxdomain-packets`, `query-cache-hit/miss` | таблица синонимов + расчёт `*hitrate` из hit/miss |
| DNSSEC | без `dnssec=yes`/`gsqlite3-dnssec=yes` создание ключа даёт пустой 422 | панель определяет это по `/config` и объясняет причину до запроса |
| Экспорт зоны | `{"zone": "..."}` при `Accept: application/json`, текст — при `text/plain` | запрашиваем `text/plain` и принимаем оба формата |
| Глобальный поиск | ищет по маске: `mesh` → 0, `*mesh*` → 6 | панель сама оборачивает запрос в `*…*` |
| Импорт зоны | требует, чтобы имена в файле принадлежали создаваемой зоне | валидация `$ORIGIN` и владельцев записей (422 с пояснением) |
| `notify`/`axfr-retrieve` | Native-зона: `notify` → 204, `axfr-retrieve` → 422 | сообщение PowerDNS передаётся как есть |


## Структура проекта

```
main.go              запуск: config -> db -> migrate -> bootstrap admin -> probe -> router
embed.go             //go:embed all:frontend/dist
config/              загрузка JSON + env-оверрайды + автогенерация jwt_secret
database/            SQLite: PRAGMA, миграции, users/refresh_tokens/audit/templates/acl/tokens
database/migrations/ 0001_init.sql … 0007_user_email.sql
auth/                bcrypt, JWT/куки, TOTP, шифрование секретов, лимитер,
                     RequireAuth/RequireAdmin/RequireZoneAccess/OriginGuard/headers
authz/               политика прав на зоны (per-zone ACL)
dnsvalidate/         валидация имён и записей (источник истины для фронтенда)
dnsutil/             обратные зоны: PTR, in-addr.arpa/ip6.arpa, префиксы
metrics/             реестр метрик Prometheus (stdlib, без зависимостей)
notify/              SMTP-отправка и шаблоны писем (stdlib)
pdns/                клиент PowerDNS HTTP API (zones/records/dnssec/tsig/metadata/…)
handlers/            router + auth/zones/records/zoneops/dnssec/tsigkeys/metadata/
                     templates/bulk/monitor/search/tools/audit/users/groups/profile/
                     tokens/dyndns/openapi/comments/bulkrecords/rollback/
                     notifications/metrics/health/spa/respond
frontend/            Vite + Vue 3 + Tailwind (src/…)
```
## Реализационные заметки и отклонения от плана

1. **`//go:embed` живёт в корневом `embed.go`**, а не в `handlers/spa.go`:
   директива `go:embed` не может ссылаться на каталоги выше пакета. В
   `handlers/spa.go` остался обработчик `SPAHandler(fs.FS)`, корень передаёт
   `frontendFS()`.
2. **`record_count` в списке зон** PowerDNS 4.8.x не возвращает вовсе (поле
   появилось в новых версиях), поэтому панель считает записи по RRSet: для
   каждой зоны выполняется `GET /zones/{id}?record_count=true` с ограничением
   параллелизма (8) и общим таймаутом 15 с; ответ PDNS используется, только если
   `rrsets` в нём нет. Счётчик совпадает с числом строк в таблице записей зоны.
   При более чем 200 зонах в списке счётчик не считается (в колонке «—»), чтобы
   список открывался мгновенно; при ошибке запроса по конкретной зоне — тоже «—».
3. **Защита apex реализована инвариантами зоны**, а не запретом любых операций:
   после применения патчей в зоне обязаны остаться ровно одна `SOA` и хотя бы
   одна `NS` в вершине. Поэтому удалить SOA или последнюю apex-NS нельзя (422),
   а редактировать SOA/NS и удалять лишние apex-NS — можно.
4. **Имя записи без завершающей точки считается относительным** и дополняется
   именем зоны (`www` → `www.example.org.`, `@`/пусто → apex). Имя с точкой
   трактуется как абсолютное и должно принадлежать зоне.
5. **`schema_migrations` создаёт мигратор**, а не `0001_init.sql` — таблица нужна
   до применения первой миграции.
6. **Зависимости закреплены под Go 1.24** (`modernc.org/sqlite v1.34.5`,
   `golang.org/x/crypto v0.31.0`, `chi v5.1.0`, `go-chi`/`jwt v5.2.1`) вместо
   `@latest`, чтобы не тянуть toolchain 1.26.
7. **JWT получают уникальный `jti`** — иначе два токена, выпущенных в одну
   секунду, были бы побайтово равны и нарушали `UNIQUE(token_hash)`.
8. Сброс пароля администратором (или отключение учётной записи) **отзывает все
   refresh-токены пользователя** — это усиливает модель угроз, но не описано
   в плане явно.
9. **Импорт зоны не отправляет поле `zone` в PowerDNS напрямую**, если файл
   содержит не-SOA записи с чужими именами: панель сначала валидирует `$ORIGIN`
   и владельцев (это ловит самую частую ошибку «взял экспорт другой зоны»).
10. **Возможности определяются один раз при старте** (`pdns.Probe`) и кэшируются;
    при недоступном PowerDNS панель считает все разделы доступными и показывает
    ошибку по факту обращения, а не прячет UI.
11. **Статистика нормализуется на бэкенде** (карточки метрик, `queries_by_type`,
    `maps`, `rings`), потому что набор и типы метрик заметно различаются между
    версиями PowerDNS.
12. **OpenAPI-документ генерируется из кода** и отдаётся как `GET /api/openapi.json`
    (вместо отдельного `docs/openapi.yaml`): так он не может разойтись с реализацией,
    а тест дополнительно обходит реальные маршруты chi и падает при расхождении.
13. **Резервные коды 2FA хранятся как sha256-хэши**, а не bcrypt: коды
    высокоэнтропийные и одноразовые, а десять bcrypt-сравнений на каждый вход давали
    бы секундные задержки и риск отказа в обслуживании.
14. **Завершение сессии немедленное**: помимо подписи access-токена проверяется
    живость цепочки refresh-токенов (одним индексированным запросом), иначе отзыв
    сессии ждал бы истечения access-токена (до 15 минут).
15. **Откат из аудита не поддерживает массовые операции** (`record.bulk`):
    одна запись аудита описывает до 1000 изменений, и «откат всего пакета» без
    просмотра плана опасен. Откатываются поштучные операции над записями и
    metadata; для пакетных изменений нужно применить обратную массовую операцию.
16. **Метрики Prometheus реализованы своим реестром** (~150 строк на stdlib)
    вместо `prometheus/client_golang`: нужны только счётчики и gauge, а лишняя
    зависимость тянет заметный объём кода.
17. **Локализация сделана без vue-i18n** (отклонение от плана): рантайм-компиляция
    сообщений vue-i18n использует `new Function`, а строгий CSP панели
    (`script-src 'self'`) это запрещает — приложение падало в браузере. Вместо
    зависимости — собственный модуль `src/i18n` (~90 строк): словари `ru`/`en`
    (по 665 ключей, паритет проверяется), реактивная подстановка параметров
    `{name}`, переключатель в шапке, выбор в `localStorage`. Бандл стал меньше
    (445 КБ против 509 КБ с vue-i18n), CSP остался строгим.
18. **Локализация покрывает интерфейс, но не сообщения API**: тексты ошибок
    сервера всегда на русском (серверная локализация по заголовку `Accept-Language`
    не делалась).

## Ограничения (осознанно вне объёма)

Безопасность: LDAP/AD/OIDC/SAML, встроенный TLS, самоблокировка учётной записи
после N неудач (сейчас только лимит запросов).

Инфраструктура: мультисерверный PDNS в UI, поддержка Recursor, Terraform-провайдер.

Прочее: комментарии к RRSet, массовые операции с записями, откат изменения из
аудита, SMTP-уведомления, Prometheus-метрики.

План развития — `plan-v2.md`. Реализованы фазы **P0** (DNSSEC, TSIG, supermasters,
metadata, экспорт/импорт, обратные зоны, шаблоны, мониторинг, поиск), **P1**
(per-zone ACL и группы, TOTP, сессии и rate-limit, DynDNS 2, API-токены и OpenAPI)
и **P2** (комментарии к RRSet, массовые операции, откат из аудита, SMTP-уведомления,
метрики Prometheus, английская локализация).

## Язык разработки

- Бэкенд: Go
- Фронтенд: JavaScript (Vue 3 single-file components), CSS (Tailwind CSS)
- Форматы конфигурации и API: YAML, JSON, OpenAPI 3.1

## Лицензия

Проект распространяется по [Apache License 2.0](LICENSE).

Copyright 2026 PowerDNSGoAdmin contributors.

Сторонние зависимости сохраняют собственные лицензии: Go-модули (chi, sqlx,
go-sqlite, jwt, bcrypt, yaml, go-qrcode) и фронтенд-пакеты (Vue, Pinia,
Vue Router, Axios, Vite, Tailwind CSS, PostCSS, Autoprefixer) распространяются
по соответствующим open-source лицензиям.
