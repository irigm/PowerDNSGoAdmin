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
	"pdns-panel/authz"
	"pdns-panel/database"
)

// userDTO — представление пользователя в API (без хэша пароля).
type userDTO struct {
	ID                 int64  `json:"id"`
	Username           string `json:"username"`
	Role               string `json:"role"`
	IsActive           bool   `json:"is_active"`
	MustChangePassword bool   `json:"must_change_password"`
	TOTPEnabled        bool   `json:"totp_enabled"`
	AllZones           bool   `json:"all_zones"`
	Email              string `json:"email,omitempty"`
	CreatedAt          string `json:"created_at,omitempty"`
	UpdatedAt          string `json:"updated_at,omitempty"`
}

// toUserDTO заполняет представление, включая состояние 2FA и объём прав на зоны.
func (s *Server) toUserDTO(user *database.User) userDTO {
	dto := userDTO{
		ID:                 user.ID,
		Username:           user.Username,
		Role:               user.Role,
		IsActive:           user.IsActive,
		MustChangePassword: user.MustChangePassword,
		CreatedAt:          user.CreatedAt,
		UpdatedAt:          user.UpdatedAt,
		AllZones:           user.IsAdmin(),
	}
	if user.Email != nil {
		dto.Email = *user.Email
	}
	if totpRec, err := database.GetUserTOTP(s.db, user.ID); err == nil {
		dto.TOTPEnabled = totpRec.Confirmed()
	}
	if !dto.AllZones {
		if perms, err := database.EffectivePermissions(s.db, user.ID); err == nil {
			for _, perm := range perms {
				if perm.Zone == database.ZoneAll {
					dto.AllZones = true
					break
				}
			}
		}
	}
	return dto
}

// toUserDTOFromContext заполняет DTO, используя политику текущего запроса
// (избавляет от лишнего запроса в БД для текущего пользователя).
func (s *Server) toUserDTOFromContext(r *http.Request, user *database.User) userDTO {
	dto := s.toUserDTO(user)
	if policy := authz.FromContext(r.Context()); policy != nil {
		dto.AllZones = policy.AllZones()
	}
	return dto
}

// HandleLogin выполняет вход и устанавливает куки access/refresh.
func (s *Server) HandleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	username := strings.TrimSpace(body.Username)
	if username == "" || body.Password == "" {
		writeErr(w, http.StatusBadRequest, "укажите логин и пароль", nil)
		return
	}

	// Защита от перебора: лимит на пару IP+логин.
	limitKey := auth.ClientIP(r) + "|" + strings.ToLower(username)
	if allowed, retryAfter := s.loginLimiter.Allow(limitKey); !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())+1))
		s.audit(r, auditInput{
			Action:   database.ActionLoginFailed,
			Status:   database.StatusFailure,
			Username: username,
			Details:  "превышен лимит попыток входа",
		})
		writeErr(w, http.StatusTooManyRequests, "слишком много попыток входа, повторите позже", nil)
		return
	}

	user, err := database.GetUserByUsername(s.db, username)
	switch {
	case errors.Is(err, database.ErrNotFound):
		auth.CompareDummy(body.Password)
		s.audit(r, auditInput{
			Action:   database.ActionLoginFailed,
			Status:   database.StatusFailure,
			Username: username,
			Details:  "пользователь не найден",
		})
		writeErr(w, http.StatusUnauthorized, "неверный логин или пароль", nil)
		return
	case err != nil:
		s.fail(w, r, err)
		return
	}

	if !user.IsActive {
		auth.CompareDummy(body.Password)
		s.audit(r, auditInput{
			Action:   database.ActionLoginFailed,
			Status:   database.StatusFailure,
			UserID:   &user.ID,
			Username: user.Username,
			Details:  "учётная запись отключена",
		})
		writeErr(w, http.StatusUnauthorized, "неверный логин или пароль", nil)
		return
	}

	if !auth.CheckPassword(user.PasswordHash, body.Password) {
		s.audit(r, auditInput{
			Action:   database.ActionLoginFailed,
			Status:   database.StatusFailure,
			UserID:   &user.ID,
			Username: user.Username,
			Details:  "неверный пароль",
		})
		writeErr(w, http.StatusUnauthorized, "неверный логин или пароль", nil)
		return
	}

	// Второй фактор: вместо сессии выдаём короткоживущую куку ожидания кода.
	if totpRec, err := database.GetUserTOTP(s.db, user.ID); err == nil && totpRec.Confirmed() {
		pending, err := s.jwt.IssueTOTPPending(user.ID, user.Username)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		s.jwt.SetTOTPPendingCookie(w, pending)
		writeJSON(w, http.StatusOK, map[string]any{"totp_required": true})
		return
	}

	s.loginLimiter.Reset(limitKey)
	s.notifyLoginNewIP(r, user)
	if err := s.issueSession(w, r, user, newFamilyID()); err != nil {
		s.fail(w, r, err)
		return
	}

	s.audit(r, auditInput{
		Action:   database.ActionLogin,
		UserID:   &user.ID,
		Username: user.Username,
	})
	writeJSON(w, http.StatusOK, s.toUserDTOFromContext(r, user))
}

