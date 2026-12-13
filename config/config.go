// Package config загружает и валидирует конфигурацию панели.
//
// Источник конфигурации: YAML-файл (по умолчанию config.yaml рядом с
// бинарником), поверх которого накладываются переменные окружения PANEL_*.
// JSON тоже принимается — YAML 1.2 является его надмножеством, поэтому старые
// config.json читаются без изменений.
package config

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	DefaultListen         = ":3000"
	DefaultDatabasePath   = "panel.db"
	DefaultAccessTTLMin   = 15
	DefaultRefreshTTLDays = 7
	DefaultPDNSAPIURL     = "http://127.0.0.1:8081"
	DefaultPDNSServerID   = "localhost"
	DefaultPDNSTimeoutSec = 10
	DefaultRecordTTL      = 3600

	MinRecordTTL = 30
	MaxRecordTTL = 86400 * 7

	DefaultMetricsPath = "/metrics"
	DefaultSMTPPort    = 587
	DefaultSMTPTLS     = "starttls"

	// Учётная запись администратора, создаваемая при первом запуске на пустой БД.
	DefaultAdminUsername   = "admin"
	DefaultAdminPassword   = "admin_password"
	MinAdminPasswordLength = 8
	DefaultConfigFileName  = "config.yaml"
)

// PowerDNS описывает подключение к HTTP API PowerDNS.
type PowerDNS struct {
	APIURL         string `yaml:"api_url" json:"api_url"`
	APIKey         string `yaml:"api_key" json:"api_key"`
	ServerID       string `yaml:"server_id" json:"server_id"`
	TimeoutSeconds int    `yaml:"timeout_seconds" json:"timeout_seconds"`
}

// Defaults содержит значения по умолчанию для создаваемых зон и записей.
type Defaults struct {
	Nameservers []string `yaml:"nameservers" json:"nameservers"`
	RecordTTL   int      `yaml:"record_ttl" json:"record_ttl"`
}

// Metrics описывает экспорт метрик Prometheus.
type Metrics struct {
	Enabled bool   `yaml:"enabled" json:"enabled"`
	Path    string `yaml:"path" json:"path"`
	// Token — необязательный Bearer-токен для доступа к /metrics.
	Token string `yaml:"token" json:"token"`
}

// SMTP описывает отправку уведомлений по почте.
type SMTP struct {
	Enabled            bool   `yaml:"enabled" json:"enabled"`
	Host               string `yaml:"host" json:"host"`
	Port               int    `yaml:"port" json:"port"`
	Username           string `yaml:"username" json:"username"`
	Password           string `yaml:"password" json:"password"`
	From               string `yaml:"from" json:"from"`
	TLS                string `yaml:"tls" json:"tls"` // none | starttls | tls
	InsecureSkipVerify bool   `yaml:"insecure_skip_verify" json:"insecure_skip_verify"`
	TimeoutSeconds     int    `yaml:"timeout_seconds" json:"timeout_seconds"`

	NotifyOnLoginNewIP    bool `yaml:"notify_on_login_new_ip" json:"notify_on_login_new_ip"`
	NotifyOnPasswordReset bool `yaml:"notify_on_password_reset" json:"notify_on_password_reset"`
	NotifyOnUserCreated   bool `yaml:"notify_on_user_created" json:"notify_on_user_created"`
}

// Admin — учётная запись администратора, которая создаётся при первом запуске
// на пустой базе. Password также используется при аварийном сбросе через
// ResetPassword: панель хранит только bcrypt-хэш и потребует сменить пароль
// при первом входе.
type Admin struct {
	Username string `yaml:"username" json:"username"`
	Password string `yaml:"password" json:"password"`
	// ResetPassword включает аварийное восстановление учётки при каждом старте:
	// пользователь Username становится активным администратором с паролем
	// Password, все его сессии и 2FA сбрасываются. Намеренно не имеет
	// env-переопределения, чтобы флаг нельзя было оставить включённым в
	// systemd/docker-compose. После восстановления его нужно выключить вручную.
	ResetPassword bool `yaml:"reset_password" json:"reset_password"`
}

