package database

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

// Действия, попадающие в журнал аудита.
const (
	ActionZoneCreate        = "zone.create"
	ActionZoneUpdate        = "zone.update"
	ActionZoneDelete        = "zone.delete"
	ActionRecordCreate      = "record.create"
	ActionRecordUpdate      = "record.update"
	ActionRecordDelete      = "record.delete"
	ActionLogin             = "auth.login"
	ActionLogout            = "auth.logout"
	ActionLoginFailed       = "auth.login_failed"
	ActionRefreshReuse      = "auth.refresh_reuse"
	ActionUserCreate        = "user.create"
	ActionUserUpdate        = "user.update"
	ActionUserDelete        = "user.delete"
	ActionUserResetPassword = "user.reset_password"

	// P0: DNSSEC, TSIG, supermasters, metadata, шаблоны, операции зоны.
	ActionZoneImport      = "zone.import"
	ActionZoneBulkCreate  = "zone.bulk_create"
	ActionZoneApplyTpl    = "zone.apply_template"
	ActionZoneNotify      = "zone.notify"
	ActionZoneRetrieve    = "zone.axfr_retrieve"
	ActionZoneRectify     = "zone.rectify"
	ActionZoneMetadataSet = "zone.metadata.update"
	ActionZoneMetadataDel = "zone.metadata.delete"
	ActionDNSSECKeyCreate = "dnssec.key.create"
	ActionDNSSECKeyUpdate = "dnssec.key.update"
	ActionDNSSECKeyDelete = "dnssec.key.delete"
	ActionTSIGCreate      = "tsig.create"
	ActionTSIGUpdate      = "tsig.update"
	ActionTSIGDelete      = "tsig.delete"
	ActionSupermasterAdd  = "supermaster.create"
	ActionSupermasterDel  = "supermaster.delete"
	ActionTemplateCreate  = "template.create"
	ActionTemplateUpdate  = "template.update"
	ActionTemplateDelete  = "template.delete"
	ActionCacheFlush      = "server.cache_flush"

	// P1: ACL, 2FA, сессии, токены, DynDNS.
	ActionGroupCreate    = "acl.group.create"
	ActionGroupUpdate    = "acl.group.update"
	ActionGroupDelete    = "acl.group.delete"
	ActionGroupMembers   = "acl.members.update"
	ActionPermissionSet  = "acl.permission.update"
	ActionTOTPFailed     = "auth.totp_failed"
	ActionTOTPEnable     = "auth.totp_enable"
	ActionTOTPDisable    = "auth.totp_disable"
	ActionSessionRevoke  = "auth.session_revoke"
	ActionAPITokenCreate = "token.create"
	ActionAPITokenDelete = "token.delete"
	ActionDynDNSTokenAdd = "dyndns.token.create"
	ActionDynDNSTokenDel = "dyndns.token.delete"
	ActionDynDNSUpdate   = "dyndns.update"

	// P2: комментарии, массовые операции, откат.
	ActionCommentUpdate = "record.comment.update"
	ActionRecordBulk    = "record.bulk"
	ActionRollback      = "record.rollback"
	ActionNotifySent    = "notify.send"
)

// Статусы записей аудита.
const (
	StatusSuccess = "success"
	StatusFailure = "failure"
)

// AuditEntry — одна запись журнала аудита.
type AuditEntry struct {
	ID         int64   `db:"id" json:"id"`
	CreatedAt  string  `db:"created_at" json:"created_at"`
	UserID     *int64  `db:"user_id" json:"user_id"`
	Username   string  `db:"username" json:"username"`
	Action     string  `db:"action" json:"action"`
	Zone       *string `db:"zone" json:"zone"`
	RecordName *string `db:"record_name" json:"record_name"`
	RecordType *string `db:"record_type" json:"record_type"`
	OldValue   *string `db:"old_value" json:"old_value"`
	NewValue   *string `db:"new_value" json:"new_value"`
	Status     string  `db:"status" json:"status"`
	Details    *string `db:"details" json:"details"`
	IP         *string `db:"ip" json:"ip"`
	UserAgent  *string `db:"user_agent" json:"user_agent"`
}

// AuditFilter описывает выборку журнала аудита.
type AuditFilter struct {
	Username string
	Zone     string
	Action   string
	From     string
	To       string
	Page     int
	Limit    int
}

