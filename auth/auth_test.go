package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword("supersecret")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(hash, "$2") {
		t.Fatalf("want bcrypt hash, got %q", hash)
	}
	if !CheckPassword(hash, "supersecret") {
		t.Fatal("valid password must verify")
	}
	if CheckPassword(hash, "wrong") {
		t.Fatal("invalid password must not verify")
	}
	if CheckPassword("", "supersecret") {
		t.Fatal("empty hash must never verify")
	}

	if _, err := HashPassword("short"); err == nil {
		t.Fatal("short password must be rejected")
	}
	if _, err := HashPassword(strings.Repeat("x", 100)); err == nil {
		t.Fatal("too long password must be rejected")
	}
}

func TestJWTIssuanceAndParsing(t *testing.T) {
	m := NewManager("0123456789abcdef0123456789abcdef", 15*time.Minute, 7*24*time.Hour, false)

	access, err := m.IssueAccess(7, "alice", "admin", "family-1")
	if err != nil {
		t.Fatalf("IssueAccess: %v", err)
	}
	claims, err := m.ParseTyped(access, TokenTypeAccess)
	if err != nil {
		t.Fatalf("ParseTyped: %v", err)
	}
	if claims.Username != "alice" || claims.Role != "admin" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	id, err := claims.UserID()
	if err != nil || id != 7 {
		t.Fatalf("want subject 7, got %d (%v)", id, err)
	}

	if _, err := m.ParseTyped(access, TokenTypeRefresh); err == nil {
		t.Fatal("access token must not parse as refresh")
	}

	refresh, err := m.IssueRefresh(7, "alice", "admin", "family-1")
	if err != nil {
		t.Fatalf("IssueRefresh: %v", err)
	}
	rc, err := m.ParseTyped(refresh, TokenTypeRefresh)
	if err != nil {
		t.Fatalf("refresh ParseTyped: %v", err)
	}
	if rc.FamilyID != "family-1" {
		t.Fatalf("want family-1, got %q", rc.FamilyID)
	}
}

func TestJWTTamperingAndExpiry(t *testing.T) {
	m := NewManager("0123456789abcdef0123456789abcdef", 15*time.Minute, 7*24*time.Hour, false)
	other := NewManager("ffffffffffffffffffffffffffffffff", 15*time.Minute, 7*24*time.Hour, false)

	token, err := m.IssueAccess(1, "bob", "user", "family-2")
	if err != nil {
		t.Fatalf("IssueAccess: %v", err)
	}
	if _, err := other.Parse(token); err == nil {
		t.Fatal("token signed with another secret must not verify")
	}

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("unexpected token format %q", token)
	}
	tampered := parts[0] + "." + parts[1] + "." + "AAAA" + parts[2][4:]
	if _, err := m.Parse(tampered); err == nil {
		t.Fatal("tampered signature must not verify")
	}

	expired := NewManager("0123456789abcdef0123456789abcdef", -time.Minute, -time.Minute, false)
	shortToken, err := expired.IssueAccess(1, "bob", "user", "family-3")
	if err != nil {
		t.Fatalf("IssueAccess: %v", err)
	}
	if _, err := m.Parse(shortToken); err == nil {
		t.Fatal("expired token must not verify")
	}
}

func TestHashTokenIsStable(t *testing.T) {
	a := HashToken("token-value")
	b := HashToken("token-value")
	if a != b {
		t.Fatal("hash must be deterministic")
	}
	if len(a) != 64 {
		t.Fatalf("want sha256 hex (64), got %d", len(a))
	}
	if HashToken("other") == a {
		t.Fatal("different tokens must produce different hashes")
	}
}