// Config — полная конфигурация панели.
type Config struct {
	Listen           string `yaml:"listen" json:"listen"`
	CookieSecure     bool   `yaml:"cookie_secure" json:"cookie_secure"`
	DatabasePath     string `yaml:"database_path" json:"database_path"`
	JWTSecret        string `yaml:"jwt_secret" json:"jwt_secret"`
	AccessTTLMinutes int    `yaml:"access_ttl_minutes" json:"access_ttl_minutes"`
	RefreshTTLDays   int    `yaml:"refresh_ttl_days" json:"refresh_ttl_days"`
	// PublicURL — адрес панели для ссылок в письмах (необязательно).
	PublicURL string   `yaml:"public_url" json:"public_url"`
	PowerDNS  PowerDNS `yaml:"powerdns" json:"powerdns"`
	Defaults  Defaults `yaml:"defaults" json:"defaults"`
	Admin     Admin    `yaml:"admin" json:"admin"`
	Metrics   Metrics  `yaml:"metrics" json:"metrics"`
	SMTP      SMTP     `yaml:"smtp" json:"smtp"`

	// Path — откуда загружен конфиг (для сообщений и записи секрета).
	Path string `yaml:"-" json:"-"`
	// Created указывает, что файл конфигурации был создан при загрузке.
	Created bool `yaml:"-" json:"-"`
}

func defaultConfig() *Config {
	return &Config{
		Listen:           DefaultListen,
		CookieSecure:     false,
		DatabasePath:     DefaultDatabasePath,
		AccessTTLMinutes: DefaultAccessTTLMin,
		RefreshTTLDays:   DefaultRefreshTTLDays,
		PowerDNS: PowerDNS{
			APIURL:         DefaultPDNSAPIURL,
			ServerID:       DefaultPDNSServerID,
			TimeoutSeconds: DefaultPDNSTimeoutSec,
		},
		Defaults: Defaults{
			Nameservers: []string{"ns1.example.net.", "ns2.example.net."},
			RecordTTL:   DefaultRecordTTL,
		},
		Admin: Admin{
			Username:      DefaultAdminUsername,
			Password:      DefaultAdminPassword,
			ResetPassword: false,
		},
		Metrics: Metrics{Enabled: false, Path: DefaultMetricsPath},
		SMTP: SMTP{
			Enabled:               false,
			Port:                  DefaultSMTPPort,
			TLS:                   DefaultSMTPTLS,
			TimeoutSeconds:        15,
			NotifyOnLoginNewIP:    true,
			NotifyOnPasswordReset: true,
			NotifyOnUserCreated:   true,
		},
	}
}