// AuditPage — страница журнала аудита.
type AuditPage struct {
	Items []AuditEntry `json:"items"`
	Total int          `json:"total"`
	Page  int          `json:"page"`
	Pages int          `json:"pages"`
}

// MaxAuditLimit — верхняя граница размера страницы.
const MaxAuditLimit = 200

// GetAuditEntry возвращает одну запись журнала аудита.
func GetAuditEntry(db *sqlx.DB, id int64) (*AuditEntry, error) {
	var entry AuditEntry
	err := db.Get(&entry, `SELECT id, created_at, user_id, username, action, zone, record_name,
		record_type, old_value, new_value, status, details, ip, user_agent
		FROM audit_logs WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("database: get audit entry: %w", err)
	}
	return &entry, nil
}

// AppendAudit добавляет запись в журнал аудита.
func AppendAudit(db *sqlx.DB, e AuditEntry) error {
	if e.Status == "" {
		e.Status = StatusSuccess
	}
	if e.CreatedAt == "" {
		e.CreatedAt = now()
	}
	_, err := db.Exec(`INSERT INTO audit_logs
		(created_at, user_id, username, action, zone, record_name, record_type,
		 old_value, new_value, status, details, ip, user_agent)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.CreatedAt, e.UserID, e.Username, e.Action, e.Zone, e.RecordName, e.RecordType,
		e.OldValue, e.NewValue, e.Status, e.Details, e.IP, e.UserAgent)
	if err != nil {
		return fmt.Errorf("database: append audit: %w", err)
	}
	return nil
}

// ListAudit возвращает страницу журнала аудита с учётом фильтров.
func ListAudit(db *sqlx.DB, f AuditFilter) (*AuditPage, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.Limit < 1 {
		f.Limit = 50
	}
	if f.Limit > MaxAuditLimit {
		f.Limit = MaxAuditLimit
	}

	where := make([]string, 0, 5)
	args := make([]any, 0, 8)

	if v := strings.TrimSpace(f.Username); v != "" {
		where = append(where, "username LIKE ?")
		args = append(args, "%"+v+"%")
	}
	if v := strings.TrimSpace(f.Zone); v != "" {
		where = append(where, "zone LIKE ?")
		args = append(args, "%"+v+"%")
	}
	if v := strings.TrimSpace(f.Action); v != "" {
		where = append(where, "action = ?")
		args = append(args, v)
	}
	if v := normalizeLowerBound(f.From); v != "" {
		where = append(where, "created_at >= ?")
		args = append(args, v)
	}
	if v := normalizeUpperBound(f.To); v != "" {
		where = append(where, "created_at < ?")
		args = append(args, v)
	}

	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := db.Get(&total, "SELECT COUNT(*) FROM audit_logs"+clause, args...); err != nil {
		return nil, fmt.Errorf("database: count audit: %w", err)
	}

	page := &AuditPage{Items: []AuditEntry{}, Total: total, Page: f.Page}
	if total > 0 {
		page.Pages = (total + f.Limit - 1) / f.Limit
	}

	query := `SELECT id, created_at, user_id, username, action, zone, record_name,
		record_type, old_value, new_value, status, details, ip, user_agent
		FROM audit_logs` + clause + ` ORDER BY id DESC LIMIT ? OFFSET ?`
	pageArgs := append(append([]any{}, args...), f.Limit, (f.Page-1)*f.Limit)

	var items []AuditEntry
	if err := db.Select(&items, query, pageArgs...); err != nil {
		return nil, fmt.Errorf("database: list audit: %w", err)
	}
	if items != nil {
		page.Items = items
	}
	return page, nil
}

// normalizeLowerBound приводит дату/таймштамп к началу периода.
func normalizeLowerBound(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if t, err := parseDateish(v); err == nil {
		return t.Format("2006-01-02T15:04:05.000Z")
	}
	return v
}

// normalizeUpperBound приводит дату к эксклюзивной верхней границе (следующий день).
func normalizeUpperBound(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if t, err := parseDateish(v); err == nil {
		if len(v) <= len("2006-01-02") {
			return t.AddDate(0, 0, 1).Format("2006-01-02T15:04:05.000Z")
		}
		return t.Add(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
	}
	return v
}

func parseDateish(v string) (time.Time, error) {
	for _, layout := range []string{"2006-01-02", time.RFC3339, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("unparsable date %q", v)
}
