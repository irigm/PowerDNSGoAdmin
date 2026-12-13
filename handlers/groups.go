package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"pdns-panel/database"
)

// ---------------------------------------------------------------------------
// Группы и права на зоны (per-zone ACL)
// ---------------------------------------------------------------------------

type groupBody struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// parseZonePermissions нормализует и проверяет список прав.
func parseZonePermissions(input []database.ZonePermission) ([]database.ZonePermission, error) {
	out := make([]database.ZonePermission, 0, len(input))
	seen := map[string]bool{}
	for _, item := range input {
		perm, ok := database.NormalizeZonePermission(item.Zone, item.Permission)
		if !ok {
			return nil, errUnprocessable("право должно содержать зону (или «*») и уровень read/write")
		}
		key := perm.Zone + "|" + perm.Permission
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, perm)
	}
	return out, nil
}

// HandleListGroups возвращает группы с участниками и правами.
func (s *Server) HandleListGroups(w http.ResponseWriter, r *http.Request) {
	groups, err := database.ListGroups(s.db)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, groups)
}

// HandleCreateGroup создаёт группу.
func (s *Server) HandleCreateGroup(w http.ResponseWriter, r *http.Request) {
	var body groupBody
	if !decodeBody(w, r, &body) {
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || len(name) > 64 {
		s.fail(w, r, errUnprocessable("имя группы: от 1 до 64 символов"))
		return
	}
	group, err := database.CreateGroup(s.db, name, body.Description)
	if errors.Is(err, database.ErrConflict) {
		s.fail(w, r, errConflict("группа с таким именем уже существует"))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionGroupCreate, Details: name})
	writeJSON(w, http.StatusCreated, group)
}

// HandleUpdateGroup изменяет группу.
func (s *Server) HandleUpdateGroup(w http.ResponseWriter, r *http.Request) {
	id, err := groupIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var body groupBody
	if !decodeBody(w, r, &body) {
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || len(name) > 64 {
		s.fail(w, r, errUnprocessable("имя группы: от 1 до 64 символов"))
		return
	}
	group, err := database.UpdateGroup(s.db, id, name, body.Description)
	if errors.Is(err, database.ErrConflict) {
		s.fail(w, r, errConflict("группа с таким именем уже существует"))
		return
	}
	if errors.Is(err, database.ErrNotFound) {
		s.fail(w, r, errNotFound("группа не найдена"))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionGroupUpdate, Details: name})
	writeJSON(w, http.StatusOK, group)
}

// HandleDeleteGroup удаляет группу.
func (s *Server) HandleDeleteGroup(w http.ResponseWriter, r *http.Request) {
	id, err := groupIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	group, err := database.GetGroup(s.db, id)
	if errors.Is(err, database.ErrNotFound) {
		s.fail(w, r, errNotFound("группа не найдена"))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := database.DeleteGroup(s.db, id); err != nil {
		if errors.Is(err, database.ErrNotFound) {
			s.fail(w, r, errNotFound("группа не найдена"))
			return
		}
		s.fail(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionGroupDelete, Details: group.Name})
	w.WriteHeader(http.StatusNoContent)
}

// HandleSetGroupMembers заменяет состав группы.
func (s *Server) HandleSetGroupMembers(w http.ResponseWriter, r *http.Request) {
	id, err := groupIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	group, err := database.GetGroup(s.db, id)
	if errors.Is(err, database.ErrNotFound) {
		s.fail(w, r, errNotFound("группа не найдена"))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var body struct {
		UserIDs []int64 `json:"user_ids"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	// Проверяем существование пользователей.
	for _, userID := range body.UserIDs {
		if _, err := database.GetUserByID(s.db, userID); err != nil {
			s.fail(w, r, errUnprocessable("пользователь "+strconv.FormatInt(userID, 10)+" не найден"))
			return
		}
	}
	if err := database.SetGroupMembers(s.db, id, body.UserIDs); err != nil {
		s.fail(w, r, err)
		return
	}
	updated, err := database.GetGroup(s.db, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionGroupMembers,
		Details: group.Name + ": участников " + strconv.Itoa(len(updated.Members))})
	writeJSON(w, http.StatusOK, updated)
}

// HandleSetGroupPermissions заменяет права группы.
func (s *Server) HandleSetGroupPermissions(w http.ResponseWriter, r *http.Request) {
	id, err := groupIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	group, err := database.GetGroup(s.db, id)
	if errors.Is(err, database.ErrNotFound) {
		s.fail(w, r, errNotFound("группа не найдена"))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var body struct {
		Permissions []database.ZonePermission `json:"permissions"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	perms, err := parseZonePermissions(body.Permissions)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := database.SetGroupPermissions(s.db, id, perms); err != nil {
		s.fail(w, r, err)
		return
	}
	updated, err := database.GetGroup(s.db, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, auditInput{
		Action:   database.ActionPermissionSet,
		OldValue: group.Permissions,
		NewValue: updated.Permissions,
		Details:  "группа " + group.Name,
	})
	writeJSON(w, http.StatusOK, updated)
}

// HandleGetUserPermissions возвращает личные и эффективные права пользователя.
func (s *Server) HandleGetUserPermissions(w http.ResponseWriter, r *http.Request) {
	id, err := userIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if _, err := database.GetUserByID(s.db, id); err != nil {
		if errors.Is(err, database.ErrNotFound) {
			s.fail(w, r, errNotFound("пользователь не найден"))
			return
		}
		s.fail(w, r, err)
		return
	}
	personal, err := database.ListUserPermissions(s.db, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	effective, err := database.ListUserEffectivePermissions(s.db, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"permissions": personal,
		"effective":   effective,
	})
}

// HandleSetUserPermissions заменяет личные права пользователя.
func (s *Server) HandleSetUserPermissions(w http.ResponseWriter, r *http.Request) {
	id, err := userIDFromURL(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	user, err := database.GetUserByID(s.db, id)
	if errors.Is(err, database.ErrNotFound) {
		s.fail(w, r, errNotFound("пользователь не найден"))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var body struct {
		Permissions []database.ZonePermission `json:"permissions"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	perms, err := parseZonePermissions(body.Permissions)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	before, err := database.ListUserPermissions(s.db, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := database.SetUserPermissions(s.db, id, perms); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, auditInput{
		Action:   database.ActionPermissionSet,
		OldValue: before,
		NewValue: perms,
		Details:  "пользователь " + user.Username,
	})
	writeJSON(w, http.StatusOK, map[string]any{"permissions": perms})
}

func groupIDFromURL(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(urlParam(r, "id")), 10, 64)
	if err != nil || id <= 0 {
		return 0, errBadRequest("некорректный идентификатор группы")
	}
	return id, nil
}