// Load читает конфигурацию по пути path (пустой path => ./config.yaml).
// Отсутствующий файл создаётся с примером значений. Пустой jwt_secret
// генерируется и сохраняется в файл.
func Load(path string) (*Config, error) {
	if strings.TrimSpace(path) == "" {
		path = DefaultConfigFileName
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("config: resolve path: %w", err)
	}

	cfg := defaultConfig()
	cfg.Path = abs

	data, err := os.ReadFile(abs)
	switch {
	case err == nil:
		// Редакторы Windows часто добавляют BOM — он ломает разбор.
		data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
		if len(bytes.TrimSpace(data)) > 0 {
			if err := yaml.Unmarshal(data, cfg); err != nil {
				return nil, fmt.Errorf("config: parse %s: %w", abs, err)
			}
		}
	case errors.Is(err, os.ErrNotExist):
		cfg.Created = true
	default:
		return nil, fmt.Errorf("config: read %s: %w", abs, err)
	}

	if err := applyEnv(cfg); err != nil {
		return nil, err
	}
	applyDefaults(cfg)

	generatedSecret := false
	if cfg.JWTSecret == "" {
		secret, err := generateSecret()
		if err != nil {
			return nil, err
		}
		cfg.JWTSecret = secret
		generatedSecret = true
	}

	// Файл пишем до валидации, чтобы пользователь мог его отредактировать,
	// даже если запуск прервался из-за незаполненного api_key.
	if cfg.Created {
		if err := writeTemplate(cfg); err != nil {
			return nil, err
		}
	} else if generatedSecret {
		if err := patchSecret(cfg); err != nil {
			return nil, fmt.Errorf(
				"%w (jwt_secret сгенерирован, но его не удалось сохранить: "+
					"дайте права на запись в файл конфигурации или задайте jwt_secret вручную)", err)
		}
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func applyDefaults(cfg *Config) {
	d := defaultConfig()
	if strings.TrimSpace(cfg.Listen) == "" {
		cfg.Listen = d.Listen
	}
	if strings.TrimSpace(cfg.DatabasePath) == "" {
		cfg.DatabasePath = d.DatabasePath
	}
	if cfg.AccessTTLMinutes <= 0 {
		cfg.AccessTTLMinutes = d.AccessTTLMinutes
	}
	if cfg.RefreshTTLDays <= 0 {
		cfg.RefreshTTLDays = d.RefreshTTLDays
	}
	if strings.TrimSpace(cfg.PowerDNS.APIURL) == "" {
		cfg.PowerDNS.APIURL = d.PowerDNS.APIURL
	}
	cfg.PowerDNS.APIURL = strings.TrimRight(strings.TrimSpace(cfg.PowerDNS.APIURL), "/")
	if strings.TrimSpace(cfg.PowerDNS.ServerID) == "" {
		cfg.PowerDNS.ServerID = d.PowerDNS.ServerID
	}
	if cfg.PowerDNS.TimeoutSeconds <= 0 {
		cfg.PowerDNS.TimeoutSeconds = d.PowerDNS.TimeoutSeconds
	}
	if cfg.Defaults.RecordTTL < MinRecordTTL || cfg.Defaults.RecordTTL > MaxRecordTTL {
		cfg.Defaults.RecordTTL = d.Defaults.RecordTTL
	}
	cleaned := make([]string, 0, len(cfg.Defaults.Nameservers))
	for _, ns := range cfg.Defaults.Nameservers {
		if ns = strings.TrimSpace(ns); ns != "" {
			cleaned = append(cleaned, ns)
		}
	}
	cfg.Defaults.Nameservers = cleaned

	if strings.TrimSpace(cfg.Admin.Username) == "" {
		cfg.Admin.Username = d.Admin.Username
	}
	cfg.Admin.Username = strings.TrimSpace(cfg.Admin.Username)
	if cfg.Admin.Password == "" {
		cfg.Admin.Password = d.Admin.Password
	}

	if strings.TrimSpace(cfg.Metrics.Path) == "" {
		cfg.Metrics.Path = d.Metrics.Path
	}
	if !strings.HasPrefix(cfg.Metrics.Path, "/") {
		cfg.Metrics.Path = "/" + cfg.Metrics.Path
	}
	if cfg.SMTP.Port <= 0 {
		cfg.SMTP.Port = d.SMTP.Port
	}
	if strings.TrimSpace(cfg.SMTP.TLS) == "" {
		cfg.SMTP.TLS = d.SMTP.TLS
	}
	cfg.SMTP.TLS = strings.ToLower(strings.TrimSpace(cfg.SMTP.TLS))
	if cfg.SMTP.TimeoutSeconds <= 0 {
		cfg.SMTP.TimeoutSeconds = d.SMTP.TimeoutSeconds
	}
	cfg.SMTP.Host = strings.TrimSpace(cfg.SMTP.Host)
	cfg.SMTP.From = strings.TrimSpace(cfg.SMTP.From)
	cfg.PublicURL = strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/")
}

func applyEnv(cfg *Config) error {
	if v, ok := os.LookupEnv("PANEL_LISTEN"); ok && strings.TrimSpace(v) != "" {
		cfg.Listen = strings.TrimSpace(v)
	}
	if v, ok := os.LookupEnv("PANEL_DB_PATH"); ok && strings.TrimSpace(v) != "" {
		cfg.DatabasePath = strings.TrimSpace(v)
	}
	if v, ok := os.LookupEnv("PANEL_PDNS_API_URL"); ok && strings.TrimSpace(v) != "" {
		cfg.PowerDNS.APIURL = strings.TrimSpace(v)
	}
	if v, ok := os.LookupEnv("PANEL_PDNS_API_KEY"); ok {
		cfg.PowerDNS.APIKey = v
	}
	if v, ok := os.LookupEnv("PANEL_PDNS_SERVER_ID"); ok && strings.TrimSpace(v) != "" {
		cfg.PowerDNS.ServerID = strings.TrimSpace(v)
	}
	if v, ok := os.LookupEnv("PANEL_JWT_SECRET"); ok && strings.TrimSpace(v) != "" {
		cfg.JWTSecret = strings.TrimSpace(v)
	}
	if v, ok := os.LookupEnv("PANEL_COOKIE_SECURE"); ok && strings.TrimSpace(v) != "" {
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			return fmt.Errorf("config: PANEL_COOKIE_SECURE: %w", err)
		}
		cfg.CookieSecure = b
	}
	if v, ok := os.LookupEnv("PANEL_PUBLIC_URL"); ok && strings.TrimSpace(v) != "" {
		cfg.PublicURL = strings.TrimSpace(v)
	}
	if v, ok := os.LookupEnv("PANEL_ADMIN_USERNAME"); ok && strings.TrimSpace(v) != "" {
		cfg.Admin.Username = strings.TrimSpace(v)
	}
	if v, ok := os.LookupEnv("PANEL_ADMIN_PASSWORD"); ok && v != "" {
		cfg.Admin.Password = v
	}
	if v, ok := os.LookupEnv("PANEL_METRICS_ENABLED"); ok && strings.TrimSpace(v) != "" {
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			return fmt.Errorf("config: PANEL_METRICS_ENABLED: %w", err)
		}
		cfg.Metrics.Enabled = b
	}
	if v, ok := os.LookupEnv("PANEL_METRICS_TOKEN"); ok {
		cfg.Metrics.Token = strings.TrimSpace(v)
	}
	if v, ok := os.LookupEnv("PANEL_SMTP_ENABLED"); ok && strings.TrimSpace(v) != "" {
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			return fmt.Errorf("config: PANEL_SMTP_ENABLED: %w", err)
		}
		cfg.SMTP.Enabled = b
	}
	if v, ok := os.LookupEnv("PANEL_SMTP_HOST"); ok && strings.TrimSpace(v) != "" {
		cfg.SMTP.Host = strings.TrimSpace(v)
	}
	if v, ok := os.LookupEnv("PANEL_SMTP_PORT"); ok && strings.TrimSpace(v) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return fmt.Errorf("config: PANEL_SMTP_PORT: %w", err)
		}
		cfg.SMTP.Port = n
	}
	if v, ok := os.LookupEnv("PANEL_SMTP_USERNAME"); ok {
		cfg.SMTP.Username = strings.TrimSpace(v)
	}
	if v, ok := os.LookupEnv("PANEL_SMTP_PASSWORD"); ok {
		cfg.SMTP.Password = v
	}
	if v, ok := os.LookupEnv("PANEL_SMTP_FROM"); ok && strings.TrimSpace(v) != "" {
		cfg.SMTP.From = strings.TrimSpace(v)
	}
	return nil
}

