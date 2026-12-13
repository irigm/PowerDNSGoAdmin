package database

import (
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jmoiron/sqlx"
)

// RoleAdmin и RoleUser — допустимые глобальные роли.
const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

// User — учётная запись панели.
type User struct {
	ID                 int64   `db:"id" json:"id"`
	Username           string  `db:"username" json:"username"`
	PasswordHash       string  `db:"password_hash" json:"-"`
	Role               string  `db:"role" json:"role"`
	IsActive           bool    `db:"is_active" json:"is_active"`
	MustChangePassword bool    `db:"must_change_password" json:"must_change_password"`
	Email              *string `db:"email" json:"email,omitempty"`
	CreatedAt          string  `db:"created_at" json:"created_at"`
	UpdatedAt          string  `db:"updated_at" json:"updated_at"`
}

// IsAdmin сообщает, что пользователь обладает ролью администратора.
func (u *User) IsAdmin() bool { return u != nil && u.Role == RoleAdmin }

// UserPatch описывает частичное обновление пользователя.
type UserPatch struct {
	Role               *string
	IsActive           *bool
	PasswordHash       *string
	MustChangePassword *bool
	Email              *string
}

// ValidRole проверяет допустимость роли.
func ValidRole(role string) bool {
	return role == RoleAdmin || role == RoleUser
}

