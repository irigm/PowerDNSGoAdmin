# PowerDNSGoAdmin

**English** | [Русский](README.ru.md)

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

Web control panel for **PowerDNS Authoritative**: a single Go binary serves the SPA
(embedded via `//go:embed`) and its own REST API, acting as a proxy layer over the
PowerDNS HTTP API. **The PowerDNS X-API-Key never leaves the backend** — the
frontend knows nothing about it.

- Backend: Go 1.24, [chi](https://github.com/go-chi/chi), [sqlx](https://github.com/jmoiron/sqlx),
  [modernc.org/sqlite](https://modernc.org/sqlite) (pure Go, **no CGO** → a true
  single binary for Windows and Linux), `golang-jwt/jwt/v5`, bcrypt.
- Storage: SQLite (WAL) — users, refresh tokens, audit log, migrations.
- Frontend: Vue 3 (`<script setup>`), Vite 5, Tailwind CSS v3, Pinia, Vue Router 4, Axios.
- Interface in English and Russian (English by default); the switcher is in the header.

## Features

| Section | Capabilities |
|---|---|
| Zones | list with search and record counter, creation (Native/Master/Slave), view, edit kind/masters/account, delete with confirmation by zone name, **export (AXFR) and import from a file**, **Notify / Retrieve AXFR / Rectify** |
| Records | flat table of zone records, add/edit/delete with per-type validation (A, AAAA, CNAME, MX, TXT, NS, PTR, SRV, CAA, SOA), CNAME conflict checks, **PTR helper by IP** |
| DNSSEC | zone keys (KSK/ZSK/CSK), activation/deactivation, generation with algorithm selection, DS/CDS for the registrar, Rectify, warning when DNSSEC is disabled on the server |
| Zone metadata | editor for PowerDNS metadata (ALLOW-AXFR-FROM, SOA-EDIT-API, ALLOW-DNSUPDATE-FROM, etc.) with suggestions |
| TSIG | server keys: create (the value is shown once), change algorithm, delete |
| Supermasters | autoprimary records (IP/CIDR + nameserver + account) for auto-provisioning secondary zones |
| Zone templates | record and NS templates, create a zone from a template, **extend an existing zone (idempotent merge with preview)**, bulk create up to 50 zones |
| Reverse zones | compute `in-addr.arpa`/`ip6.arpa` from an IP and CIDR, create a reverse zone with one click |
| Monitoring | PowerDNS statistics (uptime, latency, queues, queries by type, caches, ring records), server configuration (without secrets), cache flush |
| Search | global search across zones and records (including record content) from the top bar |
| RRSet comments | comments on a record set (text + account), shown in the records table and zone details |
| Bulk operations | parse a record list line by line, bulk create/delete, change TTL and enable/disable in a batch, row selection in the table, dry-run preview with a report and per-row errors |
| Rollback | restore state from an audit log entry (record create/update/delete, metadata) with protection against overwriting someone else's changes (`force`) |
| Email notifications | SMTP: test email, login from a new IP, password reset by an administrator, account creation; the e-mail is stored in the user profile |
| Prometheus metrics | `/metrics` (enabled in the config, optional Bearer token): HTTP requests, PowerDNS requests, logins, audit, active sessions |
| Localization | English (default) and Russian interface, switcher in the header, the choice is saved in the browser |
| Audit | log of all mutations and logins with `old`/`new` (diff card), filters by user/zone/action/period, server-side pagination, the action list comes from the API |
| Users | roles `admin`/`user`, enable/disable, password reset with forced change, protection of the last administrator |
| Zone permissions (ACL) | `read`/`write` permissions on specific zones and on all zones (`*`), user groups, effective permissions with source indication, filtering of the zone list and search by permissions |
| Two-factor authentication | TOTP (RFC 6238) with a QR code, 10 backup codes, two-step login, disabling via password |
| Sessions | list of active sessions (device, IP, expiry), terminate an individual session or all others; a terminated session stops working immediately |
| DynDNS 2 | tokens for routers and scripts, A/AAAA updates (and PTR when a reverse zone exists), `offline=yes`, zone/name/type scoping |
| API tokens | Bearer tokens with `read`/`write`/`admin` scopes and an expiry, the value is shown once |
| API documentation | `GET /api/openapi.json` — OpenAPI 3.1 for all endpoints (generated from code, a test compares it with the routes) |
| Profile | change your own password, forced default password change |

PowerDNS capabilities are detected automatically (`GET /api/capabilities`): sections
not supported by the server version are hidden in the interface rather than producing an error.

## Security

- Passwords — bcrypt cost 12; for a non-existent user a dummy comparison is performed
  (constant-time), so login responds the same way regardless of whether the login exists.
- JWT access (~15 min) and refresh (~7 days) live **only in HttpOnly cookies**
  (`SameSite=Strict`, `Secure` from the config). Access — `Path=/`,
  refresh — `Path=/api/auth` (minimal surface). JS never sees the tokens.
- Refresh tokens are stored in the DB as `sha256` hashes, rotated on every refresh,
  with **reuse-detection**: reusing a revoked token revokes the entire
  chain (`family_id`) and is written to the audit as `auth.refresh_reuse`.
- CSRF: `SameSite=Strict` + middleware validating `Origin`/`Referer` on all
  mutating `/api/*` requests.
- Security headers + CSP, `http.MaxBytesReader` 1 MiB on `/api`, panic-recovery,
  structured logging (`slog` JSON) without secrets.
- All write endpoints (including failures) write an audit log entry with `old`/`new`.
- The default administrator is created with `must_change_password=1`; the last
  active administrator cannot be deleted, demoted, or disabled
  (including self-demotion).
- **Per-zone ACL**: a `user` user cannot see or modify zones they have not been
  granted; the check runs in the zone list, in search, and on every
  zone endpoint (403 with the zone name). `write` permissions include `read`.
- **2FA (TOTP)**: the secret is stored encrypted (AES-256-GCM, key derived from `jwt_secret`),
  a short-lived `totp_pending` cookie (5 minutes) is issued between the password and the code,
  and a session appears only after a correct code; backup codes are stored as
  sha256 hashes and are single-use.
- **Session termination takes effect immediately**: besides the access-token signature,
  the panel checks that its refresh-token chain is still alive (otherwise `401`), so
  revoking a session does not wait for the access token to expire.
- **API tokens** (Bearer) are scoped: `read` cannot change data,
  `admin` is required for admin sections; CSRF validation is not applied to Bearer
  requests (cookies are not involved). Token values are not written to the audit.
- **Login rate-limit**: 10 attempts per 5 minutes per IP+login pair (a separate limit
  for entering the 2FA code), exceeding it returns `429` with `Retry-After`.
- **Metrics** are served only when enabled (`metrics.enabled`); when
  `metrics.token` is set a Bearer token is required, and PowerDNS request metrics have
  low cardinality (path templates, no zone names).
- **Email notifications** are sent asynchronously through a queue, so logging
  into the panel does not depend on SMTP availability; when the queue overflows the email
  is dropped with a warning in the log. Passwords and tokens never end up in emails.
- **Rollback** is available only to an administrator and is protected by a state
  check: if the zone content changed after the recorded operation,
  the rollback is rejected (`409`) until explicitly confirmed with `force`.

## Quick start

Requirements: Go 1.24+, Node.js 18+ (only for building the frontend).

Verified against a real **PowerDNS Authoritative 4.8.3**
(`api=yes`, `webserver=yes`) — only `REPLACE`/`DELETE` are used, so
compatibility starts with PowerDNS 4.0.

PowerDNS must be built/run with the API enabled (`pdns.conf`):

```ini
api=yes
api-key=SECRET
webserver=yes
webserver-address=127.0.0.1
webserver-port=8081
webserver-allow-from=127.0.0.1
```

On the PowerDNS server, the web server must accept connections from the panel host
(`webserver-address` and `webserver-allow-from`), otherwise the panel shows
"PowerDNS is unavailable".

Build and run (Windows, PowerShell):

```powershell
cd O:\projects\Workspace_Go\PowerDNSGoAdmin

# 1) SPA -> frontend/dist (embedded into the binary via go:embed)
npm --prefix frontend ci
npm --prefix frontend run build

# 2) single binary
$env:CGO_ENABLED = "0"
$buildDate = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
go build -trimpath -ldflags "-s -w -X main.Version=1.0.0 -X main.BuildDate=$buildDate" -o pdns-panel.exe .

# 3) run (config.yaml is created automatically on first start)
.\pdns-panel.exe -config config.yaml
```

On first start a `config.yaml` is created (and validation fails with the message
`config: powerdns.api_key is empty`) — fill in the key and run again:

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

The log will show `powerdns connected version=4.8.3` and `panel listening`, the panel
is available at `http://<host>:3000`; log in with `admin` / `admin_password` and a
mandatory password change. For local-machine-only access use
`"listen": "127.0.0.1:3000"`.

Autostart: Linux — a `systemd` unit (`ExecStart=/opt/pdns-panel/pdns-panel -config /opt/pdns-panel/config.yaml`,
`User=pdns-panel`, `Restart=always`); Windows — "Task Scheduler" (trigger
"at computer startup", action — the path to `pdns-panel.exe`, working directory —
the folder with `config.yaml`) or `nssm install pdns-panel`.

Only two files live next to the binary: `config.yaml` (settings, created
automatically) and `panel.db` (SQLite with users, sessions and the audit). DB migrations
are applied automatically at startup, so upgrading is just replacing the binary
and restarting.
Linux/macOS:

```bash
make build          # or: CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.BuildDate=$(date -u +%Y-%m-%dT%H:%M:%SZ)" -o pdns-panel .
./pdns-panel -config config.yaml
```

On first start a `config.yaml` is created with a generated `jwt_secret`,
an empty `powerdns.api_key` and a clear error — fill in the key and run again.

On first start against an empty DB, an administrator is created from the `admin`
section of the configuration — by default **`admin` / `admin_password`** (the panel stores only
the bcrypt hash and requires a password change on first login). The values can be set in
`config.yaml` (`admin.username` / `admin.password`) or with the
`PANEL_ADMIN_USERNAME` / `PANEL_ADMIN_PASSWORD` environment variables — they take precedence over the file.

```yaml
admin:
  username: "admin"
  password: "admin_password"   # initial DB fill and emergency reset
  reset_password: false        # true — emergency reset at startup
```

After the administrator is created, the `admin.password` field can be removed if you do not
plan to use the emergency reset. For a reset, the password must remain in the config.

### If you forgot the administrator password

1. In `config.yaml` set `admin.username`, a new `admin.password` and
   `admin.reset_password: true`.
2. Restart the panel.
3. Log in with the password from `admin.password` — the panel will require changing it.
4. Set `admin.reset_password: false` and restart the panel.

With `reset_password: true` the panel, on **every** start, makes the `admin.username`
user an active administrator, terminates all of their sessions, disables
2FA and backup codes. If the user does not exist, it is created. While the flag
is enabled, the reset repeats on every restart, so after recovery
it must be disabled manually.

There is no `PANEL_ADMIN_RESET_PASSWORD` flag: `admin.reset_password` is read only
from the configuration file. `admin.password` is stored in plain text — restrict
access to the file (mode `0600`).

The panel listens on `http://127.0.0.1:3000` (see `listen` in the config).

## Installing on Linux (next to powerdns-admin)

The panel does not conflict with `powerdns-admin`: it has its own port, its own DB (SQLite) and
its own access to PowerDNS via the API. It shares nothing except PowerDNS itself.

### Option A: Docker (like powerdns-admin)

The repository contains a `Dockerfile` (multi-stage: Node → Go → alpine, ~30 MB,
without CGO) and an example `docker-compose.yml`. The default port is **3001** so as not to
collide with 9191.

```bash
# on the server where powerdns-admin is already running
git clone <repository> pdns-go-admin   # or copy the project directory
cd pdns-go-admin

# check the PowerDNS address and key in docker-compose.yml
docker compose up -d --build
docker compose logs -f pdns-go-admin
```

The panel will be at `http://<server>:3001`. Settings and the DB live in `./data-pdns-go`
(created automatically, user 1000:1000 — like powerdns-admin).
`config.yaml` is created automatically; the `PANEL_*` variables from compose take precedence
over the file.

A note on `api_url`: inside the container `127.0.0.1` is the container itself, so you
need the real PowerDNS address (`http://192.168.200.85:8081`). If PowerDNS
listens only on the host's localhost, add `extra_hosts: host.docker.internal:host-gateway`
and use `http://host.docker.internal:8081`.

### Option B: systemd (without Docker)

```bash
sudo useradd -r -s /usr/sbin/nologin -d /opt/pdns-panel pdns-panel
sudo mkdir -p /opt/pdns-panel && sudo chown pdns-panel: /opt/pdns-panel

# build (requires Go 1.24+ and Node 18+)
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
# Additional isolation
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

### What's next (both options)

1. Open `http://<server>:3001`, log in with `admin` / `admin_password`, change the password.
2. Create users and groups, grant zone permissions.
3. For HTTPS access put the panel behind nginx/Caddy (see the section above) and
   set `PANEL_COOKIE_SECURE=true`.
4. Upgrade: `docker compose up -d --build` (or replace the binary and
   `systemctl restart`) — DB migrations are applied automatically.

## Configuration

`config.yaml` (example — `config.example.yaml`; the real file is in `.gitignore`).
Commented YAML is generated automatically on first start; JSON is also
accepted (YAML 1.2 is a superset of it):

```yaml
# Panel address: ":3000" — all interfaces, "127.0.0.1:3000" — local only.
listen: ":3000"

# true — if the panel is served over HTTPS (behind a reverse proxy).
cookie_secure: false

# Panel database file: users, sessions, audit.
database_path: "panel.db"

# Public panel address — substituted into notification emails.
public_url: ""

access_ttl_minutes: 15
refresh_ttl_days: 7

powerdns:
  api_url: "http://127.0.0.1:8081"
  api_key: "CHANGE_ME"
  server_id: "localhost"
  timeout_seconds: 10

# Administrator created on first start on an empty database.
admin:
  username: "admin"
  password: "admin_password"
  reset_password: false

defaults:
  nameservers: ["ns1.example.net.", "ns2.example.net."]
  record_ttl: 3600

# Empty → generated and written to the file.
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

| Field | Meaning |
|---|---|
| `listen` | panel address |
| `cookie_secure` | set `Secure` on cookies — **set to `true` when running behind an HTTPS proxy** |
| `database_path` | SQLite file (`:memory:` for tests) |
| `jwt_secret` | HS256 key; empty → 32 random bytes (base64) are generated and written to the file |
| `access_ttl_minutes` / `refresh_ttl_days` | token lifetimes |
| `powerdns.api_url` | base URL of the PowerDNS web server |
| `powerdns.api_key` | X-API-Key (required) |
| `powerdns.server_id` | usually `localhost` |
| `powerdns.timeout_seconds` | timeout for PowerDNS requests (GET is retried once on a network error) |
| `admin.username` / `admin.password` | administrator for the initial DB fill and emergency reset (password minimum 8 characters); `password` is also used with `reset_password: true` |
| `admin.reset_password` | `true` — on every start, reset the password/sessions/2FA of the `admin.username` user and grant the `admin` role; after recovery it must be `false` |
| `defaults.nameservers` | default NS for new zones |
| `defaults.record_ttl` | default TTL and the default for records |
| `public_url` | panel address for links in emails |
| `metrics.enabled`, `metrics.path`, `metrics.token` | Prometheus metrics export and optional access token |
| `smtp.*` | notification sending: `tls` — `none`, `starttls` or `tls`; `notify_on_*` enable events |

Environment variables override the file:

```
PANEL_LISTEN, PANEL_DB_PATH, PANEL_PDNS_API_URL, PANEL_PDNS_API_KEY,
PANEL_PDNS_SERVER_ID, PANEL_JWT_SECRET, PANEL_COOKIE_SECURE,
PANEL_ADMIN_USERNAME, PANEL_ADMIN_PASSWORD, PANEL_PUBLIC_URL,
PANEL_METRICS_ENABLED, PANEL_METRICS_TOKEN,
PANEL_SMTP_ENABLED, PANEL_SMTP_HOST, PANEL_SMTP_PORT,
PANEL_SMTP_USERNAME, PANEL_SMTP_PASSWORD, PANEL_SMTP_FROM
```

`PANEL_JWT_SECRET` and `PANEL_ADMIN_PASSWORD` are never written to the file.
`admin.reset_password` deliberately has no env override and is read only
from the file.

## Deploying behind a reverse proxy with TLS

TLS termination happens at the proxy (the panel does not do TLS itself; this is by design),
and the panel listens on localhost.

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

Important: `Host` must reach the panel (it is used in `OriginGuard` and for
cookies), and `X-Forwarded-For` — so that the audit records the real client IP.
In `config.yaml`, when running behind HTTPS, set `cookie_secure: true`.

## REST API

Error format: `{"error": "message", "details": {...}}`. All `/api/*` except
`/api/health`, `/api/auth/login`, `/api/auth/refresh` are under `RequireAuth`;
`/api/users*` are under `RequireAdmin`.

| Method | Path | Purpose |
|---|---|---|
| POST | `/api/auth/login` | login, sets access+refresh cookies |
| POST | `/api/auth/refresh` | refresh-token rotation |
| POST | `/api/auth/logout` | revoke refresh, clear cookies |
| GET | `/api/auth/me` | current user |
| POST | `/api/auth/change-password` | change your own password |
| GET | `/api/zones?search=` | zone list |
| POST | `/api/zones` | create a zone |
| GET | `/api/zones/{zoneID}` | zone + flat record list |
| PUT | `/api/zones/{zoneID}` | kind / masters / account |
| DELETE | `/api/zones/{zoneID}` | delete a zone |
| POST | `/api/zones/{zoneID}/records` | add a record |
| PUT | `/api/zones/{zoneID}/records` | update a record (`old`/`new`) |
| DELETE | `/api/zones/{zoneID}/records` | delete a record |
| POST | `/api/zones/{zoneID}/records/bulk` | bulk operations (create/delete/set_ttl/set_disabled, `dry_run`) |
| PUT | `/api/zones/{zoneID}/comments` | replace RRSet comments |
| POST | `/api/audit/{id}/rollback` | roll back a change by audit entry (admin, `force`) |
| POST | `/api/notifications/test` | test email (admin) |
| PUT | `/api/auth/me` | update your own e-mail |
| GET | `/metrics` | Prometheus metrics (if `metrics.enabled`) |
| GET | `/api/audit` | audit log (`page`, `limit`, `user`, `zone`, `action`, `from`, `to`) |
| GET | `/api/audit/actions` | list of actions for the log filter |
| GET | `/api/capabilities` | which sections the connected PowerDNS supports |
| GET | `/api/zones/{zoneID}/export` | export a zone in AXFR format (`text/plain`) |
| POST | `/api/zones/import` | import a zone from AXFR text (body limit 5 MiB) |
| POST | `/api/zones/bulk` | bulk zone creation (up to 50 names per request) |
| POST | `/api/zones/{zoneID}/apply-template` | extend a zone from a template (`dry_run`/`merge`) |
| POST | `/api/zones/{zoneID}/notify` \| `/axfr-retrieve` \| `/rectify` | zone operations |
| GET/PUT/DELETE | `/api/zones/{zoneID}/metadata[/{kind}]` | zone metadata (`/metadata/kinds` — suggestions) |
| GET/POST | `/api/zones/{zoneID}/dnssec[/keys]` | DNSSEC: state and key creation |
| PUT/DELETE | `/api/zones/{zoneID}/dnssec/keys/{keyID}` | activate/publish and delete a key |
| GET/POST/PUT/DELETE | `/api/tsigkeys[/{id}]` | TSIG keys (admin) |
| GET/POST/DELETE | `/api/supermasters[/{ip}/{nameserver}]` | supermasters/autoprimary (admin) |
| GET/POST/PUT/DELETE | `/api/templates[/{id}]` | zone templates (admin; `/{id}/preview?zone=`) |
| GET | `/api/server` \| `/statistics` \| `/config` | PowerDNS monitoring |
| POST | `/api/server/cache/flush` | flush the PowerDNS cache |
| GET | `/api/search?q=&max=` | global search |
| GET | `/api/tools/reverse` \| `/prefix` \| `/reverse-zone` | reverse-zone calculations |
| GET/POST | `/api/users` | list / create (admin) |
| PUT/DELETE | `/api/users/{id}` | update / delete (admin) |
| GET/PUT | `/api/users/{id}/permissions` | personal zone permissions (admin) |
| GET/POST/PUT/DELETE | `/api/groups[/{id}]` | groups (admin) |
| PUT | `/api/groups/{id}/members` \| `/permissions` | group membership and permissions (admin) |
| POST | `/api/auth/totp` | second login step (2FA code or backup code) |
| GET/POST/DELETE | `/api/auth/totp` (+`/setup`, `/confirm`) | state, setup, confirmation, disabling 2FA |
| GET | `/api/auth/sessions` | active sessions |
| DELETE | `/api/auth/sessions/{familyID}` \| POST `/revoke-others` | terminate sessions |
| GET/POST/DELETE | `/api/tokens[/{id}]` | API tokens (Bearer) |
| GET/POST/DELETE | `/api/dyndns/tokens[/{id}]` | DynDNS tokens |
| GET/POST | `/nic/update` | DynDNS 2 protocol (Basic auth: login + token) |
| GET | `/api/openapi.json` | OpenAPI 3.1 document |
| GET | `/api/health` | public liveness probe |
| GET | `/api/health/pdns` | PowerDNS availability and version |

## Tests

```bash
go vet ./...
go test ./...
CGO_ENABLED=0 go build -o pdns-panel .
```

Coverage: SQLite migrations/repositories, bcrypt and JWT (roundtrip, forgery,
expiry), cookie flags, `OriginGuard`, security headers, body limit, the PDNS client
on `httptest` (successes, 422, 404, timeout, GET retry, no key leakage),
record validation, reverse zones (`dnsutil`: PTR, ip6.arpa, round-trip), SPA
serving (deep-link fallback, immutable asset cache, 404 on missing static
files, path-traversal protection), as well as integration scenarios through the real
router with a mock PowerDNS: login flow, refresh rotation + reuse, zone and record CRUD,
audit `old`/`new`, role permissions, last-administrator guard, zone operations
(export/import/notify/rectify), metadata, DNSSEC keys (including a server without
`dnssec=yes`), TSIG, supermasters, templates (idempotent merge), bulk
creation, monitoring (statistics normalization) and global search.
Additionally (P2): RRSet comments, bulk record operations (including
dry-run, per-row errors and apex-invariant protection), rollback from the audit
(including the 409 conflict and forced rollback), Prometheus metrics (format,
label escaping, cardinality), SMTP (receiving emails on a test
SMTP server, header encoding, background queue, templates) and user e-mail.
Additionally (P1): TOTP (comparison against RFC 6238 test vectors and the full
login/backup-code scenario), 2FA secret encryption, login attempt limit, session
lifecycle, zone permissions (policy unit tests + integration checks for
403/filtering), groups, API-token scopes, the DynDNS 2 protocol (good/nochg/
badauth/nohost/abuse/offline) and verification of the OpenAPI document against the real routes.

### Manual acceptance scenario

1. `./pdns-panel` → `http://127.0.0.1:3000` → log in with `admin` / `admin_password`.
2. Forced password change (modal/profile page).
3. Create the zone `example.org` (NS are substituted from the config).
4. Add `A`, `AAAA`, `CNAME`, `MX`, `TXT` — and negative checks:
   invalid IP (422), CNAME conflict (409), duplicate (409).
5. Update a record, delete it, delete the last record in an RRSet.
6. Audit log: `old`/`new` are visible for every mutation.
7. Create the user `user`, log in as them: zones are available, `/users` is not.
8. Delete a zone with confirmation by name.
9. Log out and log in again; check the deep link `/zones/example.org.` + F5 (not 404).
10. Export a zone (download the AXFR file) and import it back under a new name.
11. "Metadata" tab: set `ALLOW-AXFR-FROM`, update and delete it.
12. "DNSSEC" tab: add a KSK, copy the DS, run Rectify.
13. Monitoring: metrics, queries by type, "Configuration" tab, cache flush.
14. Zone template → "Extend from template" (again — 0 added).
15. Bulk create 2–3 zones; "Create reverse zone" from `192.168.1.0/24`.
16. Global search in the top bar by name and by record content.
17. Profile: enable 2FA (QR + code), save backup codes, log out and log in
    with the code; verify login with a backup code and disabling 2FA via password.
18. Profile: session list, "Terminate all others" — the second browser loses access.
19. Groups: create a group, add a user, grant `write` on a zone;
    verify that the member sees only their zones and can write in them.
20. Users → "Permissions": grant `read` on one zone and verify that the zone
    list is restricted and another zone returns 403.
21. API tokens: create a `read` token and check with `curl -H "Authorization: Bearer …"`;
    verify that `POST` and admin sections are denied.
22. DynDNS: create a token, run `/nic/update` (good → nochg → offline) and
    see the record change in the zone.
23. Open `/api/openapi.json` and verify that the document describes all sections.
24. Comments: add a comment to a record, see the indicator in the table,
    clear the comments.
25. Bulk operations: paste a record list into "Bulk import", click
    "Check" (plan and per-row errors), then "Apply"; select rows
    and change TTL in a batch.
26. Audit: expand the `record.update` entry and click "Roll back change";
    verify that the value has been restored, and a repeated rollback gives a conflict.
27. Metrics: enable `metrics.enabled`, open `/metrics` (with the token) and
    verify the presence of `pdns_panel_*` series.
28. SMTP: set an address in the profile, click "Test email" in monitoring,
    then log in from a different `X-Forwarded-For` and receive a new-IP warning.
29. Switch the language RU/EN in the header and reload the page — the choice is preserved.

## PowerDNS compatibility: what was learned on a real server

The panel was tested against PowerDNS Authoritative **4.8.3**. Version differences that
are already handled in the code:

| What | 4.8.3 behavior | How it is solved |
|---|---|---|
| Record counter | no `record_count` field | counted by RRSet (see note 2) |
| `size` in ring statistics | a string (`"6"`), not a number | the field is not parsed, the size is taken from the array length |
| Queries by type | not `qtype-A`, but `response-by-qtype` (`MapStatisticItem`) | map statistics are parsed |
| Metric names | `qsize-q`, `servfail-packets`, `nxdomain-packets`, `query-cache-hit/miss` | synonym table + `*hitrate` computed from hit/miss |
| DNSSEC | without `dnssec=yes`/`gsqlite3-dnssec=yes` key creation returns an empty 422 | the panel detects this from `/config` and explains the reason before the request |
| Zone export | `{"zone": "..."}` with `Accept: application/json`, text with `text/plain` | we request `text/plain` and accept both formats |
| Global search | searches by mask: `mesh` → 0, `*mesh*` → 6 | the panel wraps the query in `*…*` itself |
| Zone import | requires that the names in the file belong to the zone being created | validation of `$ORIGIN` and record owners (422 with an explanation) |
| `notify`/`axfr-retrieve` | Native zone: `notify` → 204, `axfr-retrieve` → 422 | the PowerDNS message is passed through as-is |


## Project structure

```
main.go              startup: config -> db -> migrate -> bootstrap admin -> probe -> router
embed.go             //go:embed all:frontend/dist
config/              JSON loading + env overrides + auto-generated jwt_secret
database/            SQLite: PRAGMA, migrations, users/refresh_tokens/audit/templates/acl/tokens
database/migrations/ 0001_init.sql … 0007_user_email.sql
auth/                bcrypt, JWT/cookies, TOTP, secret encryption, limiter,
                     RequireAuth/RequireAdmin/RequireZoneAccess/OriginGuard/headers
authz/               zone permission policy (per-zone ACL)
dnsvalidate/         name and record validation (source of truth for the frontend)
dnsutil/             reverse zones: PTR, in-addr.arpa/ip6.arpa, prefixes
metrics/             Prometheus metrics registry (stdlib, no dependencies)
notify/              SMTP sending and email templates (stdlib)
pdns/                PowerDNS HTTP API client (zones/records/dnssec/tsig/metadata/…)
handlers/            router + auth/zones/records/zoneops/dnssec/tsigkeys/metadata/
                     templates/bulk/monitor/search/tools/audit/users/groups/profile/
                     tokens/dyndns/openapi/comments/bulkrecords/rollback/
                     notifications/metrics/health/spa/respond
frontend/            Vite + Vue 3 + Tailwind (src/…)
```
## Implementation notes and deviations from the plan

1. **`//go:embed` lives in the root `embed.go`**, not in `handlers/spa.go`:
   the `go:embed` directive cannot reference directories above the package. In
   `handlers/spa.go` the `SPAHandler(fs.FS)` handler remains, and the root passes
   `frontendFS()`.
2. **`record_count` in the zone list** is not returned by PowerDNS 4.8.x at all (the field
   appeared in newer versions), so the panel counts records by RRSet: for
   each zone it performs `GET /zones/{id}?record_count=true` with a concurrency
   limit (8) and an overall timeout of 15 s; the PDNS response is used only if
   it has no `rrsets`. The counter matches the number of rows in the zone's record table.
   With more than 200 zones in the list the counter is not computed ("—" in the column) so
   the list opens instantly; on a request error for a specific zone it is also "—".
3. **Apex protection is implemented via zone invariants**, not by forbidding any operations:
   after applying patches the zone must retain exactly one `SOA` and at least
   one apex `NS`. Therefore you cannot delete the SOA or the last apex NS (422),
   but you can edit SOA/NS and delete extra apex NS records.
4. **A record name without a trailing dot is treated as relative** and is completed with
   the zone name (`www` → `www.example.org.`, `@`/empty → apex). A name with a dot
   is treated as absolute and must belong to the zone.
5. **`schema_migrations` is created by the migrator**, not by `0001_init.sql` — the table is needed
   before the first migration is applied.
6. **Dependencies are pinned for Go 1.24** (`modernc.org/sqlite v1.34.5`,
   `golang.org/x/crypto v0.31.0`, `chi v5.1.0`, `go-chi`/`jwt v5.2.1`) instead of
   `@latest`, to avoid pulling in toolchain 1.26.
7. **JWTs get a unique `jti`** — otherwise two tokens issued in the same
   second would be byte-for-byte equal and violate `UNIQUE(token_hash)`.
8. A password reset by an administrator (or disabling an account) **revokes all
   of the user's refresh tokens** — this strengthens the threat model, but is not described
   explicitly in the plan.
9. **Zone import does not send the `zone` field to PowerDNS directly** if the file
   contains non-SOA records with foreign names: the panel first validates `$ORIGIN`
   and the owners (this catches the most common mistake "I took an export of another zone").
10. **Capabilities are detected once at startup** (`pdns.Probe`) and cached;
    when PowerDNS is unavailable the panel considers all sections available and shows
    an error on actual access rather than hiding the UI.
11. **Statistics are normalized on the backend** (metric cards, `queries_by_type`,
    `maps`, `rings`), because the set and types of metrics differ noticeably between
    PowerDNS versions.
12. **The OpenAPI document is generated from code** and served as `GET /api/openapi.json`
    (instead of a separate `docs/openapi.yaml`): this way it cannot diverge from the implementation,
    and a test additionally walks the real chi routes and fails on a mismatch.
13. **2FA backup codes are stored as sha256 hashes**, not bcrypt: the codes are
    high-entropy and single-use, and ten bcrypt comparisons per login would cause
    second-long delays and a denial-of-service risk.
14. **Session termination is immediate**: besides the access-token signature, the
    liveness of the refresh-token chain is checked (with a single indexed query), otherwise revoking a
    session would wait for the access token to expire (up to 15 minutes).
15. **Rollback from the audit does not support bulk operations** (`record.bulk`):
    a single audit entry describes up to 1000 changes, and "rolling back the whole batch" without
    reviewing the plan is dangerous. Individual operations on records and
    metadata are rolled back; for batch changes you need to apply the inverse bulk operation.
16. **Prometheus metrics are implemented with a custom registry** (~150 lines on stdlib)
    instead of `prometheus/client_golang`: only counters and gauges are needed, and an extra
    dependency pulls in a noticeable amount of code.
17. **Localization is done without vue-i18n** (a deviation from the plan): vue-i18n's
    runtime compilation of messages uses `new Function`, and the panel's strict CSP
    (`script-src 'self'`) forbids this — the application crashed in the browser. Instead of the
    dependency there is a custom `src/i18n` module (~90 lines): `ru`/`en` dictionaries
    (665 keys each, parity is checked), reactive parameter substitution
    `{name}`, a switcher in the header, the choice in `localStorage`. The bundle became smaller
    (445 KB vs 509 KB with vue-i18n), and the CSP stayed strict.
18. **Localization covers the interface, not API messages**: server error texts
    are always in Russian (server-side localization by the `Accept-Language` header
    was not implemented).

## Limitations (deliberately out of scope)

Security: LDAP/AD/OIDC/SAML, built-in TLS, self-locking of an account
after N failures (currently only rate limiting).

Infrastructure: multi-server PDNS in the UI, Recursor support, Terraform provider.

Other: RRSet comments, bulk record operations, rollback from the audit, SMTP notifications,
Prometheus metrics.

The roadmap is in `plan-v2.md`. The phases **P0** (DNSSEC, TSIG, supermasters,
metadata, export/import, reverse zones, templates, monitoring, search), **P1**
(per-zone ACL and groups, TOTP, sessions and rate-limit, DynDNS 2, API tokens and OpenAPI)
and **P2** (RRSet comments, bulk operations, rollback from the audit, SMTP notifications,
Prometheus metrics, English localization) are implemented.

## Languages

- Backend: Go
- Frontend: JavaScript (Vue 3 single-file components), CSS (Tailwind CSS)
- Config and API formats: YAML, JSON, OpenAPI 3.1

## License

Released under the [Apache License 2.0](LICENSE).

Copyright 2026 PowerDNSGoAdmin contributors.

Third-party dependencies remain under their own licenses: the Go modules (chi, sqlx,
go-sqlite, jwt, bcrypt, yaml, go-qrcode) and the frontend packages (Vue, Pinia,
Vue Router, Axios, Vite, Tailwind CSS, PostCSS, Autoprefixer) are distributed under
their respective open-source licenses.
