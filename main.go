// Command pdns-panel — панель управления PowerDNS Authoritative.
//
// Один бинарник раздаёт встроенный SPA и собственный REST API, выступая
// прокси-слоем к HTTP API PowerDNS (X-API-Key не покидает бэкенд).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jmoiron/sqlx"

	"pdns-panel/auth"
	"pdns-panel/config"
	"pdns-panel/database"
	"pdns-panel/handlers"
	"pdns-panel/pdns"
)

// Version и BuildDate переопределяются при сборке:
// -ldflags "-X main.Version=... -X main.BuildDate=..."
var (
	Version   = "1.0.0"
	BuildDate = "unknown"
)

func main() {
	configPath := flag.String("config", "config.yaml", "путь к файлу конфигурации (YAML или JSON)")
	showVersion := flag.Bool("version", false, "показать версию и выйти")
	flag.Parse()

	if *showVersion {
		fmt.Printf("pdns-panel %s (built %s)\n", Version, BuildDate)
		return
	}

	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)

	if err := run(*configPath, log); err != nil {
		log.Error("startup failed", "error", err.Error())
		os.Exit(1)
	}
}

func run(configPath string, log *slog.Logger) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	if cfg.Created {
		log.Warn("configuration file written", "path", cfg.Path)
	}

	db, err := database.Open(cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	if err := database.Migrate(db, log); err != nil {
		return err
	}

	if err := bootstrapAdmin(db, cfg, log); err != nil {
		return err
	}

	jwtMgr := auth.NewManager(cfg.JWTSecret, cfg.AccessTTL(), cfg.RefreshTTL(), cfg.CookieSecureEnabled())
	pdnsClient := pdns.New(cfg.PowerDNS.APIURL, cfg.PowerDNS.APIKey, cfg.PowerDNS.ServerID, cfg.PDNSTimeout())

	// Проба возможностей PowerDNS: определяет, какие разделы панели доступны.
	// Недоступность сервера не блокирует запуск.
	probeCtx, probeCancel := context.WithTimeout(context.Background(), 10*time.Second)
	caps, probeErr := pdnsClient.Probe(probeCtx)
	probeCancel()
	if probeErr != nil {
		log.Warn("powerdns is not reachable yet, the UI will show a warning", "error", probeErr.Error())
	} else {
		log.Info("powerdns connected",
			"version", caps.Version,
			"daemon_type", caps.DaemonType,
			"dnssec", caps.DNSSEC, "tsig", caps.TSIG,
			"supermasters", caps.Supermasters, "metadata", caps.Metadata,
			"statistics", caps.Statistics, "search", caps.Search)
	}

	server := handlers.NewServer(db, cfg, jwtMgr, pdnsClient, log, Version, BuildDate, frontendFS())
	defer server.Close()
	if probeErr == nil {
		server.SetCapabilities(caps)
	}

	httpServer := &http.Server{
		Addr:              cfg.Listen,
		Handler:           server.Router(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelError),
	}

	stopPurge := startTokenPurge(db, log)
	defer stopPurge()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Info("panel listening",
			"addr", cfg.Listen,
			"version", Version,
			"build_date", BuildDate,
			"powerdns", cfg.PowerDNS.APIURL,
			"database", cfg.DatabasePath)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
		log.Info("shutdown requested")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	log.Info("stopped")
	return nil
}

// bootstrapAdmin создаёт администратора на пустой БД или выполняет аварийное
// восстановление, если в конфиге включён admin.reset_password.
func bootstrapAdmin(db *sqlx.DB, cfg *config.Config, log *slog.Logger) error {
	username := strings.TrimSpace(cfg.Admin.Username)
	if username == "" {
		username = config.DefaultAdminUsername
	}
	password := cfg.Admin.Password
	if password == "" {
		password = config.DefaultAdminPassword
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("bootstrap admin: %w", err)
	}

	if cfg.Admin.ResetPassword {
		user, created, err := database.RecoverAdmin(db, username, hash)
		if err != nil {
			return fmt.Errorf("bootstrap admin: recover: %w", err)
		}
		auditAdminRecovery(db, user, created, log)
		if created {
			log.Warn("administrator created by admin.reset_password; password change is required on first login",
				"username", user.Username)
		} else {
			log.Warn("administrator password reset by admin.reset_password; password change is required on next login",
				"username", user.Username)
		}
		log.Warn("admin.reset_password is enabled: the reset repeats on every restart; set it to false after recovery")
		if password == config.DefaultAdminPassword {
			log.Warn("the default administrator password is configured; change it after login")
		}
		return nil
	}

	created, err := database.SeedAdmin(db, username, password, hash, log)
	if err != nil {
		return fmt.Errorf("bootstrap admin: %w", err)
	}
	if created {
		log.Warn("default administrator created, change the password on first login", "username", username)
	}
	return nil
}

// auditAdminRecovery фиксирует аварийное создание или сброс администратора.
// Пароль и хэш в журнал не попадают.
func auditAdminRecovery(db *sqlx.DB, user *database.User, created bool, log *slog.Logger) {
	action := database.ActionUserResetPassword
	details := "пароль пользователя " + user.Username +
		" сброшен из конфига (admin.reset_password); сессии завершены, 2FA отключена, роль admin"
	if created {
		action = database.ActionUserCreate
		details = "администратор " + user.Username + " создан из конфига (admin.reset_password)"
	}
	if err := database.AppendAudit(db, database.AuditEntry{
		Username: "system:config",
		Action:   action,
		Details:  &details,
	}); err != nil {
		log.Warn("append admin recovery audit", "error", err.Error())
	}
}

// startTokenPurge периодически удаляет истёкшие refresh-токены.
func startTokenPurge(db *sqlx.DB, log *slog.Logger) func() {
	done := make(chan struct{})
	purge := func() {
		n, err := database.PurgeExpiredRefreshTokens(db, time.Now().Add(-24*time.Hour))
		if err != nil {
			log.Warn("purge refresh tokens", "error", err.Error())
			return
		}
		if n > 0 {
			log.Info("purged refresh tokens", "count", n)
		}
	}
	go func() {
		purge()
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				purge()
			case <-done:
				return
			}
		}
	}()
	return func() { close(done) }
}
