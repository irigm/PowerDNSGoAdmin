package notify

import (
	"bufio"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"pdns-panel/config"
)

// fakeSMTP — минимальный SMTP-сервер для тестов.
type fakeSMTP struct {
	mu       sync.Mutex
	messages []string
	authOK   bool
}

func (f *fakeSMTP) start(t *testing.T) (string, func()) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go f.handle(conn)
		}
	}()
	return listener.Addr().String(), func() {
		_ = listener.Close()
		<-done
	}
}

func (f *fakeSMTP) handle(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	writer := bufio.NewWriter(conn)
	write := func(line string) {
		_, _ = writer.WriteString(line + "\r\n")
		_ = writer.Flush()
	}

	write("220 fake.local ESMTP")
	var data strings.Builder
	inData := false

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")

		if inData {
			if line == "." {
				inData = false
				f.mu.Lock()
				f.messages = append(f.messages, data.String())
				f.mu.Unlock()
				data.Reset()
				write("250 OK queued")
				continue
			}
			data.WriteString(line + "\n")
			continue
		}

		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(upper, "EHLO"):
			write("250-fake.local")
			if f.authOK {
				write("250-AUTH PLAIN LOGIN")
			}
			write("250 OK")
		case strings.HasPrefix(upper, "HELO"):
			write("250 fake.local")
		case strings.HasPrefix(upper, "MAIL FROM"):
			write("250 OK")
		case strings.HasPrefix(upper, "RCPT TO"):
			write("250 OK")
		case upper == "DATA":
			inData = true
			write("354 End data with <CR><LF>.<CR><LF>")
		case strings.HasPrefix(upper, "QUIT"):
			write("221 Bye")
			return
		default:
			write("250 OK")
		}
	}
}

func (f *fakeSMTP) received() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.messages))
	copy(out, f.messages)
	return out
}

func newTestMailer(t *testing.T, addr string, auth bool) *Mailer {
	t.Helper()
	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split addr: %v", err)
	}
	port := 0
	for _, r := range portText {
		port = port*10 + int(r-'0')
	}
	cfg := config.SMTP{
		Enabled: true, Host: host, Port: port, From: "panel@example.org",
		TLS: "none", TimeoutSeconds: 5,
	}
	if auth {
		cfg.Username = "user"
		cfg.Password = "secret"
	}
	return NewMailer(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestMailerSendsMessage(t *testing.T) {
	fake := &fakeSMTP{}
	addr, stop := fake.start(t)
	defer stop()

	mailer := newTestMailer(t, addr, false)
	defer mailer.Close()
	if !mailer.Enabled() {
		t.Fatal("mailer must be enabled")
	}

	err := mailer.Send(Message{
		To:      "admin@example.org",
		Subject: "Проверка связи",
		Body:    "Тело письма",
	})
	if err != nil {
		t.Fatalf("send: %v", err)
	}

	messages := fake.received()
	if len(messages) != 1 {
		t.Fatalf("want 1 message, got %d", len(messages))
	}
	raw := messages[0]
	for _, want := range []string{"To: admin@example.org", "From: panel@example.org", "Content-Type: text/plain; charset=UTF-8", "Тело письма"} {
		if !strings.Contains(raw, want) {
			t.Fatalf("message must contain %q:\n%s", want, raw)
		}
	}
	// Тема на русском должна быть закодирована по RFC 2047.
	if !strings.Contains(raw, "Subject: =?utf-8?") {
		t.Fatalf("non-ASCII subject must be encoded:\n%s", raw)
	}
}

func TestMailerDisabledIsNoop(t *testing.T) {
	mailer := NewMailer(config.SMTP{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if mailer.Enabled() {
		t.Fatal("disabled mailer must report Enabled() == false")
	}
	// Ничего не должно паниковать или блокироваться.
	mailer.Enqueue(Message{To: "a@b.c", Subject: "s", Body: "b"})
	mailer.Close()
	if err := mailer.Send(Message{To: "a@b.c"}); err == nil {
		t.Fatal("Send must fail when SMTP is disabled")
	}
}

func TestMailerQueueDeliversInBackground(t *testing.T) {
	fake := &fakeSMTP{}
	addr, stop := fake.start(t)
	defer stop()

	mailer := newTestMailer(t, addr, false)
	defer mailer.Close()

	mailer.Enqueue(Message{To: "ops@example.org", Subject: "Login", Body: "New IP"})

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if len(fake.received()) == 1 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("queued message was not delivered")
}

func TestMessageTemplates(t *testing.T) {
	event := Event{PanelURL: "https://panel.example.org", Username: "alice", IP: "203.0.113.7", UserAgent: "curl/8"}

	cases := []struct {
		name    string
		message Message
		must    []string
	}{
		{"login", LoginNewIP(event), []string{"alice", "203.0.113.7", "https://panel.example.org", "смените пароль"}},
		{"reset", PasswordReset(Event{Username: "bob", Details: "администратор admin"}), []string{"bob", "администратор admin"}},
		{"created", UserCreated(Event{Username: "carol"}), []string{"carol"}},
		{"test", Test(event), []string{"проверочное письмо"}},
	}
	for _, c := range cases {
		if strings.TrimSpace(c.message.Subject) == "" {
			t.Fatalf("%s: subject must not be empty", c.name)
		}
		if strings.TrimSpace(c.message.Body) == "" {
			t.Fatalf("%s: body must not be empty", c.name)
		}
		for _, want := range c.must {
			if !strings.Contains(c.message.Body, want) {
				t.Fatalf("%s: body must contain %q:\n%s", c.name, want, c.message.Body)
			}
		}
	}
}
