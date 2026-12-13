package database

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

// RefreshToken — строка хранилища refresh-токенов. Сам JWT не хранится,
// только sha256-хэш.
type RefreshToken struct {
	ID        int64   `db:"id"`
	UserID    int64   `db:"user_id"`
	TokenHash string  `db:"token_hash"`
	FamilyID  string  `db:"family_id"`
	ExpiresAt string  `db:"expires_at"`
	RevokedAt *string `db:"revoked_at"`
	CreatedAt string  `db:"created_at"`
	IP        *string `db:"ip"`
	UserAgent *string `db:"user_agent"`
}

// Expired сообщает, истёк ли токен на момент when.
func (t *RefreshToken) Expired(when time.Time) bool {
	exp, err := time.Parse(time.RFC3339, t.ExpiresAt)
	if err != nil {
		return true
	}
	return when.After(exp)
}

// Revoked сообщает, был ли токен отозван.
func (t *RefreshToken) Revoked() bool { return t.RevokedAt != nil && *t.RevokedAt != "" }

// StoreRefreshToken сохраняет новую запись refresh-токена.
func StoreRefreshToken(db *sqlx.DB, userID int64, tokenHash, familyID string, expiresAt time.Time, ip, userAgent string) error {
	_, err := db.Exec(`INSERT INTO refresh_tokens
		(user_id, token_hash, family_id, expires_at, created_at, ip, user_agent)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		userID, tokenHash, familyID, expiresAt.UTC().Format(time.RFC3339), now(),
		nullString(ip), nullString(userAgent))
	if err != nil {
		return classify(err, "refresh_tokens.token_hash")
	}
	return nil
}

// GetRefreshTokenByHash возвращает запись по хэшу токена.
func GetRefreshTokenByHash(db *sqlx.DB, tokenHash string) (*RefreshToken, error) {
	var t RefreshToken
	err := db.Get(&t, `SELECT id, user_id, token_hash, family_id, expires_at,
		revoked_at, created_at, ip, user_agent FROM refresh_tokens WHERE token_hash = ?`, tokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("database: get refresh token: %w", err)
	}
	return &t, nil
}

// RevokeRefreshToken помечает токен отозванным.
func RevokeRefreshToken(db *sqlx.DB, id int64) error {
	_, err := db.Exec("UPDATE refresh_tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL", now(), id)
	if err != nil {
		return fmt.Errorf("database: revoke refresh token: %w", err)
	}
	return nil
}

// RevokeFamily отзывает все токены цепочки ротации.
func RevokeFamily(db *sqlx.DB, familyID string) (int64, error) {
	res, err := db.Exec("UPDATE refresh_tokens SET revoked_at = ? WHERE family_id = ? AND revoked_at IS NULL", now(), familyID)
	if err != nil {
		return 0, fmt.Errorf("database: revoke family: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("database: rows affected: %w", err)
	}
	return n, nil
}

// RevokeAllForUser отзывает все активные refresh-токены пользователя.
func RevokeAllForUser(db *sqlx.DB, userID int64) error {
	_, err := db.Exec("UPDATE refresh_tokens SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL", now(), userID)
	if err != nil {
		return fmt.Errorf("database: revoke user tokens: %w", err)
	}
	return nil
}

// PurgeExpiredRefreshTokens удаляет записи, истёкшие или отозванные ранее cutoff.
func PurgeExpiredRefreshTokens(db *sqlx.DB, cutoff time.Time) (int64, error) {
	res, err := db.Exec(`DELETE FROM refresh_tokens
		WHERE expires_at < ? OR (revoked_at IS NOT NULL AND revoked_at < ?)`,
		cutoff.UTC().Format(time.RFC3339), cutoff.UTC().Format(time.RFC3339))
	if err != nil {
		return 0, fmt.Errorf("database: purge refresh tokens: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("database: rows affected: %w", err)
	}
	return n, nil
}

// Session — активная сессия пользователя, то есть цепочка refresh-токенов
// с одним family_id.
type Session struct {
	FamilyID  string  `db:"family_id" json:"family_id"`
	CreatedAt string  `db:"created_at" json:"created_at"`
	ExpiresAt string  `db:"expires_at" json:"expires_at"`
	IP        *string `db:"ip" json:"ip"`
	UserAgent *string `db:"user_agent" json:"user_agent"`
}

// ListActiveSessions возвращает активные сессии пользователя.
func ListActiveSessions(db *sqlx.DB, userID int64) ([]Session, error) {
	out := []Session{}
	err := db.Select(&out, `SELECT family_id,
			MIN(created_at) AS created_at,
			MAX(expires_at) AS expires_at,
			(SELECT ip FROM refresh_tokens r2 WHERE r2.family_id = r.family_id ORDER BY r2.id DESC LIMIT 1) AS ip,
			(SELECT user_agent FROM refresh_tokens r2 WHERE r2.family_id = r.family_id ORDER BY r2.id DESC LIMIT 1) AS user_agent
		FROM refresh_tokens r
		WHERE user_id = ? AND revoked_at IS NULL AND expires_at > ?
		GROUP BY family_id
		ORDER BY created_at DESC`, userID, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return nil, fmt.Errorf("database: list sessions: %w", err)
	}
	return out, nil
}

// SessionFamilyActive сообщает, что сессия (цепочка family_id) ещё жива.
// Используется, чтобы завершённая сессия перестала работать немедленно,
// не дожидаясь истечения access-токена.
func SessionFamilyActive(db *sqlx.DB, userID int64, familyID string) (bool, error) {
	var n int
	err := db.Get(&n, `SELECT COUNT(*) FROM refresh_tokens
		WHERE user_id = ? AND family_id = ? AND revoked_at IS NULL AND expires_at > ?`,
		userID, familyID, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return false, fmt.Errorf("database: check session family: %w", err)
	}
	return n > 0, nil
}

// CountActiveSessions возвращает число активных сессий (уникальных цепочек).
func CountActiveSessions(db *sqlx.DB) (int, error) {
	var n int
	err := db.Get(&n, `SELECT COUNT(DISTINCT family_id) FROM refresh_tokens
		WHERE revoked_at IS NULL AND expires_at > ?`, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return 0, fmt.Errorf("database: count active sessions: %w", err)
	}
	return n, nil
}

// IsKnownLoginIP сообщает, входил ли пользователь ранее с этого адреса.
func IsKnownLoginIP(db *sqlx.DB, userID int64, ip string) (bool, error) {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return true, nil
	}
	var n int
	err := db.Get(&n, "SELECT COUNT(*) FROM refresh_tokens WHERE user_id = ? AND ip = ?", userID, ip)
	if err != nil {
		return false, fmt.Errorf("database: check login ip: %w", err)
	}
	return n > 0, nil
}

// RevokeOtherFamilies отзывает все сессии пользователя, кроме текущей.
func RevokeOtherFamilies(db *sqlx.DB, userID int64, keepFamily string) (int64, error) {
	res, err := db.Exec(`UPDATE refresh_tokens SET revoked_at = ?
		WHERE user_id = ? AND revoked_at IS NULL AND family_id <> ?`, now(), userID, keepFamily)
	if err != nil {
		return 0, fmt.Errorf("database: revoke other sessions: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("database: rows affected: %w", err)
	}
	return n, nil
}

// SessionExistsInFamily проверяет, что семья принадлежит пользователю.
func SessionExistsInFamily(db *sqlx.DB, userID int64, familyID string) (bool, error) {
	var n int
	err := db.Get(&n, "SELECT COUNT(*) FROM refresh_tokens WHERE user_id = ? AND family_id = ?", userID, familyID)
	if err != nil {
		return false, fmt.Errorf("database: count session family: %w", err)
	}
	return n > 0, nil
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}
