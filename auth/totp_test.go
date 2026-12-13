package auth

import (
	"strings"
	"testing"
	"time"
)

// Тестовые векторы RFC 6238 (Appendix B) для SHA1, 8 цифр.
// Здесь проверяем наш 6-значный вариант: последние 6 цифр эталонного кода.
func TestTOTPMatchesRFC6238(t *testing.T) {
	// base32("12345678901234567890")
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

	cases := []struct {
		unix int64
		want string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
		{20000000000, "353130"},
	}
	for _, c := range cases {
		got, err := TOTPCode(secret, time.Unix(c.unix, 0))
		if err != nil {
			t.Fatalf("unix %d: %v", c.unix, err)
		}
		if got != c.want {
			t.Fatalf("unix %d: got %q, want %q", c.unix, got, c.want)
		}
	}
}

func TestValidateTOTPWindow(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	now := time.Unix(1_700_000_000, 0)

	current, _ := TOTPCode(secret, now)
	if !ValidateTOTP(secret, current, now) {
		t.Fatal("current code must validate")
	}

	previous, _ := TOTPCode(secret, now.Add(-30*time.Second))
	if !ValidateTOTP(secret, previous, now) {
		t.Fatal("previous step must validate (±1 window)")
	}

	twoStepsAgo, _ := TOTPCode(secret, now.Add(-60*time.Second))
	if ValidateTOTP(secret, twoStepsAgo, now) {
		t.Fatal("code two steps old must be rejected")
	}

	if ValidateTOTP(secret, "000000", now) && current != "000000" {
		t.Fatal("wrong code must be rejected")
	}
	if ValidateTOTP(secret, "12345", now) {
		t.Fatal("short code must be rejected")
	}
	if ValidateTOTP("not-base32!!!", current, now) {
		t.Fatal("invalid secret must not validate")
	}
	if ValidateTOTP(secret, current, now) == false {
		t.Fatal("sanity")
	}
}

func TestGenerateTOTPSecretIsBase32(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		secret, err := GenerateTOTPSecret()
		if err != nil {
			t.Fatalf("generate: %v", err)
		}
		if len(secret) != 32 {
			t.Fatalf("want 32 base32 chars, got %d (%q)", len(secret), secret)
		}
		if seen[secret] {
			t.Fatal("secrets must be unique")
		}
		seen[secret] = true
		if _, err := TOTPCode(secret, time.Now()); err != nil {
			t.Fatalf("generated secret must be decodable: %v", err)
		}
	}
}

func TestSecretBoxRoundTrip(t *testing.T) {
	box, err := NewSecretBox("panel-secret-0123456789abcdef")
	if err != nil {
		t.Fatalf("box: %v", err)
	}
	sealed, err := box.Seal("GEZDGNBVGY3TQOJQ")
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if sealed == "GEZDGNBVGY3TQOJQ" {
		t.Fatal("sealed value must be encrypted")
	}
	opened, err := box.Open(sealed)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if opened != "GEZDGNBVGY3TQOJQ" {
		t.Fatalf("round trip mismatch: %q", opened)
	}

	// Другой ключ не должен расшифровать.
	other, _ := NewSecretBox("another-secret-0123456789abcdef")
	if _, err := other.Open(sealed); err == nil {
		t.Fatal("foreign key must not decrypt")
	}

	// Повторное шифрование даёт другой шифротекст (уникальный nonce).
	again, _ := box.Seal("GEZDGNBVGY3TQOJQ")
	if again == sealed {
		t.Fatal("nonce must be random")
	}

	if _, err := box.Open("не-base64"); err == nil {
		t.Fatal("invalid input must fail")
	}
}

func TestRecoveryCodes(t *testing.T) {
	codes, err := GenerateRecoveryCodes(10)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(codes) != 10 {
		t.Fatalf("want 10 codes, got %d", len(codes))
	}
	seen := map[string]bool{}
	for _, code := range codes {
		if len(code) != 11 || code[5] != '-' {
			t.Fatalf("unexpected code format %q", code)
		}
		if seen[code] {
			t.Fatal("codes must be unique")
		}
		seen[code] = true
	}

	// Нормализация: регистр, пробелы, дефис.
	if got := NormalizeRecoveryCode("abcde-12345"); got != "ABCDE-12345" {
		t.Fatalf("unexpected normalization: %q", got)
	}
	if got := NormalizeRecoveryCode("ABCDE12345"); got != "ABCDE-12345" {
		t.Fatalf("unexpected normalization: %q", got)
	}
	if got := NormalizeRecoveryCode("too-short"); got != "" {
		t.Fatalf("invalid code must normalize to empty, got %q", got)
	}

	if HashRecoveryCode("ABCDE-12345") != HashRecoveryCode("abcde12345") {
		t.Fatal("hash must be stable across formatting variants")
	}
	if HashRecoveryCode("ABCDE-12345") == HashRecoveryCode("ABCDE-12346") {
		t.Fatal("different codes must hash differently")
	}
}

func TestTOTPProvisioningURL(t *testing.T) {
	url := TOTPProvisioningURL("PowerDNS Admin", "admin", "GEZDGNBVGY3TQOJQ")
	for _, want := range []string{
		"otpauth://totp/",
		"secret=GEZDGNBVGY3TQOJQ",
		"issuer=PowerDNS+Admin",
		"digits=6",
		"period=30",
	} {
		if !strings.Contains(url, want) {
			t.Fatalf("url %q must contain %q", url, want)
		}
	}
}
