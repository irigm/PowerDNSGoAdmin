package handlers

import (
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"

	"pdns-panel/auth"
	"pdns-panel/authz"
	"pdns-panel/config"
	"pdns-panel/database"
	"pdns-panel/metrics"
	"pdns-panel/notify"
	"pdns-panel/pdns"
)

// Server держит зависимости всех HTTP-хендлеров.
type Server struct {
	db      *sqlx.DB
	cfg     *config.Config
	jwt     *auth.Manager
	pdns    *pdns.Client
	log     *slog.Logger
	version string
	// buildDate — дата и время сборки бинарника (RFC3339), задаётся ldflags.
	buildDate string
	assets    fs.FS
	// secrets шифрует чувствительные значения (TOTP-секреты).
	secrets *auth.SecretBox
	// loginLimiter защищает вход от перебора.
	loginLimiter *auth.Limiter
	// mailer отправляет уведомления (no-op, если SMTP выключен).
	mailer *notify.Mailer
	// metrics — реестр метрик Prometheus.
	metrics *metrics.Registry

	capsMu     sync.RWMutex
	caps       pdns.Capabilities
	capsLoaded bool
}

// NewServer создаёт хранилище зависимостей хендлеров.
func NewServer(db *sqlx.DB, cfg *config.Config, jwtMgr *auth.Manager, pdnsClient *pdns.Client,
	log *slog.Logger, version, buildDate string, assets fs.FS) *Server {

	secretBox, err := auth.NewSecretBox(cfg.JWTSecret)
	if err != nil {
		// JWTSecret уже проверен конфигом, поэтому здесь ошибка означает
		// проблему с криптографией окружения — не маскируем её.
		panic("handlers: secret box: " + err.Error())
	}

	srv := &Server{
		db:           db,
		cfg:          cfg,
		jwt:          jwtMgr,
		pdns:         pdnsClient,
		log:          log,
		version:      version,
		buildDate:    buildDate,
		assets:       assets,
		secrets:      secretBox,
		loginLimiter: auth.NewLimiter(10, 5*time.Minute),
		mailer:       notify.NewMailer(cfg.SMTP, log),
		metrics:      metricsRegistry(version),
	}

	// Метрики запросов к PowerDNS.
	pdnsClient.SetObserver(func(operation string, status int, d time.Duration) {
		result := "ok"
		switch {
		case status == 0:
			result = "network_error"
		case status >= 400:
			result = strconv.Itoa(status)
		}
		srv.metrics.Inc("pdns_panel_pdns_requests_total", map[string]string{
			"operation": operation, "result": result,
		})
		srv.metrics.Add("pdns_panel_pdns_request_duration_seconds_total", d.Seconds(),
			map[string]string{"operation": operation})
	})
	return srv
}

// Close освобождает ресурсы (очередь писем).
func (s *Server) Close() {
	if s.mailer != nil {
		s.mailer.Close()
	}
}

// currentUser возвращает пользователя, положенного RequireAuth.
func currentUser(r *http.Request) *database.User {
	u, _ := auth.UserFromContext(r.Context())
	return u
}

// Уровни доступа к зоне (короткие псевдонимы для читаемости вызовов).
const (
	readAccess  = authz.Read
	writeAccess = authz.Write
)

// policyFromRequest возвращает политику доступа текущего запроса.
func policyFromRequest(r *http.Request) *authz.Policy {
	return authz.FromContext(r.Context())
}

// requireZoneAccess проверяет право на зону и отвечает 403 при отказе.
func (s *Server) requireZoneAccess(w http.ResponseWriter, r *http.Request, zone string, perm authz.Permission) bool {
	policy := authz.FromContext(r.Context())
	if policy != nil && policy.Can(zone, perm) {
		return true
	}
	writeErr(w, http.StatusForbidden, "нет доступа к зоне "+zone, nil)
	return false
}

// auditInput описывает запись журнала аудита.
type auditInput struct {
	Action     string
	Status     string
	UserID     *int64
	Username   string
	Zone       *string
	RecordName *string
	RecordType *string
	OldValue   any
	NewValue   any
	Details    string
}

// audit сохраняет запись в журнале аудита, подставляя контекст запроса.
// Ошибки записи аудита не влияют на ответ пользователю.
func (s *Server) audit(r *http.Request, in auditInput) {
	entry := database.AuditEntry{
		Username:   in.Username,
		UserID:     in.UserID,
		Action:     in.Action,
		Zone:       in.Zone,
		RecordName: in.RecordName,
		RecordType: in.RecordType,
		OldValue:   jsonValue(in.OldValue),
		NewValue:   jsonValue(in.NewValue),
		Status:     in.Status,
		Details:    strPtr(in.Details),
	}
	if entry.Status == "" {
		entry.Status = database.StatusSuccess
	}
	if u := currentUser(r); u != nil {
		id := u.ID
		entry.UserID = &id
		if entry.Username == "" {
			entry.Username = u.Username
		}
	}
	if entry.Username == "" {
		entry.Username = "-"
	}
	entry.IP = strPtr(auth.ClientIP(r))
	entry.UserAgent = strPtr(r.UserAgent())

	if err := database.AppendAudit(s.db, entry); err != nil {
		s.log.Error("append audit entry", "error", err.Error(), "action", in.Action)
		return
	}
	if s.metrics != nil {
		s.metrics.Inc("pdns_panel_audit_entries_total", map[string]string{"status": entry.Status})
		// Метрики входа считаем по журналу: каждая попытка уже пишет аудит.
		switch in.Action {
		case database.ActionLogin:
			s.metrics.Inc("pdns_panel_auth_logins_total", map[string]string{"result": "success"})
		case database.ActionLoginFailed:
			s.metrics.Inc("pdns_panel_auth_logins_total", map[string]string{"result": "failure"})
		case database.ActionTOTPFailed:
			s.metrics.Inc("pdns_panel_auth_logins_total", map[string]string{"result": "totp_failure"})
		}
	}
}

// jsonValue сериализует значение для колонок old_value/new_value.
func jsonValue(v any) *string {
	if v == nil {
		return nil
	}
	if s, ok := v.(string); ok {
		if s == "" {
			return nil
		}
		return &s
	}
	blob, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	s := string(blob)
	return &s
}

// strPtr возвращает указатель на строку или nil для пустой строки.
func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
