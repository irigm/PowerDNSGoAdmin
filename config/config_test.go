package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestLoadCreatesConfigWithGeneratedSecret(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")

	// api_key не задан, поэтому загрузка должна упасть...
	_, err := Load(path)
	if err == nil {
		t.Fatal("missing api_key must fail validation")
	}
	if !strings.Contains(err.Error(), "api_key") {
		t.Fatalf("unexpected error: %v", err)
	}

	// ...но файл уже создан и содержит сгенерированный секрет.
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("config file must be written before validation: %v", readErr)
	}
	var raw map[string]any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		t.Fatalf("generated config must be valid yaml: %v", err)
	}
	secret, _ := raw["jwt_secret"].(string)
	if len(secret) < 32 {
		t.Fatalf("jwt_secret must be generated and long enough, got %q", secret)
	}
	if raw["listen"] != DefaultListen {
		t.Fatalf("listen default missing: %v", raw["listen"])
	}
	if raw["database_path"] != DefaultDatabasePath {
		t.Fatalf("database_path default missing: %v", raw["database_path"])
	}
	// В шаблоне должна быть секция администратора с логином/паролем по умолчанию.
	admin, ok := raw["admin"].(map[string]any)
	if !ok {
		t.Fatalf("admin section missing in generated config: %v", raw["admin"])
	}
	if admin["username"] != DefaultAdminUsername || admin["password"] != DefaultAdminPassword {
		t.Fatalf("unexpected default admin: %v", admin)
	}
	if reset, ok := admin["reset_password"].(bool); !ok || reset {
		t.Fatalf("reset_password must default to false: %v", admin["reset_password"])
	}
	if !strings.Contains(string(data), "reset_password: false") {
		t.Fatal("generated config must include reset_password")
	}
	if !strings.Contains(string(data), "# Учётная запись администратора") {
		t.Fatal("generated config must keep explanatory comments")
	}

	// Заполняем api_key и грузим снова — секрет должен сохраниться.
	raw["powerdns"] = map[string]any{
		"api_url": "http://127.0.0.1:8081", "api_key": "secret-key", "server_id": "localhost",
	}
	blob, _ := yaml.Marshal(raw)
	writeFile(t, path, string(blob))

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.JWTSecret != secret {
		t.Fatal("existing jwt_secret must be reused, not regenerated")
	}
	if cfg.PowerDNS.APIKey != "secret-key" {
		t.Fatalf("api key not loaded: %q", cfg.PowerDNS.APIKey)
	}
	if cfg.Admin.Username != DefaultAdminUsername || cfg.Admin.Password != DefaultAdminPassword {
		t.Fatalf("unexpected admin defaults: %+v", cfg.Admin)
	}
	if cfg.AccessTTL() != 15*time.Minute || cfg.RefreshTTL() != 7*24*time.Hour {
		t.Fatalf("unexpected ttls: %v %v", cfg.AccessTTL(), cfg.RefreshTTL())
	}
	if timeout := cfg.PDNSTimeout(); timeout != 10*time.Second {
		t.Fatalf("unexpected pdns timeout: %v", timeout)
	}
}

func TestLoadAppliesDefaultsToSparseFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	writeFile(t, path, `{"powerdns":{"api_key":"k"},"jwt_secret":"0123456789abcdef0123456789abcdef"}`)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Listen != DefaultListen || cfg.DatabasePath != DefaultDatabasePath {
		t.Fatalf("defaults not applied: %+v", cfg)
	}
	if cfg.PowerDNS.APIURL != DefaultPDNSAPIURL || cfg.PowerDNS.ServerID != DefaultPDNSServerID {
		t.Fatalf("powerdns defaults not applied: %+v", cfg.PowerDNS)
	}
	if cfg.Defaults.RecordTTL != DefaultRecordTTL || len(cfg.Defaults.Nameservers) != 2 {
		t.Fatalf("record defaults not applied: %+v", cfg.Defaults)
	}
	if cfg.CookieSecure {
		t.Fatal("cookie_secure must default to false")
	}
	if cfg.Admin.ResetPassword {
		t.Fatal("admin.reset_password must default to false")
	}
}

