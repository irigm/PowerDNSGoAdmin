package handlers

import (
	"net/http"
	"sort"
	"strconv"
	"strings"

	"pdns-panel/database"
)

// HandleAuditLog возвращает страницу журнала аудита.
func (s *Server) HandleAuditLog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	username := strings.TrimSpace(q.Get("user"))
	if username == "" {
		username = strings.TrimSpace(q.Get("username"))
	}

	page, err := database.ListAudit(s.db, database.AuditFilter{
		Username: username,
		Zone:     strings.TrimSpace(q.Get("zone")),
		Action:   strings.TrimSpace(q.Get("action")),
		From:     strings.TrimSpace(q.Get("from")),
		To:       strings.TrimSpace(q.Get("to")),
		Page:     atoiDefault(q.Get("page"), 1),
		Limit:    atoiDefault(q.Get("limit"), 50),
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func atoiDefault(s string, def int) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

// auditActionLabels — человекочитаемые названия действий для фильтра журнала.
var auditActionLabels = map[string]string{
	database.ActionZoneCreate:        "Создание зоны",
	database.ActionZoneUpdate:        "Обновление зоны",
	database.ActionZoneDelete:        "Удаление зоны",
	database.ActionZoneImport:        "Импорт зоны из файла",
	database.ActionZoneBulkCreate:    "Массовое создание зон",
	database.ActionZoneApplyTpl:      "Дополнение из шаблона",
	database.ActionZoneNotify:        "Отправка NOTIFY",
	database.ActionZoneRetrieve:      "Запрос AXFR с мастера",
	database.ActionZoneRectify:       "Rectify зоны",
	database.ActionZoneMetadataSet:   "Изменение metadata зоны",
	database.ActionZoneMetadataDel:   "Удаление metadata зоны",
	database.ActionRecordCreate:      "Создание записи",
	database.ActionRecordUpdate:      "Обновление записи",
	database.ActionRecordDelete:      "Удаление записи",
	database.ActionDNSSECKeyCreate:   "Создание DNSSEC-ключа",
	database.ActionDNSSECKeyUpdate:   "Изменение DNSSEC-ключа",
	database.ActionDNSSECKeyDelete:   "Удаление DNSSEC-ключа",
	database.ActionTSIGCreate:        "Создание TSIG-ключа",
	database.ActionTSIGUpdate:        "Изменение TSIG-ключа",
	database.ActionTSIGDelete:        "Удаление TSIG-ключа",
	database.ActionSupermasterAdd:    "Добавление supermaster",
	database.ActionSupermasterDel:    "Удаление supermaster",
	database.ActionTemplateCreate:    "Создание шаблона",
	database.ActionTemplateUpdate:    "Изменение шаблона",
	database.ActionTemplateDelete:    "Удаление шаблона",
	database.ActionCacheFlush:        "Очистка кэша PowerDNS",
	database.ActionLogin:             "Вход",
	database.ActionLogout:            "Выход",
	database.ActionLoginFailed:       "Ошибка входа",
	database.ActionRefreshReuse:      "Повторный refresh",
	database.ActionUserCreate:        "Создание пользователя",
	database.ActionUserUpdate:        "Обновление пользователя",
	database.ActionUserDelete:        "Удаление пользователя",
	database.ActionUserResetPassword: "Сброс пароля",
}

// HandleAuditActions отдаёт список действий для фильтра журнала.
func (s *Server) HandleAuditActions(w http.ResponseWriter, r *http.Request) {
	actions := make([]map[string]string, 0, len(auditActionLabels))
	for value, label := range auditActionLabels {
		actions = append(actions, map[string]string{"value": value, "label": label})
	}
	sort.Slice(actions, func(i, j int) bool { return actions[i]["label"] < actions[j]["label"] })
	writeJSON(w, http.StatusOK, map[string]any{"actions": actions})
}
