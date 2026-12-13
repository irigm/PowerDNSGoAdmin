package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jmoiron/sqlx"

	"pdns-panel/authz"
	"pdns-panel/database"
)

type ctxKey int

const (
	userCtxKey ctxKey = iota
	requestIDCtxKey
)

// WithUser кладёт пользователя в контекст запроса.
func WithUser(ctx context.Context, u *database.User) context.Context {
	return context.WithValue(ctx, userCtxKey, u)
}

// UserFromContext извлекает пользователя из контекста запроса.
func UserFromContext(ctx context.Context) (*database.User, bool) {
	u, ok := ctx.Value(userCtxKey).(*database.User)
	return u, ok && u != nil
}

// RequestIDFromContext извлекает идентификатор запроса.
func RequestIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(requestIDCtxKey).(string)
	return id
}

// writeJSON отправляет JSON-ответ.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Default().Error("write json response", "error", err)
	}
}

// writeErr отправляет ошибку в едином формате.
func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

// AuthKind — способ аутентификации запроса.
type AuthKind string

// Способы аутентификации.
const (
	KindCookie AuthKind = "cookie"
	KindToken  AuthKind = "token"
)

// AuthInfo описывает, как был аутентифицирован запрос.
type AuthInfo struct {
	Kind      AuthKind
	TokenID   int64
	TokenName string
	Scopes    string
	FamilyID  string
}

type authInfoCtxKey struct{}

// WithAuthInfo кладёт сведения об аутентификации в контекст.
func WithAuthInfo(ctx context.Context, info AuthInfo) context.Context {
	return context.WithValue(ctx, authInfoCtxKey{}, info)
}

// AuthInfoFromContext достаёт сведения об аутентификации.
func AuthInfoFromContext(ctx context.Context) AuthInfo {
	info, _ := ctx.Value(authInfoCtxKey{}).(AuthInfo)
	return info
}

// IsMutating сообщает, что метод изменяет состояние.
func IsMutating(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

// RequireAuth проверяет access-куку (или Bearer-токен) и активность пользователя.
func RequireAuth(db *sqlx.DB, m *Manager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var (
				user *database.User
				info = AuthInfo{Kind: KindCookie}
			)

			if header := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(header), "bearer ") {
				token := strings.TrimSpace(header[len("bearer "):])
				tokenUser, tokenInfo, err := authenticateAPIToken(r.Context(), db, token)
				if err != nil {
					writeErr(w, http.StatusUnauthorized, "недействительный токен")
					return
				}
				user, info = tokenUser, tokenInfo
			} else {
				token, ok := AccessCookie(r)
				if !ok {
					writeErr(w, http.StatusUnauthorized, "требуется аутентификация")
					return
				}
				claims, err := m.ParseTyped(token, TokenTypeAccess)
				if err != nil {
					writeErr(w, http.StatusUnauthorized, "сессия истекла")
					return
				}
				userID, err := claims.UserID()
				if err != nil {
					writeErr(w, http.StatusUnauthorized, "некорректный токен")
					return
				}
				loaded, err := database.GetUserByID(db, userID)
				if errors.Is(err, database.ErrNotFound) || (err == nil && !loaded.IsActive) {
					writeErr(w, http.StatusUnauthorized, "учётная запись недоступна")
					return
				}
				if err != nil {
					writeErr(w, http.StatusInternalServerError, "внутренняя ошибка")
					return
				}
				user = loaded
				info.FamilyID = claims.FamilyID

				// Завершённая сессия должна перестать работать сразу, а не
				// через 15 минут (access-токен сам по себе статeless).
				if claims.FamilyID != "" {
					active, err := database.SessionFamilyActive(db, loaded.ID, claims.FamilyID)
					if err != nil {
						writeErr(w, http.StatusInternalServerError, "внутренняя ошибка")
						return
					}
					if !active {
						writeErr(w, http.StatusUnauthorized, "сессия завершена")
						return
					}
				}
			}

			if info.Kind == KindToken {
				// Токену с областью только read запрещены изменения.
				if IsMutating(r.Method) && !tokenHasScope(info.Scopes, "write") {
					writeErr(w, http.StatusForbidden, "токену не разрешены изменения (нужна область write)")
					return
				}
			}

			// Политика прав на зоны (per-zone ACL).
			policy := buildPolicy(r, db, user)
			ctx := WithAuthInfo(WithUser(r.Context(), user), info)
			ctx = authz.WithContext(ctx, policy)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// authenticateAPIToken проверяет Bearer-токен и возвращает его владельца.
func authenticateAPIToken(ctx context.Context, db *sqlx.DB, token string) (*database.User, AuthInfo, error) {
	if token == "" {
		return nil, AuthInfo{}, ErrInvalidToken
	}
	rec, err := database.GetAPITokenByHash(db, HashToken(token))
	if err != nil {
		return nil, AuthInfo{}, ErrInvalidToken
	}
	if rec.Expired(time.Now()) {
		return nil, AuthInfo{}, ErrInvalidToken
	}
	user, err := database.GetUserByID(db, rec.UserID)
	if err != nil || !user.IsActive {
		return nil, AuthInfo{}, ErrInvalidToken
	}
	if err := database.TouchAPIToken(db, rec.ID); err != nil {
		// Не мешаем запросу из-за служебной отметки.
		_ = err
	}
	return user, AuthInfo{
		Kind:      KindToken,
		TokenID:   rec.ID,
		TokenName: rec.Name,
		Scopes:    rec.Scopes,
	}, nil
}

func tokenHasScope(scopes, want string) bool {
	for _, scope := range strings.Split(scopes, ",") {
		scope = strings.ToLower(strings.TrimSpace(scope))
		if scope == want || scope == "admin" {
			return true
		}
	}
	return false
}

// buildPolicy строит политику доступа к зонам для пользователя.
func buildPolicy(r *http.Request, db *sqlx.DB, user *database.User) *authz.Policy {
	if user.IsAdmin() {
		return authz.New(nil, true)
	}
	perms, err := database.EffectivePermissions(db, user.ID)
	if err != nil {
		// При ошибке БД не выдаём лишних прав.
		return authz.New(nil, false)
	}
	return authz.New(perms, false)
}

// RequireZoneAccess проверяет право на зону из параметра маршрута {zoneID}.
func RequireZoneAccess(perm authz.Permission) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := chi.URLParam(r, "zoneID")
			if decoded, err := url.PathUnescape(raw); err == nil {
				raw = decoded
			}
			policy := authz.FromContext(r.Context())
			if policy == nil || !policy.Can(raw, perm) {
				writeErr(w, http.StatusForbidden, "нет доступа к зоне "+strings.TrimSpace(raw))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireAdmin пропускает только администраторов. Токену нужна область admin.
func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if info := AuthInfoFromContext(r.Context()); info.Kind == KindToken && !tokenHasScope(info.Scopes, "admin") {
			writeErr(w, http.StatusForbidden, "токену не разрешены административные операции (нужна область admin)")
			return
		}
		user, ok := UserFromContext(r.Context())
		if !ok {
			writeErr(w, http.StatusUnauthorized, "требуется аутентификация")
			return
		}
		if !user.IsAdmin() {
			writeErr(w, http.StatusForbidden, "недостаточно прав")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// OriginGuard защищает мутирующие запросы от CSRF: Origin/Referer должен
// совпадать с Host. Запросы без этих заголовков (не браузерные) пропускаются.
func OriginGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		origin := r.Header.Get("Origin")
		if origin == "" {
			origin = r.Header.Get("Referer")
		}
		if origin != "" && !sameHost(origin, r.Host) {
			writeErr(w, http.StatusForbidden, "запрос отклонён: недопустимый источник")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func sameHost(rawURL, host string) bool {
	if rawURL == "null" {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return false
	}
	if strings.EqualFold(u.Host, host) {
		return true
	}
	// Нормализуем порты по умолчанию (http://host:80 vs Host=host).
	if strings.EqualFold(stripDefaultPort(u.Host, u.Scheme), stripDefaultPort(host, u.Scheme)) {
		return true
	}
	return false
}

func stripDefaultPort(host, scheme string) string {
	h, p, err := net.SplitHostPort(host)
	if err != nil {
		return host
	}
	if (scheme == "http" && p == "80") || (scheme == "https" && p == "443") {
		return h
	}
	return host
}

// SecurityHeaders добавляет базовые защитные заголовки.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		h.Set("Content-Security-Policy", strings.Join([]string{
			"default-src 'self'",
			"base-uri 'self'",
			"form-action 'self'",
			"frame-ancestors 'none'",
			"img-src 'self' data:",
			"script-src 'self'",
			"style-src 'self' 'unsafe-inline'",
			"connect-src 'self'",
			"object-src 'none'",
		}, "; "))
		next.ServeHTTP(w, r)
	})
}

