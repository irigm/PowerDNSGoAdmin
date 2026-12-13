// Package database содержит доступ к SQLite: открытие соединения, миграции
// и репозитории (пользователи, refresh-токены, журнал аудита).
package database

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	_ "modernc.org/sqlite" // pure-Go драйвер SQLite (без CGO)
)

// pragmas применяются при открытии соединения. Держим MaxOpenConns=1, поэтому
// достаточно выполнить их один раз для единственного соединения.
var pragmas = []string{
	"PRAGMA journal_mode=WAL;",
	"PRAGMA busy_timeout=5000;",
	"PRAGMA foreign_keys=ON;",
	"PRAGMA synchronous=NORMAL;",
}

// Open открывает БД по пути path, включает WAL/busy_timeout/foreign_keys
// и проверяет доступность файла.
func Open(path string) (*sqlx.DB, error) {
	if strings.TrimSpace(path) == "" {
		path = "panel.db"
	}

	dsn := path
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		// modernc.org/sqlite принимает параметры прямо в DSN. Дублируем PRAGMA
		// здесь, чтобы они действовали и при переоткрытии соединения драйвером.
		dsn = filepath.ToSlash(path) +
			"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	}

	db, err := sqlx.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("database: open %s: %w", path, err)
	}

	// SQLite умеет одного писателя; единственное соединение избавляет от
	// SQLITE_BUSY и делает поведение предсказуемым для масштаба панели.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("database: ping %s: %w", path, err)
	}

	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("database: exec %q: %w", p, err)
		}
	}

	if path != ":memory:" {
		var mode string
		if err := db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("database: read journal_mode: %w", err)
		}
		if !strings.EqualFold(mode, "wal") {
			_ = db.Close()
			return nil, fmt.Errorf("database: journal_mode is %q, want wal", mode)
		}
	}

	return db, nil
}

// now возвращает метку времени в формате, который используется в схеме.
func now() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
}