// Validate проверяет конфигурацию на внутреннюю согласованность.
func (c *Config) Validate() error {
	if strings.TrimSpace(c.Listen) == "" {
		return errors.New("config: listen is empty")
	}
	if strings.TrimSpace(c.DatabasePath) == "" {
		return errors.New("config: database_path is empty")
	}
	if c.AccessTTLMinutes <= 0 {
		return errors.New("config: access_ttl_minutes must be positive")
	}
	if c.RefreshTTLDays <= 0 {
		return errors.New("config: refresh_ttl_days must be positive")
	}
	if c.RefreshTTL() <= c.AccessTTL() {
		return errors.New("config: refresh_ttl_days must exceed access_ttl_minutes")
	}
	u, err := url.Parse(c.PowerDNS.APIURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("config: powerdns.api_url %q is not a valid http(s) URL", c.PowerDNS.APIURL)
	}
	if strings.TrimSpace(c.PowerDNS.APIKey) == "" {
		return errors.New("config: powerdns.api_key is empty")
	}
	if len(c.JWTSecret) < 16 {
		return errors.New("config: jwt_secret is too short")
	}
	if len(c.Admin.Password) < MinAdminPasswordLength {
		return fmt.Errorf("config: admin.password must be at least %d characters", MinAdminPasswordLength)
	}
	if c.Metrics.Enabled && !strings.HasPrefix(c.Metrics.Path, "/") {
		return errors.New("config: metrics.path must start with /")
	}
	if c.SMTP.Enabled {
		if strings.TrimSpace(c.SMTP.Host) == "" {
			return errors.New("config: smtp.host is required when smtp.enabled is true")
		}
		if strings.TrimSpace(c.SMTP.From) == "" {
			return errors.New("config: smtp.from is required when smtp.enabled is true")
		}
		if c.SMTP.Port <= 0 || c.SMTP.Port > 65535 {
			return errors.New("config: smtp.port must be in range 1..65535")
		}
		switch c.SMTP.TLS {
		case "none", "starttls", "tls":
		default:
			return fmt.Errorf("config: smtp.tls must be none, starttls or tls (got %q)", c.SMTP.TLS)
		}
	}
	return nil
}

// AccessTTL возвращает время жизни access-токена.
func (c *Config) AccessTTL() time.Duration {
	return time.Duration(c.AccessTTLMinutes) * time.Minute
}

// RefreshTTL возвращает время жизни refresh-токена.
func (c *Config) RefreshTTL() time.Duration {
	return time.Duration(c.RefreshTTLDays) * 24 * time.Hour
}

// PDNSTimeout возвращает таймаут запросов к PowerDNS.
func (c *Config) PDNSTimeout() time.Duration {
	return time.Duration(c.PowerDNS.TimeoutSeconds) * time.Second
}