func TestEnvOverrides(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	writeFile(t, path, `{"powerdns":{"api_key":"file-key"},"jwt_secret":"0123456789abcdef0123456789abcdef"}`)

	t.Setenv("PANEL_LISTEN", "127.0.0.1:9999")
	t.Setenv("PANEL_DB_PATH", "custom.db")
	t.Setenv("PANEL_PDNS_API_URL", "http://pdns.local:8081/")
	t.Setenv("PANEL_PDNS_API_KEY", "env-key")
	t.Setenv("PANEL_JWT_SECRET", "env-secret-value-0123456789")
	t.Setenv("PANEL_COOKIE_SECURE", "true")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Listen != "127.0.0.1:9999" || cfg.DatabasePath != "custom.db" {
		t.Fatalf("listen/db not overridden: %+v", cfg)
	}
	if cfg.PowerDNS.APIURL != "http://pdns.local:8081" {
		t.Fatalf("trailing slash must be trimmed, got %q", cfg.PowerDNS.APIURL)
	}
	if cfg.PowerDNS.APIKey != "env-key" {
		t.Fatalf("api key not overridden: %q", cfg.PowerDNS.APIKey)
	}
	if cfg.JWTSecret != "env-secret-value-0123456789" {
		t.Fatalf("jwt secret not overridden: %q", cfg.JWTSecret)
	}
	if !cfg.CookieSecureEnabled() {
		t.Fatal("cookie_secure not overridden")
	}

	// Секрет из окружения не должен записываться в файл.
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "env-secret-value-0123456789") {
		t.Fatal("env secret must not be persisted to the config file")
	}
}

func TestEnvOverridesInvalidBool(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	writeFile(t, path, `{"powerdns":{"api_key":"k"},"jwt_secret":"0123456789abcdef0123456789abcdef"}`)
	t.Setenv("PANEL_COOKIE_SECURE", "not-a-bool")
	if _, err := Load(path); err == nil {
		t.Fatal("invalid PANEL_COOKIE_SECURE must fail")
	}
}

func TestValidation(t *testing.T) {
	base := func() *Config {
		cfg := defaultConfig()
		cfg.JWTSecret = "0123456789abcdef0123456789abcdef"
		cfg.PowerDNS.APIKey = "key"
		return cfg
	}

	if err := base().Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}

	noKey := base()
	noKey.PowerDNS.APIKey = ""
	if err := noKey.Validate(); err == nil {
		t.Fatal("empty api key must be rejected")
	}

	badURL := base()
	badURL.PowerDNS.APIURL = "ftp://pdns"
	if err := badURL.Validate(); err == nil {
		t.Fatal("non-http url must be rejected")
	}

	badTTL := base()
	badTTL.AccessTTLMinutes = 60 * 24 * 30
	if err := badTTL.Validate(); err == nil {
		t.Fatal("refresh ttl must exceed access ttl")
	}

	shortSecret := base()
	shortSecret.JWTSecret = "tooshort"
	if err := shortSecret.Validate(); err == nil {
		t.Fatal("short jwt secret must be rejected")
	}
}

func TestLoadRejectsBrokenJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	writeFile(t, path, `{not json`)
	if _, err := Load(path); err == nil {
		t.Fatal("broken json must fail")
	}
}

func TestLoadAcceptsUTF8BOM(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	writeFile(t, path, "\ufeff"+`{"powerdns":{"api_key":"k"},"jwt_secret":"0123456789abcdef0123456789abcdef"}`)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("BOM must be tolerated: %v", err)
	}
	if cfg.PowerDNS.APIKey != "k" {
		t.Fatalf("unexpected api key %q", cfg.PowerDNS.APIKey)
	}
}

