package database

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

// ---------------------------------------------------------------------------
// Токены DynDNS 2
// ---------------------------------------------------------------------------

// DynDNSToken — токен для автоматического обновления записей (DynDNS 2).
type DynDNSToken struct {
	ID           int64   `db:"id"`
	UserID       int64   `db:"user_id"`
	Label        string  `db:"label"`
	TokenHash    string  `db:"token_hash"`
	Zone         string  `db:"zone"`
	RecordName   *string `db:"record_name"`
	AllowedTypes string  `db:"allowed_types"`
	AllowOffline bool    `db:"allow_offline"`
	UpdatePTR    bool    `db:"update_ptr"`
	LastIP       *string `db:"last_ip"`
	LastUsedAt   *string `db:"last_used_at"`
	CreatedAt    string  `db:"created_at"`
}

const dynDNSColumns = `id, user_id, label, token_hash, zone, record_name, allowed_types,
	allow_offline, update_ptr, last_ip, last_used_at, created_at`

// ListDynDNSTokens возвращает токены пользователя (для админа — все).
func ListDynDNSTokens(db *sqlx.DB, userID int64, all bool) ([]DynDNSToken, error) {
	var out []DynDNSToken
	query := "SELECT " + dynDNSColumns + " FROM dyndns_tokens"
	args := []any{}
	if !all {
		query += " WHERE user_id = ?"
		args = append(args, userID)
	}
	query += " ORDER BY id DESC"
	if err := db.Select(&out, query, args...); err != nil {
		return nil, fmt.Errorf("database: list dyndns tokens: %w", err)
	}
	if out == nil {
		out = []DynDNSToken{}
	}
	return out, nil
}

