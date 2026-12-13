// Package notify отправляет почтовые уведомления панели через SMTP
// (только стандартная библиотека, без внешних зависимостей).
package notify

import (
	"crypto/tls"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"sync"
	"time"

	"pdns-panel/config"
)

// Message — письмо.
type Message struct {
	To      string
	Subject string
	Body    string
}

// Mailer отправляет письма синхронно и через ограниченную очередь.
type Mailer struct {
	cfg     config.SMTP
	log     *slog.Logger
	queue   chan Message
	done    chan struct{}
	once    sync.Once
	enabled bool
}

// NewMailer создаёт отправителя. Если SMTP выключен, методы становятся no-op.
func NewMailer(cfg config.SMTP, log *slog.Logger) *Mailer {
	m := &Mailer{
		cfg:     cfg,
		log:     log,
		enabled: cfg.Enabled && strings.TrimSpace(cfg.Host) != "" && strings.TrimSpace(cfg.From) != "",
	}
	if m.enabled {
		m.queue = make(chan Message, 32)
		m.done = make(chan struct{})
		go m.worker()
	}
	return m
}

// Enabled сообщает, настроена ли отправка.
func (m *Mailer) Enabled() bool { return m != nil && m.enabled }

// Enqueue ставит письмо в очередь. Никогда не блокирует вызывающий код:
// при переполнении очереди письмо отбрасывается с предупреждением в лог.
func (m *Mailer) Enqueue(msg Message) {
	if !m.Enabled() || strings.TrimSpace(msg.To) == "" {
		return
	}
	select {
	case m.queue <- msg:
	default:
		m.log.Warn("mail queue is full, notification dropped", "to", msg.To, "subject", msg.Subject)
	}
}

// Close останавливает обработчик очереди.
func (m *Mailer) Close() {
	if !m.Enabled() {
		return
	}
	m.once.Do(func() { close(m.done) })
}

func (m *Mailer) worker() {
	for {
		select {
		case <-m.done:
			return
		case msg := <-m.queue:
			if err := m.Send(msg); err != nil {
				m.log.Warn("send mail failed", "to", msg.To, "error", err.Error())
			}
		}
	}
}

// Send отправляет письмо синхронно.
func (m *Mailer) Send(msg Message) error {
	if !m.Enabled() {
		return fmt.Errorf("notify: SMTP не настроен")
	}
	to := strings.TrimSpace(msg.To)
	if to == "" {
		return fmt.Errorf("notify: не указан получатель")
	}

	host := m.cfg.Host
	addr := net.JoinHostPort(host, fmt.Sprintf("%d", m.cfg.Port))
	tlsConfig := &tls.Config{
		ServerName:         host,
		InsecureSkipVerify: m.cfg.InsecureSkipVerify,
	}
	timeout := time.Duration(m.cfg.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	dialer := &net.Dialer{Timeout: timeout}

	var conn net.Conn
	var err error
	if m.cfg.TLS == "tls" {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsConfig)
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("notify: dial %s: %w", addr, err)
	}
	_ = conn.SetDeadline(time.Now().Add(timeout))
	defer func() { _ = conn.Close() }()

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return fmt.Errorf("notify: smtp handshake: %w", err)
	}
	defer func() { _ = client.Close() }()

	if m.cfg.TLS == "starttls" {
		if err := client.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("notify: starttls: %w", err)
		}
	}
	if m.cfg.Username != "" {
		auth := smtp.PlainAuth("", m.cfg.Username, m.cfg.Password, host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("notify: auth: %w", err)
		}
	}
	if err := client.Mail(m.cfg.From); err != nil {
		return fmt.Errorf("notify: mail from: %w", err)
	}
	if err := client.Rcpt(to); err != nil {
		return fmt.Errorf("notify: rcpt to: %w", err)
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("notify: data: %w", err)
	}
	if _, err := writer.Write([]byte(m.buildMessage(to, msg))); err != nil {
		_ = writer.Close()
		return fmt.Errorf("notify: write: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("notify: close: %w", err)
	}
	return client.Quit()
}

// buildMessage собирает RFC 5322 письмо с UTF-8 заголовками.
func (m *Mailer) buildMessage(to string, msg Message) string {
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\n", m.cfg.From)
	fmt.Fprintf(&b, "To: %s\r\n", to)
	fmt.Fprintf(&b, "Subject: %s\r\n", encodeHeader(msg.Subject))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	fmt.Fprintf(&b, "Message-ID: <%d.%d@pdns-panel>\r\n", time.Now().UnixNano(), time.Now().Unix())
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n")
	b.WriteString("\r\n")
	b.WriteString(msg.Body)
	return b.String()
}

// encodeHeader кодирует не-ASCII заголовки по RFC 2047.
func encodeHeader(value string) string {
	for _, r := range value {
		if r > 127 {
			return mime.QEncoding.Encode("utf-8", value)
		}
	}
	return value
}
