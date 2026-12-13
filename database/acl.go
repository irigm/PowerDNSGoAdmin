package database

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"
)

// Разрешения на зоны.
const (
	PermRead  = "read"
	PermWrite = "write"
	// ZoneAll — специальное имя зоны, означающее «все зоны».
	ZoneAll = "*"
)

// GroupMember — участник группы.
type GroupMember struct {
	ID       int64  `db:"id" json:"id"`
	Username string `db:"username" json:"username"`
}

// ZonePermission — право на зону.
type ZonePermission struct {
	Zone       string `db:"zone" json:"zone"`
	Permission string `db:"permission" json:"permission"`
	// Source заполняется при выдаче эффективных прав: user или group:<имя>.
	Source string `db:"-" json:"source,omitempty"`
}

// Group — группа пользователей с участниками и правами.
type Group struct {
	ID          int64            `db:"id" json:"id"`
	Name        string           `db:"name" json:"name"`
	Description string           `db:"description" json:"description"`
	Members     []GroupMember    `db:"-" json:"members"`
	Permissions []ZonePermission `db:"-" json:"permissions"`
	CreatedAt   string           `db:"created_at" json:"created_at"`
	UpdatedAt   string           `db:"updated_at" json:"updated_at"`
}

// NormalizePermission проверяет и приводит разрешение к каноническому виду.
func NormalizePermission(p string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case PermRead:
		return PermRead, true
	case PermWrite:
		return PermWrite, true
	default:
		return "", false
	}
}

// NormalizeZonePermission чистит пару зона/право, отбрасывая мусор.
func NormalizeZonePermission(zone, permission string) (ZonePermission, bool) {
	zone = strings.ToLower(strings.TrimSpace(zone))
	perm, ok := NormalizePermission(permission)
	if !ok {
		return ZonePermission{}, false
	}
	if zone == "" {
		return ZonePermission{}, false
	}
	if zone != ZoneAll && !strings.HasSuffix(zone, ".") {
		zone += "."
	}
	return ZonePermission{Zone: zone, Permission: perm}, true
}

// ---------------------------------------------------------------------------
// Группы
// ---------------------------------------------------------------------------

// ListGroups возвращает группы с участниками и правами.
func ListGroups(db *sqlx.DB) ([]Group, error) {
	var groups []Group
	err := db.Select(&groups, `SELECT id, name, description, created_at, updated_at
		FROM user_groups ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, fmt.Errorf("database: list groups: %w", err)
	}
	for i := range groups {
		if err := fillGroup(db, &groups[i]); err != nil {
			return nil, err
		}
	}
	if groups == nil {
		groups = []Group{}
	}
	return groups, nil
}

// GetGroup возвращает группу по идентификатору.
func GetGroup(db *sqlx.DB, id int64) (*Group, error) {
	var group Group
	err := db.Get(&group, `SELECT id, name, description, created_at, updated_at
		FROM user_groups WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("database: get group: %w", err)
	}
	if err := fillGroup(db, &group); err != nil {
		return nil, err
	}
	return &group, nil
}

func fillGroup(db *sqlx.DB, group *Group) error {
	group.Members = []GroupMember{}
	if err := db.Select(&group.Members, `SELECT u.id, u.username
		FROM group_members gm JOIN users u ON u.id = gm.user_id
		WHERE gm.group_id = ? ORDER BY u.username COLLATE NOCASE`, group.ID); err != nil {
		return fmt.Errorf("database: group members: %w", err)
	}
	perms, err := ListGroupPermissions(db, group.ID)
	if err != nil {
		return err
	}
	group.Permissions = perms
	return nil
}

// CreateGroup создаёт группу.
func CreateGroup(db *sqlx.DB, name, description string) (*Group, error) {
	ts := now()
	res, err := db.Exec(`INSERT INTO user_groups (name, description, created_at, updated_at)
		VALUES (?, ?, ?, ?)`, strings.TrimSpace(name), strings.TrimSpace(description), ts, ts)
	if err != nil {
		return nil, classify(err, "user_groups.name")
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("database: group id: %w", err)
	}
	return GetGroup(db, id)
}

// UpdateGroup меняет имя и описание группы.
func UpdateGroup(db *sqlx.DB, id int64, name, description string) (*Group, error) {
	res, err := db.Exec(`UPDATE user_groups SET name = ?, description = ?, updated_at = ?
		WHERE id = ?`, strings.TrimSpace(name), strings.TrimSpace(description), now(), id)
	if err != nil {
		return nil, classify(err, "user_groups.name")
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("database: rows affected: %w", err)
	}
	if n == 0 {
		if _, err := GetGroup(db, id); err != nil {
			return nil, err
		}
	}
	return GetGroup(db, id)
}