// GetUserByID возвращает пользователя по идентификатору.
func GetUserByID(db *sqlx.DB, id int64) (*User, error) {
	var u User
	err := db.Get(&u, `SELECT id, username, password_hash, role, is_active,
		must_change_password, email, created_at, updated_at FROM users WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("database: get user by id: %w", err)
	}
	return &u, nil
}

// GetUserByUsername возвращает пользователя по имени (регистронезависимо).
func GetUserByUsername(db *sqlx.DB, username string) (*User, error) {
	var u User
	err := db.Get(&u, `SELECT id, username, password_hash, role, is_active,
		must_change_password, email, created_at, updated_at FROM users WHERE username = ?`,
		strings.TrimSpace(username))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("database: get user by username: %w", err)
	}
	return &u, nil
}

// ListUsers возвращает всех пользователей, отсортированных по имени.
func ListUsers(db *sqlx.DB) ([]User, error) {
	var users []User
	err := db.Select(&users, `SELECT id, username, password_hash, role, is_active,
		must_change_password, email, created_at, updated_at FROM users ORDER BY username COLLATE NOCASE`)
	if err != nil {
		return nil, fmt.Errorf("database: list users: %w", err)
	}
	if users == nil {
		users = []User{}
	}
	return users, nil
}

// CreateUser вставляет пользователя и возвращает его с присвоенным id.
func CreateUser(db *sqlx.DB, username, passwordHash, role, email string) (*User, error) {
	if !ValidRole(role) {
		return nil, fmt.Errorf("database: invalid role %q", role)
	}
	ts := now()
	res, err := db.Exec(`INSERT INTO users
		(username, password_hash, role, is_active, must_change_password, email, created_at, updated_at)
		VALUES (?, ?, ?, 1, 0, ?, ?, ?)`,
		strings.TrimSpace(username), passwordHash, role, nullString(email), ts, ts)
	if err != nil {
		return nil, classify(err, "users.username")
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("database: user id: %w", err)
	}
	return GetUserByID(db, id)
}

// CreateUserWithFlags создаёт пользователя с явными флагами (используется seed).
func CreateUserWithFlags(db *sqlx.DB, username, passwordHash, role, email string, mustChange bool) (*User, error) {
	if !ValidRole(role) {
		return nil, fmt.Errorf("database: invalid role %q", role)
	}
	ts := now()
	res, err := db.Exec(`INSERT INTO users
		(username, password_hash, role, is_active, must_change_password, email, created_at, updated_at)
		VALUES (?, ?, ?, 1, ?, ?, ?, ?)`,
		strings.TrimSpace(username), passwordHash, role, mustChange, nullString(email), ts, ts)
	if err != nil {
		return nil, classify(err, "users.username")
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("database: user id: %w", err)
	}
	return GetUserByID(db, id)
}

// UpdateUser применяет частичное обновление и возвращает актуальную запись.
func UpdateUser(db *sqlx.DB, id int64, p UserPatch) (*User, error) {
	sets := make([]string, 0, 6)
	args := make([]any, 0, 7)

	if p.Role != nil {
		if !ValidRole(*p.Role) {
			return nil, fmt.Errorf("database: invalid role %q", *p.Role)
		}
		sets = append(sets, "role = ?")
		args = append(args, *p.Role)
	}
	if p.IsActive != nil {
		sets = append(sets, "is_active = ?")
		args = append(args, *p.IsActive)
	}
	if p.PasswordHash != nil {
		sets = append(sets, "password_hash = ?")
		args = append(args, *p.PasswordHash)
	}
	if p.MustChangePassword != nil {
		sets = append(sets, "must_change_password = ?")
		args = append(args, *p.MustChangePassword)
	}
	if p.Email != nil {
		sets = append(sets, "email = ?")
		args = append(args, nullString(*p.Email))
	}
	if len(sets) == 0 {
		return GetUserByID(db, id)
	}
	sets = append(sets, "updated_at = ?")
	args = append(args, now())
	args = append(args, id)

	res, err := db.Exec("UPDATE users SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...)
	if err != nil {
		return nil, classify(err, "users.username")
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("database: rows affected: %w", err)
	}
	if n == 0 {
		if _, err := GetUserByID(db, id); err != nil {
			return nil, err
		}
	}
	return GetUserByID(db, id)
}

// DeleteUser удаляет пользователя; refresh-токены удаляются каскадом.
func DeleteUser(db *sqlx.DB, id int64) error {
	res, err := db.Exec("DELETE FROM users WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("database: delete user: %w", err)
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

// CountActiveAdmins возвращает число активных администраторов.
func CountActiveAdmins(db *sqlx.DB) (int, error) {
	var n int
	err := db.Get(&n, `SELECT COUNT(*) FROM users WHERE role = 'admin' AND is_active = 1`)
	if err != nil {
		return 0, fmt.Errorf("database: count admins: %w", err)
	}
	return n, nil
}

// CountUsers возвращает общее число пользователей.
func CountUsers(db *sqlx.DB) (int, error) {
	var n int
	err := db.Get(&n, "SELECT COUNT(*) FROM users")
	if err != nil {
		return 0, fmt.Errorf("database: count users: %w", err)
	}
	return n, nil
}

// SeedAdmin создаёт администратора по умолчанию, если таблица пуста.
// Возвращает true, если пользователь был создан.
func SeedAdmin(db *sqlx.DB, username, password, passwordHash string, log *slog.Logger) (bool, error) {
	n, err := CountUsers(db)
	if err != nil {
		return false, err
	}
	if n > 0 {
		return false, nil
	}
	if _, err := CreateUserWithFlags(db, username, passwordHash, RoleAdmin, "", true); err != nil {
		return false, err
	}
	if log != nil {
		log.Warn("created default administrator, password change is required on first login",
			"username", username)
	}
	_ = password
	return true, nil
}

// RecoverAdmin создаёт или полностью восстанавливает администратора по имени:
// задаёт новый bcrypt-хэш, роль admin, включает учётку, требует смену пароля,
// отзывает refresh-токены и удаляет TOTP вместе с резервными кодами.
// E-mail существующего пользователя не меняется. Возвращает true, если
// пользователь был создан.
func RecoverAdmin(db *sqlx.DB, username, passwordHash string) (*User, bool, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, false, fmt.Errorf("database: recover admin: empty username")
	}

	existing, err := GetUserByUsername(db, username)
	switch {
	case errors.Is(err, ErrNotFound):
		created, err := CreateUserWithFlags(db, username, passwordHash, RoleAdmin, "", true)
		if err != nil {
			return nil, false, err
		}
		return created, true, nil
	case err != nil:
		return nil, false, err
	}

	if err := withTx(db, func(tx *sqlx.Tx) error {
		ts := now()
		if _, err := tx.Exec(`UPDATE users
			SET password_hash = ?, role = ?, is_active = 1,
				must_change_password = 1, updated_at = ?
			WHERE id = ?`, passwordHash, RoleAdmin, ts, existing.ID); err != nil {
			return fmt.Errorf("database: recover admin: update user: %w", err)
		}
		if _, err := tx.Exec(`UPDATE refresh_tokens
			SET revoked_at = ?
			WHERE user_id = ? AND revoked_at IS NULL`, ts, existing.ID); err != nil {
			return fmt.Errorf("database: recover admin: revoke sessions: %w", err)
		}
		if _, err := tx.Exec("DELETE FROM user_totp WHERE user_id = ?", existing.ID); err != nil {
			return fmt.Errorf("database: recover admin: delete totp: %w", err)
		}
		if _, err := tx.Exec("DELETE FROM user_recovery_codes WHERE user_id = ?", existing.ID); err != nil {
			return fmt.Errorf("database: recover admin: delete recovery codes: %w", err)
		}
		return nil
	}); err != nil {
		return nil, false, err
	}

	user, err := GetUserByID(db, existing.ID)
	if err != nil {
		return nil, false, err
	}
	return user, false, nil
}
