package notify

import (
	"fmt"
	"strings"
	"time"
)

// Event описывает повод для письма.
type Event struct {
	PanelURL  string
	Username  string
	IP        string
	UserAgent string
	Details   string
}

// LoginNewIP — уведомление о входе с нового адреса.
func LoginNewIP(e Event) Message {
	subject := "PowerDNS Admin: вход с нового IP-адреса"
	body := fmt.Sprintf(`Здравствуйте, %s!

Зафиксирован вход в панель управления PowerDNS с нового IP-адреса.

  Аккаунт:    %s
  IP-адрес:   %s
  Устройство: %s
  Время (UTC): %s

Если это были не вы — немедленно смените пароль и завершите все сессии
в разделе «Профиль».

%s
`, e.Username, e.Username, valueOr(e.IP, "неизвестен"), valueOr(e.UserAgent, "неизвестно"),
		time.Now().UTC().Format(time.RFC3339), panelLine(e.PanelURL))
	return Message{Subject: subject, Body: body}
}

// PasswordReset — уведомление о сбросе пароля администратором.
func PasswordReset(e Event) Message {
	subject := "PowerDNS Admin: пароль изменён администратором"
	body := fmt.Sprintf(`Здравствуйте, %s!

Администратор панели сбросил ваш пароль.

  Аккаунт: %s
  Время (UTC): %s
%s
При следующем входе панель потребует сменить пароль.
Если вы не ожидали этого — свяжитесь с администратором.

%s
`, e.Username, e.Username, time.Now().UTC().Format(time.RFC3339),
		detailLine(e.Details), panelLine(e.PanelURL))
	return Message{Subject: subject, Body: body}
}

// UserCreated — приветственное письмо новому пользователю.
func UserCreated(e Event) Message {
	subject := "PowerDNS Admin: учётная запись создана"
	body := fmt.Sprintf(`Здравствуйте!

Для вас создана учётная запись в панели управления PowerDNS.

  Логин: %s
  Время (UTC): %s
%s
Пароль сообщает администратор. При первом входе панель попросит его сменить.

%s
`, e.Username, time.Now().UTC().Format(time.RFC3339),
		detailLine(e.Details), panelLine(e.PanelURL))
	return Message{Subject: subject, Body: body}
}

// Test — проверочное письмо.
func Test(e Event) Message {
	subject := "PowerDNS Admin: проверка SMTP"
	body := fmt.Sprintf(`Это проверочное письмо от панели управления PowerDNS.

Если вы его получили, настройки SMTP корректны.

  Время (UTC): %s
%s
`, time.Now().UTC().Format(time.RFC3339), panelLine(e.PanelURL))
	return Message{Subject: subject, Body: body}
}

func valueOr(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func detailLine(details string) string {
	if strings.TrimSpace(details) == "" {
		return ""
	}
	return fmt.Sprintf("  Комментарий: %s\n", details)
}

func panelLine(url string) string {
	if strings.TrimSpace(url) == "" {
		return ""
	}
	return "Панель: " + strings.TrimRight(url, "/") + "\n"
}