// DeleteGroup удаляет группу (участники и права — каскадом).
func DeleteGroup(db *sqlx.DB, id int64) error {
	res, err := db.Exec("DELETE FROM user_groups WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("database: delete group: %w", err)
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

// SetGroupMembers заменяет состав группы.
func SetGroupMembers(db *sqlx.DB, groupID int64, userIDs []int64) error {
	return withTx(db, func(tx *sqlx.Tx) error {
		if _, err := tx.Exec("DELETE FROM group_members WHERE group_id = ?", groupID); err != nil {
			return fmt.Errorf("database: clear group members: %w", err)
		}
		for _, userID := range userIDs {
			if _, err := tx.Exec("INSERT INTO group_members (group_id, user_id) VALUES (?, ?)", groupID, userID); err != nil {
				return classify(err, "group_members")
			}
		}
		return nil
	})
}

// ---------------------------------------------------------------------------
// Права на зоны
// ---------------------------------------------------------------------------

// ListGroupPermissions возвращает права группы.
func ListGroupPermissions(db *sqlx.DB, groupID int64) ([]ZonePermission, error) {
	out := []ZonePermission{}
	err := db.Select(&out, `SELECT zone, permission FROM zone_permissions
		WHERE group_id = ? ORDER BY zone, permission`, groupID)
	if err != nil {
		return nil, fmt.Errorf("database: group permissions: %w", err)
	}
	return out, nil
}

// ListUserPermissions возвращает личные права пользователя.
func ListUserPermissions(db *sqlx.DB, userID int64) ([]ZonePermission, error) {
	out := []ZonePermission{}
	err := db.Select(&out, `SELECT zone, permission FROM zone_permissions
		WHERE user_id = ? ORDER BY zone, permission`, userID)
	if err != nil {
		return nil, fmt.Errorf("database: user permissions: %w", err)
	}
	return out, nil
}

// ListUserEffectivePermissions возвращает личные и групповые права с источником.
func ListUserEffectivePermissions(db *sqlx.DB, userID int64) ([]ZonePermission, error) {
	out := make([]ZonePermission, 0, 8)
	personal := make([]ZonePermission, 0, 8)
	if err := db.Select(&personal, `SELECT zone, permission FROM zone_permissions
		WHERE user_id = ?`, userID); err != nil {
		return nil, fmt.Errorf("database: user permissions: %w", err)
	}
	for _, perm := range personal {
		perm.Source = "user"
		out = append(out, perm)
	}

	rows := []struct {
		Zone       string `db:"zone"`
		Permission string `db:"permission"`
		GroupName  string `db:"group_name"`
	}{}
	if err := db.Select(&rows, `SELECT zp.zone, zp.permission, g.name AS group_name
		FROM zone_permissions zp
		JOIN group_members gm ON gm.group_id = zp.group_id
		JOIN user_groups g ON g.id = zp.group_id
		WHERE gm.user_id = ?
		ORDER BY zp.zone, zp.permission`, userID); err != nil {
		return nil, fmt.Errorf("database: group permissions for user: %w", err)
	}
	for _, row := range rows {
		out = append(out, ZonePermission{
			Zone:       row.Zone,
			Permission: row.Permission,
			Source:     "group:" + row.GroupName,
		})
	}
	return out, nil
}

// EffectivePermissions возвращает объединённые права пользователя (без источника) —
// используется для проверки доступа на каждом запросе.
func EffectivePermissions(db *sqlx.DB, userID int64) ([]ZonePermission, error) {
	out := []ZonePermission{}
	err := db.Select(&out, `SELECT zone, permission FROM zone_permissions WHERE user_id = ?
		UNION
		SELECT zp.zone, zp.permission FROM zone_permissions zp
		JOIN group_members gm ON gm.group_id = zp.group_id
		WHERE gm.user_id = ?`, userID, userID)
	if err != nil {
		return nil, fmt.Errorf("database: effective permissions: %w", err)
	}
	return out, nil
}

// SetUserPermissions заменяет личные права пользователя.
func SetUserPermissions(db *sqlx.DB, userID int64, perms []ZonePermission) error {
	return withTx(db, func(tx *sqlx.Tx) error {
		if _, err := tx.Exec("DELETE FROM zone_permissions WHERE user_id = ?", userID); err != nil {
			return fmt.Errorf("database: clear user permissions: %w", err)
		}
		for _, perm := range perms {
			if _, err := tx.Exec(`INSERT INTO zone_permissions (user_id, zone, permission)
				VALUES (?, ?, ?)`, userID, perm.Zone, perm.Permission); err != nil {
				return classify(err, "zone_permissions")
			}
		}
		return nil
	})
}

// SetGroupPermissions заменяет права группы.
func SetGroupPermissions(db *sqlx.DB, groupID int64, perms []ZonePermission) error {
	return withTx(db, func(tx *sqlx.Tx) error {
		if _, err := tx.Exec("DELETE FROM zone_permissions WHERE group_id = ?", groupID); err != nil {
			return fmt.Errorf("database: clear group permissions: %w", err)
		}
		for _, perm := range perms {
			if _, err := tx.Exec(`INSERT INTO zone_permissions (group_id, zone, permission)
				VALUES (?, ?, ?)`, groupID, perm.Zone, perm.Permission); err != nil {
				return classify(err, "zone_permissions")
			}
		}
		return nil
	})
}

// CountUserGroupMemberships возвращает число групп пользователя.
func CountUserGroupMemberships(db *sqlx.DB, userID int64) (int, error) {
	var n int
	if err := db.Get(&n, "SELECT COUNT(*) FROM group_members WHERE user_id = ?", userID); err != nil {
		return 0, fmt.Errorf("database: count memberships: %w", err)
	}
	return n, nil
}

// withTx выполняет функцию в транзакции.
func withTx(db *sqlx.DB, fn func(tx *sqlx.Tx) error) error {
	tx, err := db.Beginx()
	if err != nil {
		return fmt.Errorf("database: begin: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("database: commit: %w", err)
	}
	return nil
}
