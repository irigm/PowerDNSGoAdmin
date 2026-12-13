package database

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"
)

// UserTOTP — состояние двухфакторной аутентификации пользователя.
type UserTOTP struct {
	UserID      int64   `db:"user_id"`
	Secret      string  `db:"secret"`
	ConfirmedAt *string `db:"confirmed_at"`
	CreatedAt   string  `db:"created_at"`
}

// Confirmed сообщает, что второй фактор включён.
func (t *UserTOTP) Confirmed() bool { return t != nil && t.ConfirmedAt != nil && *t.ConfirmedAt != "" }

// GetUserTOTP возвращает состояние 2FA или ErrNotFound.
func GetUserTOTP(db *sqlx.DB, userID int64) (*UserTOTP, error) {
	var rec UserTOTP
	err := db.Get(&rec, "SELECT user_id, secret, confirmed_at, created_at FROM user_totp WHERE user_id = ?", userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("database: get user totp: %w", err)
	}
	return &rec, nil
}

// SaveUserTOTPSecret сохраняет (пере)созданный секрет без подтверждения.
func SaveUserTOTPSecret(db *sqlx.DB, userID int64, secret string) error {
	_, err := db.Exec(`INSERT INTO user_totp (user_id, secret, confirmed_at, created_at)
		VALUES (?, ?, NULL, ?)
		ON CONFLICT(user_id) DO UPDATE SET secret = excluded.secret,
			confirmed_at = NULL, created_at = excluded.created_at`,
		userID, secret, now())
	if err != nil {
		return fmt.Errorf("database: save user totp: %w", err)
	}
	return nil
}

// ConfirmUserTOTP помечает секрет подтверждённым.
func ConfirmUserTOTP(db *sqlx.DB, userID int64) error {
	res, err := db.Exec("UPDATE user_totp SET confirmed_at = ? WHERE user_id = ?", now(), userID)
	if err != nil {
		return fmt.Errorf("database: confirm user totp: %w", err)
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

// DeleteUserTOTP выключает 2FA: удаляет секрет и все резервные коды.
func DeleteUserTOTP(db *sqlx.DB, userID int64) error {
	return withTx(db, func(tx *sqlx.Tx) error {
		if _, err := tx.Exec("DELETE FROM user_totp WHERE user_id = ?", userID); err != nil {
			return fmt.Errorf("database: delete user totp: %w", err)
		}
		if _, err := tx.Exec("DELETE FROM user_recovery_codes WHERE user_id = ?", userID); err != nil {
			return fmt.Errorf("database: delete recovery codes: %w", err)
		}
		return nil
	})
}

// ReplaceRecoveryCodes заменяет резервные коды пользователя.
func ReplaceRecoveryCodes(db *sqlx.DB, userID int64, hashes []string) error {
	return withTx(db, func(tx *sqlx.Tx) error {
		if _, err := tx.Exec("DELETE FROM user_recovery_codes WHERE user_id = ?", userID); err != nil {
			return fmt.Errorf("database: clear recovery codes: %w", err)
		}
		for _, hash := range hashes {
			if hash == "" {
				continue
			}
			if _, err := tx.Exec("INSERT INTO user_recovery_codes (user_id, code_hash) VALUES (?, ?)",
				userID, hash); err != nil {
				return fmt.Errorf("database: insert recovery code: %w", err)
			}
		}
		return nil
	})
}

// CountUnusedRecoveryCodes возвращает число неиспользованных резервных кодов.
func CountUnusedRecoveryCodes(db *sqlx.DB, userID int64) (int, error) {
	var n int
	err := db.Get(&n, "SELECT COUNT(*) FROM user_recovery_codes WHERE user_id = ? AND used_at IS NULL", userID)
	if err != nil {
		return 0, fmt.Errorf("database: count recovery codes: %w", err)
	}
	return n, nil
}

// ConsumeRecoveryCode помечает код использованным и возвращает true, если он был
// активен (защита от повторного использования одного кода).
func ConsumeRecoveryCode(db *sqlx.DB, userID int64, hash string) (bool, error) {
	res, err := db.Exec(`UPDATE user_recovery_codes SET used_at = ?
		WHERE user_id = ? AND code_hash = ? AND used_at IS NULL`, now(), userID, hash)
	if err != nil {
		return false, fmt.Errorf("database: consume recovery code: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("database: rows affected: %w", err)
	}
	return n > 0, nil
}