// MaxBody ограничивает размер тела запроса.
func MaxBody(limit int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequestID проставляет идентификатор запроса (из заголовка или новый).
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(r.Header.Get("X-Request-Id"))
		if id == "" || len(id) > 64 {
			id = newRequestID()
		}
		w.Header().Set("X-Request-Id", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDCtxKey, id)))
	})
}

func newRequestID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "req-unknown"
	}
	return hex.EncodeToString(buf)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	n, err := s.ResponseWriter.Write(b)
	s.bytes += n
	return n, err
}

// Logger логирует завершённые запросы без чувствительных данных.
func Logger(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w}
			next.ServeHTTP(rec, r)
			if rec.status == 0 {
				rec.status = http.StatusOK
			}
			level := slog.LevelInfo
			if rec.status >= 500 {
				level = slog.LevelError
			} else if rec.status >= 400 {
				level = slog.LevelWarn
			}
			log.Log(r.Context(), level, "http request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", rec.status,
				"bytes", rec.bytes,
				"duration_ms", time.Since(start).Milliseconds(),
				"remote", clientIP(r),
				"request_id", RequestIDFromContext(r.Context()),
			)
		})
	}
}

// Recoverer перехватывает панику и возвращает 500.
func Recoverer(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					if rec == http.ErrAbortHandler {
						panic(rec)
					}
					log.Error("panic recovered", "error", rec, "path", r.URL.Path)
					writeErr(w, http.StatusInternalServerError, "внутренняя ошибка сервера")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// ClientIP возвращает адрес клиента с учётом распространённых прокси-заголовков.
func ClientIP(r *http.Request) string {
	if v := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); v != "" {
		if i := strings.IndexByte(v, ','); i >= 0 {
			v = strings.TrimSpace(v[:i])
		}
		return v
	}
	if v := strings.TrimSpace(r.Header.Get("X-Real-Ip")); v != "" {
		return v
	}
	return clientIP(r)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// DecodeJSON читает JSON-тело с ограничением и понятной ошибкой.
func DecodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

// IsBodyTooLarge сообщает, что тело превысило лимит MaxBytesReader.
func IsBodyTooLarge(err error) bool {
	var mbe *http.MaxBytesError
	return errors.As(err, &mbe)
}