func TestYAMLConfigFileIsLoaded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	writeFile(t, path, `# Панель
listen: "127.0.0.1:3999"
database_path: "/tmp/panel.db"
powerdns:
  api_url: "http://pdns.local:8081"
  api_key: "yaml-key"
  server_id: "pdns-1"
  timeout_seconds: 7
admin:
  username: "root-admin"
  password: "super-secret-1"
  reset_password: true
defaults:
  nameservers: ["ns1.example.net.", "ns2.example.net."]
  record_ttl: 900
metrics:
  enabled: true
  token: "metrics-token"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load yaml: %v", err)
	}
	if cfg.Listen != "127.0.0.1:3999" || cfg.DatabasePath != "/tmp/panel.db" {
		t.Fatalf("unexpected basics: %+v", cfg)
	}
	if cfg.PowerDNS.APIURL != "http://pdns.local:8081" || cfg.PowerDNS.APIKey != "yaml-key" ||
		cfg.PowerDNS.ServerID != "pdns-1" || cfg.PowerDNS.TimeoutSeconds != 7 {
		t.Fatalf("unexpected powerdns block: %+v", cfg.PowerDNS)
	}
	if cfg.Admin.Username != "root-admin" || cfg.Admin.Password != "super-secret-1" {
		t.Fatalf("admin block not loaded: %+v", cfg.Admin)
	}
	if !cfg.Admin.ResetPassword {
		t.Fatal("admin.reset_password not loaded")
	}
	if cfg.Defaults.RecordTTL != 900 {
		t.Fatalf("defaults not loaded: %+v", cfg.Defaults)
	}
	if !cfg.Metrics.Enabled || cfg.Metrics.Token != "metrics-token" {
		t.Fatalf("metrics not loaded: %+v", cfg.Metrics)
	}
}

func TestJSONConfigStillAccepted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	writeFile(t, path, `{
  "listen": ":3001",
  "powerdns": {"api_url": "http://127.0.0.1:8081", "api_key": "json-key"},
  "admin": {"username": "json-admin", "password": "json-password-1"}
}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load json: %v", err)
	}
	if cfg.PowerDNS.APIKey != "json-key" || cfg.Admin.Username != "json-admin" {
		t.Fatalf("json config not parsed: %+v", cfg)
	}
}

func TestAdminEnvOverridesConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	writeFile(t, path, `powerdns:
  api_key: "k"
admin:
  username: "from-file"
  password: "from-file-password"
`)
	t.Setenv("PANEL_ADMIN_USERNAME", "from-env")
	t.Setenv("PANEL_ADMIN_PASSWORD", "from-env-password")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Admin.Username != "from-env" || cfg.Admin.Password != "from-env-password" {
		t.Fatalf("env must override config: %+v", cfg.Admin)
	}
}

func TestAdminResetPasswordHasNoEnvOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	writeFile(t, path, `powerdns:
  api_key: "k"
admin:
  username: "admin"
  password: "admin_password"
`)
	t.Setenv("PANEL_ADMIN_RESET_PASSWORD", "true")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Admin.ResetPassword {
		t.Fatal("admin.reset_password must be file-only and ignore PANEL_ADMIN_RESET_PASSWORD")
	}
}

func TestShortAdminPasswordRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	writeFile(t, path, `powerdns:
  api_key: "k"
admin:
  username: "admin"
  password: "short"
`)
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "admin.password") {
		t.Fatalf("short admin password must be rejected, got %v", err)
	}
}

func TestSecretPatchKeepsComments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	writeFile(t, path, `# Моя панель
listen: ":3001"
# Ключ PowerDNS ниже
powerdns:
  api_url: "http://127.0.0.1:8081"
  api_key: "k"
jwt_secret: ""
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.JWTSecret == "" {
		t.Fatal("secret must be generated")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(data), "# Моя панель") || !strings.Contains(string(data), "# Ключ PowerDNS ниже") {
		t.Fatalf("comments must survive the secret patch:\n%s", data)
	}
	var reread Config
	if err := yaml.Unmarshal(data, &reread); err != nil {
		t.Fatalf("patched file must stay valid yaml: %v", err)
	}
	if reread.JWTSecret != cfg.JWTSecret {
		t.Fatal("patched secret must match the loaded one")
	}
}
