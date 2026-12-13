package database

import (
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"sort"

	"github.com/jmoiron/sqlx"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Migrate применяет неприменённые миграции в лексикографическом порядке.
// Каждая миграция выполняется в транзакции и идемпотентно фиксируется
// в таблице schema_migrations.
func Migrate(db *sqlx.DB, log *slog.Logger) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY,
		applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
	);`); err != nil {
		return fmt.Errorf("database: create schema_migrations: %w", err)
	}

	names, err := fs.Glob(migrationsFS, "migrations/*.sql")
	if err != nil {
		return fmt.Errorf("database: list migrations: %w", err)
	}
	sort.Strings(names)

	applied := map[string]bool{}
	rows, err := db.Queryx("SELECT version FROM schema_migrations")
	if err != nil {
		return fmt.Errorf("database: read schema_migrations: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return fmt.Errorf("database: scan schema_migrations: %w", err)
		}
		applied[v] = true
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("database: iterate schema_migrations: %w", err)
	}

	for _, name := range names {
		version := name[len("migrations/"):]
		if applied[version] {
			continue
		}
		body, err := migrationsFS.ReadFile(name)
		if err != nil {
			return fmt.Errorf("database: read migration %s: %w", name, err)
		}
		tx, err := db.Beginx()
		if err != nil {
			return fmt.Errorf("database: begin migration %s: %w", version, err)
		}
		if _, err := tx.Exec(string(body)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("database: apply migration %s: %w", version, err)
		}
		if _, err := tx.Exec("INSERT INTO schema_migrations (version) VALUES (?)", version); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("database: record migration %s: %w", version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("database: commit migration %s: %w", version, err)
		}
		if log != nil {
			log.Info("migration applied", "version", version)
		}
	}
	return nil
}