// CreateDynDNSToken сохраняет новый токен.
func CreateDynDNSToken(db *sqlx.DB, t DynDNSToken) (*DynDNSToken, error) {
	res, err := db.Exec(`INSERT INTO dyndns_tokens
		(user_id, label, token_hash, zone, record_name, allowed_types, allow_offline, update_ptr, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.UserID, t.Label, t.TokenHash, t.Zone, t.RecordName, t.AllowedTypes,
		t.AllowOffline, t.UpdatePTR, now())
	if err != nil {
		return nil, classify(err, "dyndns_tokens.token_hash")
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("database: dyndns token id: %w", err)
	}
	return GetDynDNSToken(db, id)
}

// GetDynDNSToken возвращает токен по идентификатору.
func GetDynDNSToken(db *sqlx.DB, id int64) (*DynDNSToken, error) {
	var t DynDNSToken
	err := db.Get(&t, "SELECT "+dynDNSColumns+" FROM dyndns_tokens WHERE id = ?", id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("database: get dyndns token: %w", err)
	}
	return &t, nil
}

// GetDynDNSTokenByHash ищет токен по sha256-хэшу.
func GetDynDNSTokenByHash(db *sqlx.DB, hash string) (*DynDNSToken, error) {
	var t DynDNSToken
	err := db.Get(&t, "SELECT "+dynDNSColumns+" FROM dyndns_tokens WHERE token_hash = ?", hash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("database: get dyndns token by hash: %w", err)
	}
	return &t, nil
}

// TouchDynDNSToken отмечает использование токена.
func TouchDynDNSToken(db *sqlx.DB, id int64, ip string) error {
	_, err := db.Exec("UPDATE dyndns_tokens SET last_ip = ?, last_used_at = ? WHERE id = ?", nullString(ip), now(), id)
	if err != nil {
		return fmt.Errorf("database: touch dyndns token: %w", err)
	}
	return nil
}

// DeleteDynDNSToken удаляет токен владельца.
func DeleteDynDNSToken(db *sqlx.DB, id int64) error {
	res, err := db.Exec("DELETE FROM dyndns_tokens WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("database: delete dyndns token: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("database: rows affected: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------------------------------------------------------------------
// API-токены
// ---------------------------------------------------------------------------

// APIToken — токен автоматизации для Bearer-аутентификации.
type APIToken struct {
	ID         int64   `db:"id"`
	UserID     int64   `db:"user_id"`
	Name       string  `db:"name"`
	TokenHash  string  `db:"token_hash"`
	Scopes     string  `db:"scopes"`
	ExpiresAt  *string `db:"expires_at"`
	LastUsedAt *string `db:"last_used_at"`
	CreatedAt  string  `db:"created_at"`
}

const apiTokenColumns = "id, user_id, name, token_hash, scopes, expires_at, last_used_at, created_at"

// HasScope проверяет наличие области доступа.
func (t *APIToken) HasScope(scope string) bool {
	for _, s := range strings.Split(t.Scopes, ",") {
		if strings.EqualFold(strings.TrimSpace(s), scope) {
			return true
		}
	}
	// admin включает всё, write включает read.
	switch scope {
	case "read":
		return t.HasScopeExact("write") || t.HasScopeExact("admin")
	case "write":
		return t.HasScopeExact("admin")
	}
	return false
}

func (t *APIToken) HasScopeExact(scope string) bool {
	for _, s := range strings.Split(t.Scopes, ",") {
		if strings.EqualFold(strings.TrimSpace(s), scope) {
			return true
		}
	}
	return false
}

// Expired сообщает, истёк ли токен.
func (t *APIToken) Expired(now time.Time) bool {
	if t.ExpiresAt == nil || *t.ExpiresAt == "" {
		return false
	}
	exp, err := time.Parse(time.RFC3339, *t.ExpiresAt)
	if err != nil {
		return true
	}
	return now.After(exp)
}

// ListAPITokens возвращает токены пользователя (для админа — все).
func ListAPITokens(db *sqlx.DB, userID int64, all bool) ([]APIToken, error) {
	var out []APIToken
	query := "SELECT " + apiTokenColumns + " FROM api_tokens"
	args := []any{}
	if !all {
		query += " WHERE user_id = ?"
		args = append(args, userID)
	}
	query += " ORDER BY id DESC"
	if err := db.Select(&out, query, args...); err != nil {
		return nil, fmt.Errorf("database: list api tokens: %w", err)
	}
	if out == nil {
		out = []APIToken{}
	}
	return out, nil
}

// CreateAPIToken сохраняет новый токен.
func CreateAPIToken(db *sqlx.DB, t APIToken) (*APIToken, error) {
	res, err := db.Exec(`INSERT INTO api_tokens
		(user_id, name, token_hash, scopes, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, t.UserID, t.Name, t.TokenHash, t.Scopes, t.ExpiresAt, now())
	if err != nil {
		return nil, classify(err, "api_tokens.token_hash")
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("database: api token id: %w", err)
	}
	return GetAPIToken(db, id)
}

// GetAPIToken возвращает токен по идентификатору.
func GetAPIToken(db *sqlx.DB, id int64) (*APIToken, error) {
	var t APIToken
	err := db.Get(&t, "SELECT "+apiTokenColumns+" FROM api_tokens WHERE id = ?", id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("database: get api token: %w", err)
	}
	return &t, nil
}

// GetAPITokenByHash ищет токен по sha256-хэшу.
func GetAPITokenByHash(db *sqlx.DB, hash string) (*APIToken, error) {
	var t APIToken
	err := db.Get(&t, "SELECT "+apiTokenColumns+" FROM api_tokens WHERE token_hash = ?", hash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("database: get api token by hash: %w", err)
	}
	return &t, nil
}

// TouchAPIToken отмечает использование токена.
func TouchAPIToken(db *sqlx.DB, id int64) error {
	_, err := db.Exec("UPDATE api_tokens SET last_used_at = ? WHERE id = ?", now(), id)
	if err != nil {
		return fmt.Errorf("database: touch api token: %w", err)
	}
	return nil
}

// DeleteAPIToken удаляет токен.
func DeleteAPIToken(db *sqlx.DB, id int64) error {
	res, err := db.Exec("DELETE FROM api_tokens WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("database: delete api token: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("database: rows affected: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
