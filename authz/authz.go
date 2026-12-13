// Package authz реализует проверку прав пользователя на конкретные зоны
// (per-zone ACL). Администратор имеет полный доступ без записей в БД.
package authz

import (
	"context"
	"strings"

	"pdns-panel/database"
)

// Permission — вид доступа к зоне.
type Permission string

// Виды доступа.
const (
	Read  Permission = "read"
	Write Permission = "write"
)

type ctxKey int

const policyCtxKey ctxKey = 0

// Policy — набор прав пользователя.
type Policy struct {
	allZones bool
	zones    map[string]database.ZonePermission
}

// New строит политику из эффективных прав. Администратор получает все зоны.
func New(perms []database.ZonePermission, isAdmin bool) *Policy {
	p := &Policy{allZones: isAdmin, zones: make(map[string]database.ZonePermission, len(perms))}
	for _, perm := range perms {
		zone := normalizeZone(perm.Zone)
		if zone == "" {
			continue
		}
		if zone == database.ZoneAll {
			p.allZones = true
			continue
		}
		// write «сильнее» read.
		if existing, ok := p.zones[zone]; !ok || (existing.Permission != database.PermWrite && perm.Permission == database.PermWrite) {
			p.zones[zone] = database.ZonePermission{Zone: zone, Permission: perm.Permission}
		}
	}
	return p
}

// AllZones сообщает, что пользователь имеет доступ ко всем зонам.
func (p *Policy) AllZones() bool { return p != nil && p.allZones }

// Zones возвращает список зон с правами (без служебного «*»).
func (p *Policy) Zones() []database.ZonePermission {
	out := make([]database.ZonePermission, 0, len(p.zones))
	for _, perm := range p.zones {
		out = append(out, perm)
	}
	return out
}

// Can проверяет доступ к зоне. Write подразумевает read.
func (p *Policy) Can(zone string, want Permission) bool {
	if p == nil {
		return false
	}
	if p.allZones {
		return true
	}
	perm, ok := p.zones[normalizeZone(zone)]
	if !ok {
		return false
	}
	if want == Read {
		return perm.Permission == database.PermRead || perm.Permission == database.PermWrite
	}
	return perm.Permission == database.PermWrite
}

// Filter оставляет только доступные зоны (для фильтрации списка из PowerDNS).
func (p *Policy) Filter(zones []string) []string {
	if p == nil {
		return nil
	}
	if p.allZones {
		return zones
	}
	out := make([]string, 0, len(zones))
	for _, zone := range zones {
		if p.Can(zone, Read) {
			out = append(out, zone)
		}
	}
	return out
}

// WithContext кладёт политику в контекст запроса.
func WithContext(ctx context.Context, p *Policy) context.Context {
	return context.WithValue(ctx, policyCtxKey, p)
}

// FromContext достаёт политику из контекста запроса.
func FromContext(ctx context.Context) *Policy {
	p, _ := ctx.Value(policyCtxKey).(*Policy)
	return p
}

// normalizeZone приводит имя зоны к виду для сравнения.
func normalizeZone(zone string) string {
	zone = strings.ToLower(strings.TrimSpace(zone))
	if zone == "" {
		return ""
	}
	if zone == database.ZoneAll {
		return zone
	}
	if !strings.HasSuffix(zone, ".") {
		zone += "."
	}
	return zone
}
