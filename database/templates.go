package database

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"
)

// TemplateRecord — запись внутри шаблона зоны. Имя хранится как ввёл
// пользователь (относительное, "@" или FQDN); приведение к целевой зоне
// выполняется при применении шаблона.
type TemplateRecord struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	TTL      int    `json:"ttl"`
	Content  string `json:"content"`
	Disabled bool   `json:"disabled"`
}

// ZoneTemplate — шаблон зоны.
type ZoneTemplate struct {
	ID          int64            `json:"id"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Kind        string           `json:"kind"`
	DefaultTTL  int              `json:"default_ttl"`
	Nameservers []string         `json:"nameservers"`
	Records     []TemplateRecord `json:"records"`
	Masters     []string         `json:"masters"`
	CreatedBy   string           `json:"created_by"`
	CreatedAt   string           `json:"created_at"`
	UpdatedAt   string           `json:"updated_at"`
}

type zoneTemplateRow struct {
	ID          int64   `db:"id"`
	Name        string  `db:"name"`
	Description string  `db:"description"`
	Kind        string  `db:"kind"`
	DefaultTTL  int     `db:"default_ttl"`
	Nameservers string  `db:"nameservers"`
	Records     string  `db:"records"`
	Masters     string  `db:"masters"`
	CreatedBy   *string `db:"created_by"`
	CreatedAt   string  `db:"created_at"`
	UpdatedAt   string  `db:"updated_at"`
}

func (r zoneTemplateRow) toTemplate() (ZoneTemplate, error) {
	t := ZoneTemplate{
		ID:          r.ID,
		Name:        r.Name,
		Description: r.Description,
		Kind:        r.Kind,
		DefaultTTL:  r.DefaultTTL,
		Nameservers: []string{},
		Records:     []TemplateRecord{},
		Masters:     []string{},
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.UpdatedAt,
	}
	if r.CreatedBy != nil {
		t.CreatedBy = *r.CreatedBy
	}
	if strings.TrimSpace(r.Nameservers) != "" {
		if err := json.Unmarshal([]byte(r.Nameservers), &t.Nameservers); err != nil {
			return t, fmt.Errorf("database: parse template nameservers: %w", err)
		}
	}
	if strings.TrimSpace(r.Masters) != "" {
		if err := json.Unmarshal([]byte(r.Masters), &t.Masters); err != nil {
			return t, fmt.Errorf("database: parse template masters: %w", err)
		}
	}
	if strings.TrimSpace(r.Records) != "" {
		if err := json.Unmarshal([]byte(r.Records), &t.Records); err != nil {
			return t, fmt.Errorf("database: parse template records: %w", err)
		}
	}
	if t.Nameservers == nil {
		t.Nameservers = []string{}
	}
	if t.Masters == nil {
		t.Masters = []string{}
	}
	if t.Records == nil {
		t.Records = []TemplateRecord{}
	}
	return t, nil
}

const templateColumns = `id, name, description, kind, default_ttl, nameservers,
	records, masters, created_by, created_at, updated_at`

// ListZoneTemplates возвращает шаблоны по имени.
func ListZoneTemplates(db *sqlx.DB) ([]ZoneTemplate, error) {
	var rows []zoneTemplateRow
	if err := db.Select(&rows, "SELECT "+templateColumns+" FROM zone_templates ORDER BY name COLLATE NOCASE"); err != nil {
		return nil, fmt.Errorf("database: list templates: %w", err)
	}
	out := make([]ZoneTemplate, 0, len(rows))
	for _, r := range rows {
		t, err := r.toTemplate()
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// GetZoneTemplate возвращает шаблон по id.
func GetZoneTemplate(db *sqlx.DB, id int64) (*ZoneTemplate, error) {
	var row zoneTemplateRow
	err := db.Get(&row, "SELECT "+templateColumns+" FROM zone_templates WHERE id = ?", id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("database: get template: %w", err)
	}
	t, err := row.toTemplate()
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// CreateZoneTemplate создаёт шаблон.
func CreateZoneTemplate(db *sqlx.DB, t ZoneTemplate) (*ZoneTemplate, error) {
	ns, recs, masters := mustJSON(t)
	ts := now()
	res, err := db.Exec(`INSERT INTO zone_templates
		(name, description, kind, default_ttl, nameservers, records, masters, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.Name, t.Description, t.Kind, t.DefaultTTL, ns, recs, masters, nullString(t.CreatedBy), ts, ts)
	if err != nil {
		return nil, classify(err, "zone_templates.name")
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("database: template id: %w", err)
	}
	return GetZoneTemplate(db, id)
}

// UpdateZoneTemplate заменяет шаблон целиком.
func UpdateZoneTemplate(db *sqlx.DB, id int64, t ZoneTemplate) (*ZoneTemplate, error) {
	ns, recs, masters := mustJSON(t)
	res, err := db.Exec(`UPDATE zone_templates SET
		name = ?, description = ?, kind = ?, default_ttl = ?,
		nameservers = ?, records = ?, masters = ?, updated_at = ?
		WHERE id = ?`,
		t.Name, t.Description, t.Kind, t.DefaultTTL, ns, recs, masters, now(), id)
	if err != nil {
		return nil, classify(err, "zone_templates.name")
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("database: rows affected: %w", err)
	}
	if n == 0 {
		if _, err := GetZoneTemplate(db, id); err != nil {
			return nil, err
		}
	}
	return GetZoneTemplate(db, id)
}

// DeleteZoneTemplate удаляет шаблон.
func DeleteZoneTemplate(db *sqlx.DB, id int64) error {
	res, err := db.Exec("DELETE FROM zone_templates WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("database: delete template: %w", err)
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

func mustJSON(t ZoneTemplate) (string, string, string) {
	ns, _ := json.Marshal(orEmptySlice(t.Nameservers))
	recs, _ := json.Marshal(orEmptyRecords(t.Records))
	masters, _ := json.Marshal(orEmptySlice(t.Masters))
	return string(ns), string(recs), string(masters)
}

func orEmptySlice(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func orEmptyRecords(in []TemplateRecord) []TemplateRecord {
	if in == nil {
		return []TemplateRecord{}
	}
	return in
}
