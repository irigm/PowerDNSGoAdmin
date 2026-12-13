package handlers

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"pdns-panel/auth"
	"pdns-panel/database"
)

// recoveryCodeCount — сколько резервных кодов выдаётся при включении 2FA.
const recoveryCodeCount = 10

// ---------------------------------------------------------------------------
// Двухфакторная аутентификация (TOTP)
// ---------------------------------------------------------------------------

// HandleTOTPStatus сообщает состояние 2FA текущего пользователя.
func (s *Server) HandleTOTPStatus(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "требуется аутентификация", nil)
		return
	}
	out := map[string]any{"enabled": false, "confirmed": false, "recovery_codes_left": 0}
	if rec, err := database.GetUserTOTP(s.db, user.ID); err == nil {
		out["confirmed"] = rec.Confirmed()
		out["enabled"] = rec.Confirmed()
	}
	left, err := database.CountUnusedRecoveryCodes(s.db, user.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out["recovery_codes_left"] = left
	writeJSON(w, http.StatusOK, out)
}

// HandleTOTPSetup создаёт новый секрет (до подтверждения 2FA не действует).
func (s *Server) HandleTOTPSetup(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "требуется аутентификация", nil)
		return
	}
	if rec, err := database.GetUserTOTP(s.db, user.ID); err == nil && rec.Confirmed() {
		writeErr(w, http.StatusConflict, "двухфакторная аутентификация уже включена", nil)
		return
	}
	if user.MustChangePassword {
		writeErr(w, http.StatusConflict, "сначала смените пароль по умолчанию", nil)
		return
	}

	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	sealed, err := s.secrets.Seal(secret)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := database.SaveUserTOTPSecret(s.db, user.ID, sealed); err != nil {
		s.fail(w, r, err)
		return
	}

	otpauth := auth.TOTPProvisioningURL("PowerDNS Admin", user.Username, secret)
	png, err := qrcode.Encode(otpauth, qrcode.Medium, 256)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"secret":      secret,
		"otpauth_url": otpauth,
		"qr_data_url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(png),
	})
}

// HandleTOTPConfirm подтверждает код и включает 2FA, выдавая резервные коды.
func (s *Server) HandleTOTPConfirm(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "требуется аутентификация", nil)
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if !decodeBody(w, r, &body) {
		return
	}

	rec, err := database.GetUserTOTP(s.db, user.ID)
	if errors.Is(err, database.ErrNotFound) {
		s.fail(w, r, errUnprocessable("сначала запросите настройку 2FA"))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if rec.Confirmed() {
		s.fail(w, r, errConflict("двухфакторная аутентификация уже включена"))
		return
	}

	secret, err := s.secrets.Open(rec.Secret)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !auth.ValidateTOTP(secret, body.Code, time.Now()) {
		s.audit(r, auditInput{Action: database.ActionTOTPEnable, Status: database.StatusFailure,
			Details: "неверный код при включении 2FA"})
		writeErr(w, http.StatusUnprocessableEntity, "неверный код, проверьте часы на устройстве",
			map[string]any{"field": "code"})
		return
	}

	if err := database.ConfirmUserTOTP(s.db, user.ID); err != nil {
		s.fail(w, r, err)
		return
	}

	codes, err := auth.GenerateRecoveryCodes(recoveryCodeCount)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	hashes := make([]string, 0, len(codes))
	for _, code := range codes {
		hashes = append(hashes, auth.HashRecoveryCode(code))
	}
	if err := database.ReplaceRecoveryCodes(s.db, user.ID, hashes); err != nil {
		s.fail(w, r, err)
		return
	}

	s.audit(r, auditInput{Action: database.ActionTOTPEnable, Details: "2FA включена"})
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codes})
}

// HandleTOTPDisable выключает 2FA после проверки пароля.
func (s *Server) HandleTOTPDisable(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "требуется аутентификация", nil)
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if !auth.CheckPassword(user.PasswordHash, body.Password) {
		s.audit(r, auditInput{Action: database.ActionTOTPDisable, Status: database.StatusFailure,
			Details: "неверный пароль при отключении 2FA"})
		writeErr(w, http.StatusForbidden, "неверный пароль", map[string]any{"field": "password"})
		return
	}
	if err := database.DeleteUserTOTP(s.db, user.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionTOTPDisable, Details: "2FA выключена"})
	w.WriteHeader(http.StatusNoContent)
}

