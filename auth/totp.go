package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Параметры TOTP (RFC 6238): HMAC-SHA1, 6 цифр, шаг 30 секунд.
const (
	totpDigits = 6
	totpPeriod = 30
	totpWindow = 1
)

var totpEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateTOTPSecret создаёт новый base32-секрет (160 бит).
func GenerateTOTPSecret() (string, error) {
	buf := make([]byte, 20)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("auth: generate totp secret: %w", err)
	}
	return totpEncoding.EncodeToString(buf), nil
}

// TOTPCode вычисляет код для момента времени t.
func TOTPCode(secret string, t time.Time) (string, error) {
	key, err := totpEncoding.DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil {
		return "", fmt.Errorf("auth: decode totp secret: %w", err)
	}
	return totpCodeForCounter(key, uint64(t.Unix()/totpPeriod)), nil
}

func totpCodeForCounter(key []byte, counter uint64) string {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)

	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	value := (uint32(sum[offset])&0x7f)<<24 |
		uint32(sum[offset+1])<<16 |
		uint32(sum[offset+2])<<8 |
		uint32(sum[offset+3])

	mod := uint32(1)
	for i := 0; i < totpDigits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", totpDigits, value%mod)
}

// ValidateTOTP проверяет код с окном ±1 шаг (учёт расхождения часов).
func ValidateTOTP(secret, code string, t time.Time) bool {
	code = strings.TrimSpace(code)
	if len(code) != totpDigits {
		return false
	}
	key, err := totpEncoding.DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil {
		return false
	}
	counter := int64(t.Unix() / totpPeriod)
	for delta := -int64(totpWindow); delta <= int64(totpWindow); delta++ {
		if counter+delta < 0 {
			continue
		}
		expected := totpCodeForCounter(key, uint64(counter+delta))
		if subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 {
			return true
		}
	}
	return false
}

// TOTPProvisioningURL собирает otpauth:// URL для приложения-аутентификатора.
func TOTPProvisioningURL(issuer, account, secret string) string {
	label := url.PathEscape(issuer + ":" + account)
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", fmt.Sprint(totpDigits))
	q.Set("period", fmt.Sprint(totpPeriod))
	return "otpauth://totp/" + label + "?" + q.Encode()
}

// ---------------------------------------------------------------------------
// Шифрование секретов (AES-256-GCM)
// ---------------------------------------------------------------------------

// SecretBox шифрует секреты (TOTP) ключом, производным от jwt_secret:
// дамп БД без конфигурации не даёт готовых секретов.
type SecretBox struct {
	aead cipher.AEAD
}

// NewSecretBox создаёт шифровальщик из секрета панели.
func NewSecretBox(secret string) (*SecretBox, error) {
	keyMAC := hmac.New(sha256.New, []byte(secret))
	keyMAC.Write([]byte("pdns-panel:secret-box:v1"))
	key := keyMAC.Sum(nil) // 32 байта

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("auth: secret box cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("auth: secret box gcm: %w", err)
	}
	return &SecretBox{aead: aead}, nil
}

// Seal шифрует значение: base64(nonce || ciphertext).
func (b *SecretBox) Seal(plaintext string) (string, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("auth: secret box nonce: %w", err)
	}
	out := b.aead.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(out), nil
}

// Open расшифровывает значение, созданное Seal.
func (b *SecretBox) Open(encoded string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("auth: secret box decode: %w", err)
	}
	size := b.aead.NonceSize()
	if len(raw) < size {
		return "", fmt.Errorf("auth: secret box: too short")
	}
	plain, err := b.aead.Open(nil, raw[:size], raw[size:], nil)
	if err != nil {
		return "", fmt.Errorf("auth: secret box open: %w", err)
	}
	return string(plain), nil
}

// ---------------------------------------------------------------------------
// Резервные коды
// ---------------------------------------------------------------------------

// GenerateRecoveryCodes создаёт n одноразовых кодов вида XXXXX-XXXXX.
//
// Коды высокоэнтропийные (50 бит) и одноразовые, поэтому в БД хранится их
// sha256-хэш: это позволяет искать код за O(1) без медленного bcrypt на каждом
// из десяти кодов при входе.
func GenerateRecoveryCodes(n int) ([]string, error) {
	codes := make([]string, 0, n)
	for i := 0; i < n; i++ {
		buf := make([]byte, 8)
		if _, err := rand.Read(buf); err != nil {
			return nil, fmt.Errorf("auth: generate recovery code: %w", err)
		}
		raw := totpEncoding.EncodeToString(buf)[:10]
		codes = append(codes, raw[:5]+"-"+raw[5:])
	}
	return codes, nil
}

// NormalizeRecoveryCode приводит код к каноническому виду.
func NormalizeRecoveryCode(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	code = strings.ReplaceAll(code, "-", "")
	code = strings.ReplaceAll(code, " ", "")
	if len(code) != 10 {
		return ""
	}
	return code[:5] + "-" + code[5:]
}

// HashRecoveryCode возвращает sha256-хэш нормализованного кода.
func HashRecoveryCode(code string) string {
	sum := sha256.Sum256([]byte(NormalizeRecoveryCode(code)))
	return fmt.Sprintf("%x", sum[:])
}
