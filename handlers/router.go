package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"pdns-panel/auth"
	"pdns-panel/authz"
)

// maxAPIBody — максимальный размер тела обычного запроса API (1 МиБ).
const maxAPIBody = 1 << 20

// Router собирает маршруты панели.
func (s *Server) Router() *chi.Mux {
	r := chi.NewRouter()
	r.Use(auth.RequestID)
	r.Use(auth.Recoverer(s.log))
	r.Use(auth.Logger(s.log))
	r.Use(auth.SecurityHeaders)

	r.Use(MetricsMiddleware(s.metrics))

	// Экспорт метрик Prometheus (включается в конфиге).
	if s.cfg.Metrics.Enabled {
		path := s.cfg.Metrics.Path
		if path == "" {
			path = "/metrics"
		}
		r.Get(path, s.HandleMetrics)
	} else {
		r.Get("/metrics", func(w http.ResponseWriter, r *http.Request) {
			writeErr(w, http.StatusNotFound, "метрики выключены (metrics.enabled=false)", nil)
		})
	}

	// Публичный протокол DynDNS 2: аутентификация токеном в Basic auth,
	// CSRF-защита не нужна (куки не используются).
	r.With(auth.MaxBody(8<<10)).Get("/nic/update", s.HandleDynDNSUpdate)
	r.With(auth.MaxBody(8<<10)).Post("/nic/update", s.HandleDynDNSUpdate)

	r.Route("/api", func(api chi.Router) {
		api.Use(auth.OriginGuard)

		// Обычные запросы: тело до 1 МиБ.
		api.Group(func(std chi.Router) {
			std.Use(auth.MaxBody(maxAPIBody))

			std.Get("/health", s.HandleHealth)

			std.Route("/auth", func(ar chi.Router) {
				ar.Post("/login", s.HandleLogin)
				ar.Post("/refresh", s.HandleRefresh)
				ar.Post("/logout", s.HandleLogout)
				// Второй шаг входа выполняется до выдачи сессии.
				ar.Post("/totp", s.HandleLoginTOTP)
				ar.Group(func(protected chi.Router) {
					protected.Use(auth.RequireAuth(s.db, s.jwt))
					protected.Get("/me", s.HandleMe)
					protected.Put("/me", s.HandleUpdateProfile)
					protected.Post("/change-password", s.HandleChangePassword)

					// Профиль: 2FA и активные сессии.
					protected.Get("/totp", s.HandleTOTPStatus)
					protected.Post("/totp/setup", s.HandleTOTPSetup)
					protected.Post("/totp/confirm", s.HandleTOTPConfirm)
					protected.Delete("/totp", s.HandleTOTPDisable)
					protected.Get("/sessions", s.HandleListSessions)
					protected.Post("/sessions/revoke-others", s.HandleRevokeOtherSessions)
					protected.Delete("/sessions/{familyID}", s.HandleRevokeSession)
				})
			})

			std.Group(func(pr chi.Router) {
				pr.Use(auth.RequireAuth(s.db, s.jwt))

				pr.Get("/capabilities", s.HandleCapabilities)
				pr.Get("/health/pdns", s.HandlePDNSHealth)
				pr.Get("/openapi.json", s.HandleOpenAPI)

				// Мониторинг PowerDNS.
				pr.Get("/server", s.HandleServerInfo)
				pr.Get("/server/statistics", s.HandleServerStatistics)
				pr.Get("/server/config", s.HandleServerConfig)
				pr.Post("/server/cache/flush", s.HandleCacheFlush)

				// Глобальный поиск и утилиты.
				pr.Get("/search", s.HandleSearch)
				pr.Get("/tools/reverse", s.HandleToolsReverse)
				pr.Get("/tools/prefix", s.HandleToolsPrefix)
				pr.Get("/tools/reverse-zone", s.HandleToolsReverseZone)

				// Токены автоматизации и DynDNS.
				pr.Get("/tokens", s.HandleListAPITokens)
				pr.Post("/tokens", s.HandleCreateAPIToken)
				pr.Delete("/tokens/{id}", s.HandleDeleteAPIToken)
				pr.Get("/dyndns/tokens", s.HandleListDynDNSTokens)
				pr.Post("/dyndns/tokens", s.HandleCreateDynDNSToken)
				pr.Delete("/dyndns/tokens/{id}", s.HandleDeleteDynDNSToken)

				// Зоны: список и создание доступны всем, остальное — по правам.
				pr.Get("/zones", s.HandleListZones)
				pr.Post("/zones", s.HandleCreateZone)
				pr.Post("/zones/bulk", s.HandleBulkCreateZones)

				pr.With(auth.RequireZoneAccess(authz.Read)).Get("/zones/{zoneID}", s.HandleGetZone)
				pr.With(auth.RequireZoneAccess(authz.Write)).Put("/zones/{zoneID}", s.HandleUpdateZone)
				pr.With(auth.RequireZoneAccess(authz.Write)).Delete("/zones/{zoneID}", s.HandleDeleteZone)

				// Операции с зоной.
				pr.With(auth.RequireZoneAccess(authz.Write)).Post("/zones/{zoneID}/notify", s.HandleZoneNotify)
				pr.With(auth.RequireZoneAccess(authz.Write)).Post("/zones/{zoneID}/axfr-retrieve", s.HandleZoneRetrieveAXFR)
				pr.With(auth.RequireZoneAccess(authz.Write)).Post("/zones/{zoneID}/rectify", s.HandleZoneRectify)
				pr.With(auth.RequireZoneAccess(authz.Read)).Get("/zones/{zoneID}/export", s.HandleZoneExport)
				pr.With(auth.RequireZoneAccess(authz.Write)).Post("/zones/{zoneID}/apply-template", s.HandleApplyTemplate)

				// Метаданные зоны.
				pr.With(auth.RequireZoneAccess(authz.Read)).Get("/zones/{zoneID}/metadata", s.HandleZoneMetadata)
				pr.With(auth.RequireZoneAccess(authz.Read)).Get("/zones/{zoneID}/metadata/kinds", s.HandleZoneMetadataKinds)
				pr.With(auth.RequireZoneAccess(authz.Write)).Put("/zones/{zoneID}/metadata/{kind}", s.HandleSetZoneMetadata)
				pr.With(auth.RequireZoneAccess(authz.Write)).Delete("/zones/{zoneID}/metadata/{kind}", s.HandleDeleteZoneMetadata)

				// DNSSEC.
				pr.With(auth.RequireZoneAccess(authz.Read)).Get("/zones/{zoneID}/dnssec", s.HandleZoneDnssec)
				pr.With(auth.RequireZoneAccess(authz.Write)).Post("/zones/{zoneID}/dnssec/keys", s.HandleCreateDnssecKey)
				pr.With(auth.RequireZoneAccess(authz.Write)).Put("/zones/{zoneID}/dnssec/keys/{keyID}", s.HandleUpdateDnssecKey)
				pr.With(auth.RequireZoneAccess(authz.Write)).Delete("/zones/{zoneID}/dnssec/keys/{keyID}", s.HandleDeleteDnssecKey)

				// Записи зоны.
				pr.With(auth.RequireZoneAccess(authz.Write)).Post("/zones/{zoneID}/records", s.HandleAddRecord)
				pr.With(auth.RequireZoneAccess(authz.Write)).Put("/zones/{zoneID}/records", s.HandleUpdateRecord)
				pr.With(auth.RequireZoneAccess(authz.Write)).Delete("/zones/{zoneID}/records", s.HandleDeleteRecord)
				pr.With(auth.RequireZoneAccess(authz.Write)).Post("/zones/{zoneID}/records/bulk", s.HandleBulkRecords)
				pr.With(auth.RequireZoneAccess(authz.Write)).Put("/zones/{zoneID}/comments", s.HandleSetComments)

				// Журнал аудита.
				pr.Get("/audit", s.HandleAuditLog)
				pr.Get("/audit/actions", s.HandleAuditActions)
				pr.With(auth.RequireAdmin).Post("/audit/{id}/rollback", s.HandleAuditRollback)
				pr.With(auth.RequireAdmin).Post("/notifications/test", s.HandleNotificationTest)

				// Администрирование: только роль admin.
				pr.Route("/users", func(ur chi.Router) {
					ur.Use(auth.RequireAdmin)
					ur.Get("/", s.HandleListUsers)
					ur.Post("/", s.HandleCreateUser)
					ur.Put("/{userID}", s.HandleUpdateUser)
					ur.Delete("/{userID}", s.HandleDeleteUser)
					ur.Get("/{userID}/permissions", s.HandleGetUserPermissions)
					ur.Put("/{userID}/permissions", s.HandleSetUserPermissions)
				})
				pr.Route("/groups", func(gr chi.Router) {
					gr.Use(auth.RequireAdmin)
					gr.Get("/", s.HandleListGroups)
					gr.Post("/", s.HandleCreateGroup)
					gr.Put("/{id}", s.HandleUpdateGroup)
					gr.Delete("/{id}", s.HandleDeleteGroup)
					gr.Put("/{id}/members", s.HandleSetGroupMembers)
					gr.Put("/{id}/permissions", s.HandleSetGroupPermissions)
				})
				pr.Route("/templates", func(tr chi.Router) {
					tr.Use(auth.RequireAdmin)
					tr.Get("/", s.HandleListZoneTemplates)
					tr.Post("/", s.HandleCreateZoneTemplate)
					tr.Get("/{id}", s.HandleGetZoneTemplate)
					tr.Put("/{id}", s.HandleUpdateZoneTemplate)
					tr.Delete("/{id}", s.HandleDeleteZoneTemplate)
					tr.Get("/{id}/preview", s.HandlePreviewZoneTemplate)
				})
				pr.Route("/tsigkeys", func(tk chi.Router) {
					tk.Use(auth.RequireAdmin)
					tk.Get("/", s.HandleListTSIGKeys)
					tk.Post("/", s.HandleCreateTSIGKey)
					tk.Put("/{id}", s.HandleUpdateTSIGKey)
					tk.Delete("/{id}", s.HandleDeleteTSIGKey)
				})
				pr.Route("/supermasters", func(sm chi.Router) {
					sm.Use(auth.RequireAdmin)
					sm.Get("/", s.HandleListSupermasters)
					sm.Post("/", s.HandleCreateSupermaster)
					sm.Delete("/{ip}/{nameserver}", s.HandleDeleteSupermaster)
				})
			})
		})

		// Импорт зоны: увеличенный лимит тела (5 МиБ).
		api.Group(func(big chi.Router) {
			big.Use(auth.MaxBody(maxZoneImportBytes))
			big.Use(auth.RequireAuth(s.db, s.jwt))
			big.Post("/zones/import", s.HandleZoneImport)
		})

		api.NotFound(func(w http.ResponseWriter, r *http.Request) {
			writeErr(w, http.StatusNotFound, "эндпоинт не найден", nil)
		})
		api.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
			writeErr(w, http.StatusMethodNotAllowed, "метод не поддерживается", nil)
		})
	})

	spa := SPAHandler(s.assets)
	r.NotFound(spa.ServeHTTP)
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusMethodNotAllowed, "метод не поддерживается", nil)
	})

	return r
}