// HandleLoginTOTP — второй шаг входа: проверка кода или резервного кода.
func (s *Server) HandleLoginTOTP(w http.ResponseWriter, r *http.Request) {
	pending, ok := auth.TOTPPendingFromRequest(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "требуется повторный вход", nil)
		return
	}
	claims, err := s.jwt.ParseTyped(pending, auth.TokenTypeTOTP)
	if err != nil {
		s.jwt.ClearAuthCookies(w)
		writeErr(w, http.StatusUnauthorized, "время ожидания кода истекло, войдите снова", nil)
		return
	}
	userID, err := claims.UserID()
	if err != nil {
		s.jwt.ClearAuthCookies(w)
		writeErr(w, http.StatusUnauthorized, "некорректный токен", nil)
		return
	}
	user, err := database.GetUserByID(s.db, userID)
	if err != nil || !user.IsActive {
		s.jwt.ClearAuthCookies(w)
		writeErr(w, http.StatusUnauthorized, "учётная запись недоступна", nil)
		return
	}

	var body struct {
		Code         string `json:"code"`
		RecoveryCode string `json:"recovery_code"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Code) == "" && strings.TrimSpace(body.RecoveryCode) == "" {
		s.fail(w, r, errBadRequest("укажите код из приложения или резервный код"))
		return
	}

	limitKey := auth.ClientIP(r) + "|totp:" + strings.ToLower(user.Username)
	if allowed, retryAfter := s.loginLimiter.Allow(limitKey); !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())+1))
		writeErr(w, http.StatusTooManyRequests, "слишком много попыток, повторите позже", nil)
		return
	}

	rec, err := database.GetUserTOTP(s.db, user.ID)
	if err != nil || !rec.Confirmed() {
		s.jwt.ClearAuthCookies(w)
		writeErr(w, http.StatusUnauthorized, "2FA не настроена, войдите снова", nil)
		return
	}

	var verified bool
	if code := strings.TrimSpace(body.Code); code != "" {
		secret, err := s.secrets.Open(rec.Secret)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		verified = auth.ValidateTOTP(secret, code, time.Now())
	} else {
		hash := auth.HashRecoveryCode(body.RecoveryCode)
		if hash == "" {
			s.fail(w, r, errUnprocessable("некорректный резервный код"))
			return
		}
		used, err := database.ConsumeRecoveryCode(s.db, user.ID, hash)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		verified = used
	}

	if !verified {
		s.audit(r, auditInput{Action: database.ActionTOTPFailed, Status: database.StatusFailure,
			UserID: &user.ID, Username: user.Username, Details: "неверный код 2FA"})
		writeErr(w, http.StatusUnauthorized, "неверный код", nil)
		return
	}

	s.loginLimiter.Reset(limitKey)
	s.jwt.ClearAuthCookies(w)
	if err := s.issueSession(w, r, user, newFamilyID()); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionLogin, UserID: &user.ID, Username: user.Username,
		Details: "вход с двухфакторной аутентификацией"})
	writeJSON(w, http.StatusOK, s.toUserDTO(user))
}

// ---------------------------------------------------------------------------
// Активные сессии
// ---------------------------------------------------------------------------

// HandleListSessions возвращает активные сессии пользователя.
func (s *Server) HandleListSessions(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "требуется аутентификация", nil)
		return
	}
	sessions, err := database.ListActiveSessions(s.db, user.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	currentFamily := auth.AuthInfoFromContext(r.Context()).FamilyID

	out := make([]map[string]any, 0, len(sessions))
	for _, session := range sessions {
		out = append(out, map[string]any{
			"family_id":  session.FamilyID,
			"created_at": session.CreatedAt,
			"expires_at": session.ExpiresAt,
			"ip":         session.IP,
			"user_agent": session.UserAgent,
			"current":    currentFamily != "" && session.FamilyID == currentFamily,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sessions":          out,
		"current_family_id": currentFamily,
	})
}

// HandleRevokeSession завершает выбранную сессию.
func (s *Server) HandleRevokeSession(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "требуется аутентификация", nil)
		return
	}
	familyID := strings.TrimSpace(urlParam(r, "familyID"))
	if familyID == "" || len(familyID) > 128 {
		s.fail(w, r, errBadRequest("некорректный идентификатор сессии"))
		return
	}
	if current := auth.AuthInfoFromContext(r.Context()).FamilyID; current != "" && current == familyID {
		s.fail(w, r, errConflict("нельзя завершить текущую сессию — используйте выход"))
		return
	}

	owned, err := database.SessionExistsInFamily(s.db, user.ID, familyID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !owned {
		s.fail(w, r, errNotFound("сессия не найдена"))
		return
	}

	revoked, err := database.RevokeFamily(s.db, familyID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionSessionRevoke,
		Details: "завершена сессия " + familyID + ", отозвано токенов: " + strconv.FormatInt(revoked, 10)})
	w.WriteHeader(http.StatusNoContent)
}

// HandleRevokeOtherSessions завершает все сессии, кроме текущей.
func (s *Server) HandleRevokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "требуется аутентификация", nil)
		return
	}
	current := auth.AuthInfoFromContext(r.Context()).FamilyID
	if current == "" {
		s.fail(w, r, errUnprocessable("операция доступна только для сессии в браузере"))
		return
	}
	revoked, err := database.RevokeOtherFamilies(s.db, user.ID, current)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, auditInput{Action: database.ActionSessionRevoke,
		Details: "завершены все прочие сессии, отозвано токенов: " + strconv.FormatInt(revoked, 10)})
	writeJSON(w, http.StatusOK, map[string]any{"revoked": revoked})
}
