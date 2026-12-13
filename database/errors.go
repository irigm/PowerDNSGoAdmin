package database

import (
	"errors"
	"strings"
)

// Sentinel-ошибки репозиториев. Хендлеры мапят их в HTTP-статусы.
var (
	// ErrNotFound — запись отсутствует.
	ErrNotFound = errors.New("not found")
	// ErrConflict — нарушено ограничение уникальности.
	ErrConflict = errors.New("conflict")
)

// classify переводит ошибки драйвера SQLite в sentinel-ошибки пакета.
func classify(err error, constraint string) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	if strings.Contains(msg, "UNIQUE constraint failed") {
		if constraint == "" || strings.Contains(msg, constraint) {
			return ErrConflict
		}
	}
	if strings.Contains(msg, "FOREIGN KEY constraint failed") {
		return ErrConflict
	}
	return err
}
