package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Имена кук и путь refresh-куки (минимальная поверхность).
const (
	AccessCookieName  = "access_token"
	RefreshCookieName = "refresh_token"
	TOTPPendingCookie = "totp_pending"
	RefreshCookiePath = "/api/auth"
	accessCookiePath  = "/"
	totpCookiePath    = "/api/auth"
)

// Типы токенов в claim "typ".
const (
	TokenTypeAccess  = "access"
	TokenTypeRefresh = "refresh"
	TokenTypeTOTP    = "totp"
)

// TOTPPendingTTL — сколько живёт промежуточный токен между паролем и кодом 2FA.
const TOTPPendingTTL = 5 * time.Minute

// ErrInvalidToken возвращается для неподходящего или просроченного токена.
var ErrInvalidToken = errors.New("invalid token")

// Claims — полезная нагрузка JWT панели.
type Claims struct {
	Username  string `json:"username"`
	Role      string `json:"role"`
	TokenType string `json:"typ"`
	FamilyID  string `json:"fam,omitempty"`
	jwt.RegisteredClaims
}

// UserID возвращает subject как число.
func (c *Claims) UserID() (int64, error) {
	return strconv.ParseInt(c.Subject, 10, 64)
}

// Manager выпускает и проверяет токены, а также управляет куками.
type Manager struct {
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
	secure     bool
}

// NewManager создаёт менеджер токенов.
func NewManager(secret string, accessTTL, refreshTTL time.Duration, secure bool) *Manager {
	return &Manager{
		secret:     []byte(secret),
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
		secure:     secure,
	}
}

// AccessTTL возвращает время жизни access-токена.
func (m *Manager) AccessTTL() time.Duration { return m.accessTTL }

// RefreshTTL возвращает время жизни refresh-токена.
func (m *Manager) RefreshTTL() time.Duration { return m.refreshTTL }

// IssueAccess выпускает access-токен, привязанный к цепочке сессии familyID
// (нужно, чтобы отличать текущую сессию в списке активных).
func (m *Manager) IssueAccess(userID int64, username, role, familyID string) (string, error) {
	return m.sign(Claims{
		Username:         username,
		Role:             role,
		TokenType:        TokenTypeAccess,
		FamilyID:         familyID,
		RegisteredClaims: m.registered(userID, m.accessTTL),
	})
}

// IssueTOTPPending выпускает короткоживущий токен между паролем и кодом 2FA.
func (m *Manager) IssueTOTPPending(userID int64, username string) (string, error) {
	return m.sign(Claims{
		Username:         username,
		TokenType:        TokenTypeTOTP,
		RegisteredClaims: m.registered(userID, TOTPPendingTTL),
	})
}

// IssueRefresh выпускает refresh-токен, привязанный к цепочке ротации familyID.
func (m *Manager) IssueRefresh(userID int64, username, role, familyID string) (string, error) {
	return m.sign(Claims{
		Username:         username,
		Role:             role,
		TokenType:        TokenTypeRefresh,
		FamilyID:         familyID,
		RegisteredClaims: m.registered(userID, m.refreshTTL),
	})
}

func (m *Manager) registered(userID int64, ttl time.Duration) jwt.RegisteredClaims {
	t := time.Now()
	return jwt.RegisteredClaims{
		ID:        newTokenID(),
		Subject:   strconv.FormatInt(userID, 10),
		IssuedAt:  jwt.NewNumericDate(t),
		NotBefore: jwt.NewNumericDate(t.Add(-30 * time.Second)),
		ExpiresAt: jwt.NewNumericDate(t.Add(ttl)),
		Issuer:    "pdns-panel",
	}
}

// newTokenID возвращает уникальный jti, чтобы два токена, выпущенные в одну
// секунду, не совпали (иначе нарушится UNIQUE(token_hash)).
func newTokenID() string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(buf)
}

func (m *Manager) sign(c Claims) (string, error) {
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, c)
	signed, err := tok.SignedString(m.secret)
	if err != nil {
		return "", fmt.Errorf("auth: sign token: %w", err)
	}
	return signed, nil
}

// Parse проверяет подпись и срок действия токена.
func (m *Manager) Parse(tokenString string) (*Claims, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("auth: unexpected signing method %v", t.Header["alg"])
		}
		return m.secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithIssuer("pdns-panel"))
	if err != nil || !token.Valid {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

// ParseTyped проверяет токен и его тип.
func (m *Manager) ParseTyped(tokenString, want string) (*Claims, error) {
	claims, err := m.Parse(tokenString)
	if err != nil {
		return nil, err
	}
	if claims.TokenType != want {
		return nil, ErrInvalidToken
	}
	if _, err := claims.UserID(); err != nil {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

// SetAuthCookies устанавливает обе куки аутентификации.
func (m *Manager) SetAuthCookies(w http.ResponseWriter, accessToken, refreshToken string) {
	m.SetAccessCookie(w, accessToken)
	m.SetRefreshCookie(w, refreshToken)
}

// SetAccessCookie устанавливает access-куку.
func (m *Manager) SetAccessCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, m.cookie(AccessCookieName, token, accessCookiePath, m.accessTTL))
}

// SetRefreshCookie устанавливает refresh-куку с путём /api/auth.
func (m *Manager) SetRefreshCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, m.cookie(RefreshCookieName, token, RefreshCookiePath, m.refreshTTL))
}

// SetTOTPPendingCookie устанавливает промежуточную куку ожидания кода 2FA.
func (m *Manager) SetTOTPPendingCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, m.cookie(TOTPPendingCookie, token, totpCookiePath, TOTPPendingTTL))
}

// TOTPPendingFromRequest читает промежуточную куку 2FA.
func TOTPPendingFromRequest(r *http.Request) (string, bool) {
	return readCookie(r, TOTPPendingCookie)
}

// ClearAuthCookies удаляет все куки аутентификации.
func (m *Manager) ClearAuthCookies(w http.ResponseWriter) {
	for _, c := range []struct {
		name string
		path string
	}{
		{AccessCookieName, accessCookiePath},
		{RefreshCookieName, RefreshCookiePath},
		{TOTPPendingCookie, totpCookiePath},
	} {
		http.SetCookie(w, &http.Cookie{
			Name:     c.name,
			Value:    "",
			Path:     c.path,
			MaxAge:   -1,
			Expires:  time.Unix(0, 0).UTC(),
			HttpOnly: true,
			Secure:   m.secure,
			SameSite: http.SameSiteStrictMode,
		})
	}
}

func (m *Manager) cookie(name, value, path string, ttl time.Duration) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     path,
		MaxAge:   int(ttl.Seconds()),
		Expires:  time.Now().Add(ttl),
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: http.SameSiteStrictMode,
	}
}

// AccessCookie читает access-куку запроса.
func AccessCookie(r *http.Request) (string, bool) {
	return readCookie(r, AccessCookieName)
}

// RefreshCookie читает refresh-куку запроса.
func RefreshCookie(r *http.Request) (string, bool) {
	return readCookie(r, RefreshCookieName)
}

func readCookie(r *http.Request, name string) (string, bool) {
	c, err := r.Cookie(name)
	if err != nil || c.Value == "" {
		return "", false
	}
	return c.Value, true
}

// HashToken возвращает hex(sha256(token)) — то, что хранится в БД.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