// HandleRefresh выполняет ротацию refresh-токена с reuse-detection.
func (s *Server) HandleRefresh(w http.ResponseWriter, r *http.Request) {
	token, ok := auth.RefreshCookie(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "требуется аутентификация", nil)
		return
	}
	claims, err := s.jwt.ParseTyped(token, auth.TokenTypeRefresh)
	if err != nil || claims.FamilyID == "" {
		s.jwt.ClearAuthCookies(w)
		writeErr(w, http.StatusUnauthorized, "сессия истекла", nil)
		return
	}

	rec, err := database.GetRefreshTokenByHash(s.db, auth.HashToken(token))
	if errors.Is(err, database.ErrNotFound) {
		s.jwt.ClearAuthCookies(w)
		writeErr(w, http.StatusUnauthorized, "сессия истекла", nil)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}

	if rec.Revoked() {
		// Повторное использование отозванного токена — компрометация цепочки.
		revoked, _ := database.RevokeFamily(s.db, rec.FamilyID)
		s.audit(r, auditInput{
			Action:   database.ActionRefreshReuse,
			Status:   database.StatusFailure,
			UserID:   &rec.UserID,
			Username: claims.Username,
			Details:  fmt.Sprintf("повторное использование отозванного refresh-токена, отозвано токенов семьи: %d", revoked),
		})
		s.jwt.ClearAuthCookies(w)
		writeErr(w, http.StatusUnauthorized, "сессия недействительна", nil)
		return
	}

	if rec.Expired(time.Now()) {
		_ = database.RevokeRefreshToken(s.db, rec.ID)
		s.jwt.ClearAuthCookies(w)
		writeErr(w, http.StatusUnauthorized, "сессия истекла", nil)
		return
	}

	user, err := database.GetUserByID(s.db, rec.UserID)
	if errors.Is(err, database.ErrNotFound) || (err == nil && !user.IsActive) {
		_, _ = database.RevokeFamily(s.db, rec.FamilyID)
		s.jwt.ClearAuthCookies(w)
		writeErr(w, http.StatusUnauthorized, "учётная запись недоступна", nil)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}

	if err := database.RevokeRefreshToken(s.db, rec.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.issueSession(w, r, user, rec.FamilyID); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s.toUserDTO(user))
}

// HandleLogout отзывает refresh-токен и очищает куки.
func (s *Server) HandleLogout(w http.ResponseWriter, r *http.Request) {
	var username string
	var userID *int64
	if u := currentUser(r); u != nil {
		username = u.Username
		id := u.ID
		userID = &id
	} else if cookie, ok := auth.RefreshCookie(r); ok {
		if claims, err := s.jwt.ParseTyped(cookie, auth.TokenTypeRefresh); err == nil {
			username = claims.Username
		}
	}

	if cookie, ok := auth.RefreshCookie(r); ok {
		if rec, err := database.GetRefreshTokenByHash(s.db, auth.HashToken(cookie)); err == nil {
			_ = database.RevokeRefreshToken(s.db, rec.ID)
			if userID == nil {
				id := rec.UserID
				userID = &id
			}
		}
	}

	s.jwt.ClearAuthCookies(w)
	s.audit(r, auditInput{
		Action:   database.ActionLogout,
		UserID:   userID,
		Username: username,
	})
	w.WriteHeader(http.StatusNoContent)
}

// HandleMe возвращает текущего пользователя.
func (s *Server) HandleMe(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "требуется аутентификация", nil)
		return
	}
	writeJSON(w, http.StatusOK, s.toUserDTOFromContext(r, user))
}

// HandleChangePassword меняет пароль текущего пользователя.
func (s *Server) HandleChangePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "требуется аутентификация", nil)
		return
	}
	if !auth.CheckPassword(user.PasswordHash, body.CurrentPassword) {
		s.audit(r, auditInput{
			Action:  database.ActionUserUpdate,
			Status:  database.StatusFailure,
			Details: "неверный текущий пароль при смене пароля",
		})
		writeErr(w, http.StatusBadRequest, "текущий пароль неверен", map[string]any{"field": "current_password"})
		return
	}
	if body.CurrentPassword == body.NewPassword {
		writeErr(w, http.StatusBadRequest, "новый пароль должен отличаться от текущего", map[string]any{"field": "new_password"})
		return
	}
	hash, err := auth.HashPassword(body.NewPassword)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error(), map[string]any{"field": "new_password"})
		return
	}
	mustChange := false
	if _, err := database.UpdateUser(s.db, user.ID, database.UserPatch{
		PasswordHash:       &hash,
		MustChangePassword: &mustChange,
	}); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, auditInput{
		Action:  database.ActionUserUpdate,
		Details: "смена собственного пароля",
	})
	w.WriteHeader(http.StatusNoContent)
}

// HandleUpdateProfile обновляет собственный e-mail пользователя.
func (s *Server) HandleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "требуется аутентификация", nil)
		return
	}
	var body struct {
		Email *string `json:"email"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.Email == nil {
		s.fail(w, r, errBadRequest("не передано поле email"))
		return
	}
	email := strings.TrimSpace(*body.Email)
	if email != "" && !validEmail(email) {
		writeErr(w, http.StatusUnprocessableEntity, "некорректный e-mail адрес", map[string]any{"field": "email"})
		return
	}
	updated, err := database.UpdateUser(s.db, user.ID, database.UserPatch{Email: &email})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionUserUpdate, Details: "смена собственного e-mail"})
	writeJSON(w, http.StatusOK, s.toUserDTO(updated))
}

// issueSession выпускает пару токенов, сохраняет refresh-хэш и ставит куки.
func (s *Server) issueSession(w http.ResponseWriter, r *http.Request, user *database.User, familyID string) error {
	accessToken, err := s.jwt.IssueAccess(user.ID, user.Username, user.Role, familyID)
	if err != nil {
		return err
	}
	refreshToken, err := s.jwt.IssueRefresh(user.ID, user.Username, user.Role, familyID)
	if err != nil {
		return err
	}
	if err := database.StoreRefreshToken(s.db, user.ID, auth.HashToken(refreshToken), familyID,
		time.Now().Add(s.cfg.RefreshTTL()), auth.ClientIP(r), r.UserAgent()); err != nil {
		return err
	}
	s.jwt.SetAuthCookies(w, accessToken, refreshToken)
	return nil
}

func newFamilyID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("fam-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}