func TestCookieAttributes(t *testing.T) {
	m := NewManager("0123456789abcdef0123456789abcdef", 15*time.Minute, 7*24*time.Hour, true)
	rec := httptest.NewRecorder()
	m.SetAuthCookies(rec, "access-value", "refresh-value")

	cookies := rec.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatalf("want 2 cookies, got %d", len(cookies))
	}
	byName := map[string]*http.Cookie{}
	for _, c := range cookies {
		byName[c.Name] = c
	}

	access, ok := byName[AccessCookieName]
	if !ok {
		t.Fatal("access cookie missing")
	}
	if access.Path != "/" {
		t.Fatalf("access cookie path must be /, got %q", access.Path)
	}
	if !access.HttpOnly || !access.Secure || access.SameSite != http.SameSiteStrictMode {
		t.Fatalf("access cookie flags wrong: %+v", access)
	}

	refresh, ok := byName[RefreshCookieName]
	if !ok {
		t.Fatal("refresh cookie missing")
	}
	if refresh.Path != RefreshCookiePath {
		t.Fatalf("refresh cookie path must be %q, got %q", RefreshCookiePath, refresh.Path)
	}
	if !refresh.HttpOnly || !refresh.Secure || refresh.SameSite != http.SameSiteStrictMode {
		t.Fatalf("refresh cookie flags wrong: %+v", refresh)
	}

	clearRec := httptest.NewRecorder()
	m.ClearAuthCookies(clearRec)
	for _, c := range clearRec.Result().Cookies() {
		if c.Value != "" || c.MaxAge >= 0 {
			t.Fatalf("cookie %s must be cleared: %+v", c.Name, c)
		}
	}
}

func TestOriginGuard(t *testing.T) {
	next := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }
	guard := OriginGuard(http.HandlerFunc(next))

	cases := []struct {
		name    string
		method  string
		origin  string
		referer string
		want    int
	}{
		{name: "GET without origin", method: http.MethodGet, want: 200},
		{name: "GET with foreign origin", method: http.MethodGet, origin: "http://evil.test", want: 200},
		{name: "POST without origin", method: http.MethodPost, want: 200},
		{name: "POST same origin", method: http.MethodPost, origin: "http://panel.test", want: 200},
		{name: "POST foreign origin", method: http.MethodPost, origin: "http://evil.test", want: 403},
		{name: "POST foreign referer", method: http.MethodPost, referer: "http://evil.test/x", want: 403},
		{name: "POST same referer", method: http.MethodPost, referer: "http://panel.test/zones", want: 200},
		{name: "DELETE null origin", method: http.MethodDelete, origin: "null", want: 403},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, "http://panel.test/api/zones", nil)
		if c.origin != "" {
			req.Header.Set("Origin", c.origin)
		}
		if c.referer != "" {
			req.Header.Set("Referer", c.referer)
		}
		rec := httptest.NewRecorder()
		guard.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Fatalf("%s: want %d, got %d", c.name, c.want, rec.Code)
		}
	}
}

func TestSecurityHeadersAndRequestID(t *testing.T) {
	h := RequestID(SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if RequestIDFromContext(r.Context()) == "" {
			t.Error("request id missing in context")
		}
		w.WriteHeader(http.StatusOK)
	})))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-Id", "abc123")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if got := rec.Header().Get("X-Request-Id"); got != "abc123" {
		t.Fatalf("want request id echoed, got %q", got)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("nosniff missing")
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatal("frame options missing")
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("unexpected CSP %q", csp)
	}
}

func TestMaxBodyAndDecodeJSON(t *testing.T) {
	var dst struct {
		Name string `json:"name"`
	}

	handler := MaxBody(16)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := DecodeJSON(r, &dst); err != nil {
			if IsBodyTooLarge(err) {
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))

	small := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"ok"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, small)
	if rec.Code != http.StatusOK {
		t.Fatalf("small body must pass, got %d", rec.Code)
	}

	big := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"`+strings.Repeat("x", 64)+`"}`))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, big)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body must be rejected with 413, got %d", rec.Code)
	}
}

func TestClientIP(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.7, 10.0.0.1")
	if got := ClientIP(req); got != "203.0.113.7" {
		t.Fatalf("want first forwarded ip, got %q", got)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2.RemoteAddr = "198.51.100.9:54321"
	if got := ClientIP(req2); got != "198.51.100.9" {
		t.Fatalf("want remote ip, got %q", got)
	}
}
