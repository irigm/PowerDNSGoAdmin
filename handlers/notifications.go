package handlers

import (
	"net/http"
	"net/mail"
	"strings"

	"pdns-panel/auth"
	"pdns-panel/database"
	"pdns-panel/notify"
)

// HandleNotificationTest отправляет проверочное письмо.
func (s *Server) HandleNotificationTest(w http.ResponseWriter, r *http.Request) {
	if !s.mailer.Enabled() {
		writeErr(w, http.StatusNotImplemented,
			"SMTP не настроен: заполните секцию smtp в config.json и перезапустите панель", nil)
		return
	}
	var body struct {
		To string `json:"to"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	to := strings.TrimSpace(body.To)
	if _, err := mail.ParseAddress(to); err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "некорректный e-mail адрес",
			map[string]any{"field": "to"})
		return
	}

	message := notify.Test(s.mailEvent(notify.Event{Username: currentUsername(r)}))
	message.To = to
	if err := s.mailer.Send(message); err != nil {
		s.audit(r, auditInput{Action: database.ActionNotifySent, Status: database.StatusFailure,
			Details: "тестовое письмо на " + to + ": " + err.Error()})
		writeErr(w, http.StatusBadGateway, "не удалось отправить письмо: "+err.Error(), nil)
		return
	}
	s.audit(r, auditInput{Action: database.ActionNotifySent, Details: "тестовое письмо на " + to})
	writeJSON(w, http.StatusAccepted, map[string]any{"sent": true, "to": to})
}

// mailEvent дополняет событие общими полями (ссылка на панель).
func (s *Server) mailEvent(event notify.Event) notify.Event {
	if strings.TrimSpace(event.PanelURL) == "" {
		event.PanelURL = s.panelURL()
	}
	return event
}

// panelURL возвращает публичный адрес панели для писем.
func (s *Server) panelURL() string {
	if url := strings.TrimSpace(s.cfg.PublicURL); url != "" {
		return url
	}
	return ""
}

// notifyLoginNewIP отправляет предупреждение о входе с нового адреса.
// Вызывается до создания сессии, поэтому текущий IP ещё не сохранён в БД.
func (s *Server) notifyLoginNewIP(r *http.Request, user *database.User) {
	if !s.mailer.Enabled() || !s.cfg.SMTP.NotifyOnLoginNewIP {
		return
	}
	email := userEmail(user)
	if email == "" {
		return
	}
	ip := auth.ClientIP(r)
	known, err := database.IsKnownLoginIP(s.db, user.ID, ip)
	if err != nil {
		s.log.Warn("check known login ip", "error", err.Error())
		return
	}
	if known {
		return
	}
	message := notify.LoginNewIP(s.mailEvent(notify.Event{
		Username:  user.Username,
		IP:        ip,
		UserAgent: r.UserAgent(),
	}))
	message.To = email
	s.mailer.Enqueue(message)
}

// notifyPasswordReset сообщает пользователю о сбросе пароля.
func (s *Server) notifyPasswordReset(r *http.Request, user *database.User, details string) {
	if !s.mailer.Enabled() || !s.cfg.SMTP.NotifyOnPasswordReset {
		return
	}
	email := userEmail(user)
	if email == "" {
		return
	}
	message := notify.PasswordReset(s.mailEvent(notify.Event{
		Username: user.Username,
		Details:  details,
	}))
	message.To = email
	s.mailer.Enqueue(message)
}

// notifyUserCreated сообщает о создании учётной записи.
func (s *Server) notifyUserCreated(r *http.Request, user *database.User, details string) {
	if !s.mailer.Enabled() || !s.cfg.SMTP.NotifyOnUserCreated {
		return
	}
	email := userEmail(user)
	if email == "" {
		return
	}
	message := notify.UserCreated(s.mailEvent(notify.Event{
		Username: user.Username,
		Details:  details,
	}))
	message.To = email
	s.mailer.Enqueue(message)
}

// userEmail возвращает адрес пользователя, если он задан.
func userEmail(user *database.User) string {
	if user == nil || user.Email == nil {
		return ""
	}
	return strings.TrimSpace(*user.Email)
}

// validEmail проверяет адрес.
func validEmail(value string) bool {
	_, err := mail.ParseAddress(value)
	return err == nil
}
