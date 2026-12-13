package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"pdns-panel/auth"
	"pdns-panel/database"
)

// apiTokenPrefix — префикс токена, чтобы его было легко узнать в логах.
const apiTokenPrefix = "pdnsp_"

var apiTokenScopes = map[string]bool{"read": true, "write": true, "admin": true}

// HandleListAPITokens возвращает токены автоматизации.
func (s *Server) HandleListAPITokens(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "требуется аутентификация", nil)
		return
	}
	tokens, err := database.ListAPITokens(s.db, user.ID, user.IsAdmin())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(tokens))
	for _, token := range tokens {
		out = append(out, map[string]any{
			"id":           token.ID,
			"name":         token.Name,
			"scopes":       token.Scopes,
			"expires_at":   token.ExpiresAt,
			"last_used_at": token.LastUsedAt,
			"created_at":   token.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// HandleCreateAPIToken создаёт токен; значение показывается один раз.
func (s *Server) HandleCreateAPIToken(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "требуется аутентификация", nil)
		return
	}
	var body struct {
		Name          string `json:"name"`
		Scopes        string `json:"scopes"`
		ExpiresInDays int    `json:"expires_in_days"`
	}
	if !decodeBody(w, r, &body) {
		return
	}

	name := strings.TrimSpace(body.Name)
	if name == "" || len(name) > 64 {
		writeErr(w, http.StatusUnprocessableEntity, "имя токена: от 1 до 64 символов",
			map[string]any{"field": "name"})
		return
	}
	scopes := strings.ToLower(strings.TrimSpace(body.Scopes))
	if scopes == "" {
		scopes = "read"
	}
	for _, scope := range strings.Split(scopes, ",") {
		scope = strings.TrimSpace(scope)
		if !apiTokenScopes[scope] {
			writeErr(w, http.StatusUnprocessableEntity,
				"область доступа должна быть read, write или admin", map[string]any{"field": "scopes"})
			return
		}
	}
	if body.ExpiresInDays < 0 || body.ExpiresInDays > 3650 {
		writeErr(w, http.StatusUnprocessableEntity, "срок действия: от 0 до 3650 дней",
			map[string]any{"field": "expires_in_days"})
		return
	}

	raw, err := randomToken(32)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	plain := apiTokenPrefix + raw

	record := database.APIToken{
		UserID:    user.ID,
		Name:      name,
		TokenHash: auth.HashToken(plain),
		Scopes:    strings.ReplaceAll(scopes, " ", ""),
	}
	if body.ExpiresInDays > 0 {
		expires := time.Now().AddDate(0, 0, body.ExpiresInDays).UTC().Format(time.RFC3339)
		record.ExpiresAt = &expires
	}

	created, err := database.CreateAPIToken(s.db, record)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	// В аудит попадают только имя и области доступа, не значение токена.
	s.audit(r, auditInput{Action: database.ActionAPITokenCreate,
		Details: fmt.Sprintf("токен %q, области: %s, пользователь %s", created.Name, created.Scopes, user.Username)})

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":           created.ID,
		"name":         created.Name,
		"scopes":       created.Scopes,
		"expires_at":   created.ExpiresAt,
		"last_used_at": created.LastUsedAt,
		"created_at":   created.CreatedAt,
		"token":        plain,
	})
}

// HandleDeleteAPIToken удаляет токен.
func (s *Server) HandleDeleteAPIToken(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "требуется аутентификация", nil)
		return
	}
	id, err := strconv.ParseInt(strings.TrimSpace(urlParam(r, "id")), 10, 64)
	if err != nil || id <= 0 {
		s.fail(w, r, errBadRequest("некорректный идентификатор токена"))
		return
	}
	token, err := database.GetAPIToken(s.db, id)
	if errors.Is(err, database.ErrNotFound) {
		s.fail(w, r, errNotFound("токен не найден"))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if token.UserID != user.ID && !user.IsAdmin() {
		s.fail(w, r, errStatus(http.StatusForbidden, "нельзя удалить чужой токен", nil))
		return
	}

	if err := database.DeleteAPIToken(s.db, id); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionAPITokenDelete, Details: "токен " + token.Name})
	w.WriteHeader(http.StatusNoContent)
}

// randomToken возвращает n случайных байт в hex.
func randomToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("handlers: random token: %w", err)
	}
	return hex.EncodeToString(buf), nil
}
