package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"pdns-panel/auth"
	"pdns-panel/database"
)

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9._-]{3,64}$`)

// HandleListUsers возвращает всех пользователей (только admin).
func (s *Server) HandleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := database.ListUsers(s.db)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]userDTO, 0, len(users))
	for i := range users {
		out = append(out, s.toUserDTO(&users[i]))
	}
	writeJSON(w, http.StatusOK, out)
}

// HandleCreateUser создаёт пользователя (только admin).
func (s *Server) HandleCreateUser(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Role     string `json:"role"`
		Email    string `json:"email"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	username := strings.TrimSpace(body.Username)
	if !usernamePattern.MatchString(username) {
		writeErr(w, http.StatusUnprocessableEntity,
			"логин должен содержать 3–64 символа: латиница, цифры, точка, дефис или подчёркивание",
			map[string]any{"field": "username"})
		return
	}
	role := strings.TrimSpace(body.Role)
	if role == "" {
		role = database.RoleUser
	}
	if !database.ValidRole(role) {
		writeErr(w, http.StatusUnprocessableEntity, "роль должна быть admin или user", map[string]any{"field": "role"})
		return
	}
	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error(), map[string]any{"field": "password"})
		return
	}

	email := strings.TrimSpace(body.Email)
	if email != "" && !validEmail(email) {
		writeErr(w, http.StatusUnprocessableEntity, "некорректный e-mail адрес", map[string]any{"field": "email"})
		return
	}

	user, err := database.CreateUser(s.db, username, hash, role, email)
	if errors.Is(err, database.ErrConflict) {
		writeErr(w, http.StatusConflict, "пользователь с таким логином уже существует", nil)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.audit(r, auditInput{
		Action:   database.ActionUserCreate,
		Username: currentUsername(r),
		Details:  "создан пользователь " + user.Username + " с ролью " + user.Role,
	})
	s.notifyUserCreated(r, user, "учётная запись создана администратором "+currentUsername(r))
	writeJSON(w, http.StatusCreated, s.toUserDTO(user))
}

// HandleUpdateUser обновляет роль, активность или пароль (только admin).
func (s *Server) HandleUpdateUser(w http.ResponseWriter, r *http.Request) {
	id, err := userIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var body struct {
		Role     *string `json:"role"`
		IsActive *bool   `json:"is_active"`
		Password *string `json:"password"`
		Email    *string `json:"email"`
	}
	if !decodeBody(w, r, &body) {
		return
	}

	target, err := database.GetUserByID(s.db, id)
	if errors.Is(err, database.ErrNotFound) {
		s.fail(w, r, errNotFound("пользователь не найден"))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	actor := currentUser(r)

	if body.Role != nil && !database.ValidRole(strings.TrimSpace(*body.Role)) {
		writeErr(w, http.StatusUnprocessableEntity, "роль должна быть admin или user", map[string]any{"field": "role"})
		return
	}

	// Защита от потери доступа: последний активный администратор не может
	// быть понижен или отключён.
	if actor != nil && actor.ID == target.ID {
		if body.Role != nil && strings.TrimSpace(*body.Role) != database.RoleAdmin {
			s.fail(w, r, errConflict("нельзя понизить собственную роль"))
			return
		}
		if body.IsActive != nil && !*body.IsActive {
			s.fail(w, r, errConflict("нельзя отключить собственную учётную запись"))
			return
		}
	}
	if target.IsAdmin() && target.IsActive {
		losesAdmin := (body.Role != nil && strings.TrimSpace(*body.Role) != database.RoleAdmin) ||
			(body.IsActive != nil && !*body.IsActive)
		if losesAdmin {
			admins, err := database.CountActiveAdmins(s.db)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			if admins <= 1 {
				s.fail(w, r, errConflict("нельзя понизить или отключить последнего активного администратора"))
				return
			}
		}
	}

	patch := database.UserPatch{}
	if body.Email != nil {
		email := strings.TrimSpace(*body.Email)
		if email != "" && !validEmail(email) {
			writeErr(w, http.StatusUnprocessableEntity, "некорректный e-mail адрес", map[string]any{"field": "email"})
			return
		}
		patch.Email = &email
	}
	if body.Role != nil {
		role := strings.TrimSpace(*body.Role)
		patch.Role = &role
	}
	if body.IsActive != nil {
		patch.IsActive = body.IsActive
	}

	var passwordReset bool
	if body.Password != nil {
		hash, err := auth.HashPassword(*body.Password)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, err.Error(), map[string]any{"field": "password"})
			return
		}
		mustChange := true
		patch.PasswordHash = &hash
		patch.MustChangePassword = &mustChange
		passwordReset = true
	}

	if patch.Role == nil && patch.IsActive == nil && patch.PasswordHash == nil && patch.Email == nil {
		writeErr(w, http.StatusBadRequest, "не передано ни одного изменяемого поля", nil)
		return
	}

	updated, err := database.UpdateUser(s.db, target.ID, patch)
	if errors.Is(err, database.ErrNotFound) {
		s.fail(w, r, errNotFound("пользователь не найден"))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}

	// Сброс пароля или отключение учётной записи разрывает все сессии.
	if passwordReset || (body.IsActive != nil && !*body.IsActive) {
		if err := database.RevokeAllForUser(s.db, updated.ID); err != nil {
			s.log.Error("revoke user sessions", "error", err.Error(), "user_id", updated.ID)
		}
	}

	if passwordReset {
		s.audit(r, auditInput{
			Action:   database.ActionUserResetPassword,
			Username: currentUsername(r),
			Details:  "сброшен пароль пользователя " + updated.Username + " (требуется смена при входе)",
		})
		s.notifyPasswordReset(r, updated, "пароль сброшен администратором "+currentUsername(r))
	}
	if body.Role != nil || body.IsActive != nil || body.Email != nil {
		s.audit(r, auditInput{
			Action:   database.ActionUserUpdate,
			Username: currentUsername(r),
			Details: fmt.Sprintf("пользователь %s: роль=%s, активен=%t",
				updated.Username, updated.Role, updated.IsActive),
		})
	}
	writeJSON(w, http.StatusOK, s.toUserDTO(updated))
}

// HandleDeleteUser удаляет пользователя (только admin).
func (s *Server) HandleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := userIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	target, err := database.GetUserByID(s.db, id)
	if errors.Is(err, database.ErrNotFound) {
		s.fail(w, r, errNotFound("пользователь не найден"))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if actor := currentUser(r); actor != nil && actor.ID == target.ID {
		s.fail(w, r, errConflict("нельзя удалить собственную учётную запись"))
		return
	}
	if target.IsAdmin() && target.IsActive {
		admins, err := database.CountActiveAdmins(s.db)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if admins <= 1 {
			s.fail(w, r, errConflict("нельзя удалить последнего активного администратора"))
			return
		}
	}

	if err := database.DeleteUser(s.db, target.ID); err != nil {
		if errors.Is(err, database.ErrNotFound) {
			s.fail(w, r, errNotFound("пользователь не найден"))
			return
		}
		s.fail(w, r, err)
		return
	}

	s.audit(r, auditInput{
		Action:   database.ActionUserDelete,
		Username: currentUsername(r),
		Details:  "удалён пользователь " + target.Username,
	})
	w.WriteHeader(http.StatusNoContent)
}

func userIDFromURL(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(chi.URLParam(r, "userID"))
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errBadRequest("некорректный идентификатор пользователя")
	}
	return id, nil
}

func currentUsername(r *http.Request) string {
	if u := currentUser(r); u != nil {
		return u.Username
	}
	return "-"
}