// CookieSecureEnabled сообщает, нужно ли ставить флаг Secure на куки.
func (c *Config) CookieSecureEnabled() bool { return c.CookieSecure }

func generateSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("config: generate jwt secret: %w", err)
	}
	return base64.StdEncoding.EncodeToString(buf), nil
}

// writeTemplate записывает конфигурацию с комментариями (первый запуск).
func writeTemplate(cfg *Config) error {
	body := templateHeader +
		fmt.Sprintf(templateBody,
			cfg.Listen,
			cfg.DatabasePath,
			cfg.AccessTTLMinutes,
			cfg.RefreshTTLDays,
			cfg.PowerDNS.APIURL,
			cfg.PowerDNS.APIKey,
			cfg.PowerDNS.ServerID,
			cfg.PowerDNS.TimeoutSeconds,
			cfg.Admin.Username,
			cfg.Admin.Password,
			cfg.Admin.ResetPassword,
			quoteList(cfg.Defaults.Nameservers),
			cfg.Defaults.RecordTTL,
			cfg.JWTSecret,
		)
	return writeConfigFile(cfg.Path, []byte(body))
}

// patchSecret аккуратно заменяет только jwt_secret, сохраняя комментарии и
// порядок остальных полей (yaml.Node round-trip).
func patchSecret(cfg *Config) error {
	data, err := os.ReadFile(cfg.Path)
	if err != nil {
		return fmt.Errorf("config: read %s: %w", cfg.Path, err)
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return fmt.Errorf("config: parse %s: %w", cfg.Path, err)
	}
	if len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("config: %s: ожидается объект верхнего уровня", cfg.Path)
	}
	mapping := root.Content[0]
	replaced := false
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == "jwt_secret" {
			mapping.Content[i+1].Value = cfg.JWTSecret
			mapping.Content[i+1].Tag = "!!str"
			replaced = true
			break
		}
	}
	if !replaced {
		mapping.Content = append(mapping.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "jwt_secret"},
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: cfg.JWTSecret},
		)
	}
	out, err := yaml.Marshal(&root)
	if err != nil {
		return fmt.Errorf("config: marshal %s: %w", cfg.Path, err)
	}
	return writeConfigFile(cfg.Path, out)
}

func writeConfigFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return fmt.Errorf("config: create dir: %w", err)
		}
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("config: write %s: %w", path, err)
	}
	return nil
}

func quoteList(values []string) string {
	parts := make([]string, 0, len(values))
	for _, v := range values {
		parts = append(parts, `"`+strings.ReplaceAll(v, `"`, `\"`)+`"`)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

const templateHeader = `# PowerDNS Admin — конфигурация панели.
# Файл создан автоматически при первом запуске; правьте и перезапускайте сервис.
# Формат YAML (JSON тоже принимается). Переменные окружения PANEL_* имеют
# приоритет над значениями из файла.

`

const templateBody = `# Адрес панели. ":3000" — все интерфейсы, "127.0.0.1:3000" — только локально.
listen: %q

# Файл базы панели (пользователи, сессии, аудит).
database_path: %q

# Время жизни токенов: access — минуты, refresh — дни.
access_ttl_minutes: %d
refresh_ttl_days: %d

# Ставьте true, если панель доступна по HTTPS (через reverse proxy).
cookie_secure: false

# Публичный адрес панели — попадает в письма уведомлений.
public_url: ""

# Подключение к HTTP API PowerDNS (pdns.conf: api=yes, api-key=...).
powerdns:
  api_url: %q
  api_key: %q
  server_id: %q
  timeout_seconds: %d

# Учётная запись администратора, создаваемая при ПЕРВОМ запуске на пустой базе.
# Панель хранит только bcrypt-хэш и потребует сменить пароль при первом входе.
# Password также используется при аварийном сбросе (reset_password: true).
admin:
  username: %q
  password: %q
  # true — аварийный сброс: при КАЖДОМ запуске сделать admin.username
  # активным администратором с паролем admin.password, завершить сессии
  # и отключить 2FA. После восстановления обязательно поставьте false.
  # Флаг читается только из файла, PANEL_* его не переопределяют.
  reset_password: %t

# Значения по умолчанию для новых зон и записей.
defaults:
  nameservers: %s
  record_ttl: %d

# Секрет для подписи токенов. Сгенерирован автоматически — не меняйте без
# необходимости: смена значения завершит все активные сессии.
jwt_secret: %q

# Метрики Prometheus: включите и при необходимости задайте токен.
metrics:
  enabled: false
  path: "/metrics"
  token: ""

# Уведомления по почте (вход с нового IP, сброс пароля, создание учётки).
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
`
