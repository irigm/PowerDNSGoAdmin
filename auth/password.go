// Package auth отвечает за пароли, JWT-токены, куки и middleware доступа.
package auth

import (
	"errors"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

// bcryptCost — стоимость хэширования паролей.
const bcryptCost = 12

// Минимальная и максимальная длина пароля (bcrypt игнорирует всё после 72 байт).
const (
	MinPasswordLength = 8
	MaxPasswordLength = 72
)

// ErrPasswordTooShort возвращается для слишком короткого пароля.
var ErrPasswordTooShort = errors.New("пароль должен содержать минимум 8 символов")

// ErrPasswordTooLong возвращается для слишком длинного пароля.
var ErrPasswordTooLong = errors.New("пароль слишком длинный (максимум 72 символа)")

// HashPassword проверяет и хэширует пароль.
func HashPassword(password string) (string, error) {
	if err := ValidatePassword(password); err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// CheckPassword сравнивает пароль с bcrypt-хэшем.
func CheckPassword(hash, password string) bool {
	if hash == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// ValidatePassword проверяет длину пароля.
func ValidatePassword(password string) error {
	n := len([]byte(password))
	switch {
	case strings.TrimSpace(password) == "" || n < MinPasswordLength:
		return ErrPasswordTooShort
	case n > MaxPasswordLength:
		return ErrPasswordTooLong
	}
	return nil
}

var (
	dummyOnce sync.Once
	dummyHash []byte
)

// CompareDummy выполняет bcrypt-сравнение с фиктивным хэшем, чтобы время
// ответа при несуществующем пользователе не отличалось от неверного пароля.
func CompareDummy(password string) {
	dummyOnce.Do(func() {
		dummyHash, _ = bcrypt.GenerateFromPassword([]byte("timing-equalizer-value"), bcryptCost)
	})
	if len(dummyHash) > 0 {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
	}
}
