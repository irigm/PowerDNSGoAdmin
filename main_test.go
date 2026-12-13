package main

import (
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"

	"pdns-panel/auth"
	"pdns-panel/config"
	"pdns-panel/database"
)

func newBootstrapTestDB(t *testing.T) *sqlx.DB {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(db, nil); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestBootstrapAdminSeedsOnlyWhenResetDisabled(t *testing.T) {
	db := newBootstrapTestDB(t)
	cfg := &config.Config{Admin: config.Admin{
		Username: "admin",
		Password: "admin_password",
	}}

	if err := bootstrapAdmin(db, cfg, discardLogger()); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	user, err := database.GetUserByUsername(db, "admin")
	if err != nil {
		t.Fatalf("get admin: %v", err)
	}
	if !user.IsAdmin() || !user.IsActive || !user.MustChangePassword {
		t.Fatalf("seeded admin has wrong flags: %+v", user)
	}

	if err := bootstrapAdmin(db, cfg, discardLogger()); err != nil {
		t.Fatalf("second bootstrap: %v", err)
	}
	if n, err := database.CountUsers(db); err != nil || n != 1 {
		t.Fatalf("second bootstrap must not create duplicates: n=%d err=%v", n, err)
	}
}

func TestBootstrapAdminDoesNotResetWhenDisabled(t *testing.T) {
	db := newBootstrapTestDB(t)

	hash, err := auth.HashPassword("keep-me-123")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	user, err := database.CreateUserWithFlags(db, "admin", hash, database.RoleAdmin, "", false)
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}

	cfg := &config.Config{Admin: config.Admin{
		Username: "admin",
		Password: "other-password-123",
	}}
	if err := bootstrapAdmin(db, cfg, discardLogger()); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	loaded, err := database.GetUserByID(db, user.ID)
	if err != nil {
		t.Fatalf("reload admin: %v", err)
	}
	if !auth.CheckPassword(loaded.PasswordHash, "keep-me-123") {
		t.Fatal("password must not change when reset_password is false")
	}
	if loaded.MustChangePassword {
		t.Fatal("must_change_password must stay false when reset_password is false")
	}
}

func TestBootstrapAdminResetsExistingUserAndAudits(t *testing.T) {
	db := newBootstrapTestDB(t)

	oldHash, err := auth.HashPassword("old-password-1")
	if err != nil {
		t.Fatalf("hash old: %v", err)
	}
	admin, err := database.CreateUserWithFlags(db, "admin", oldHash, database.RoleUser, "admin@example.org", false)
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	inactive := false
	if _, err := database.UpdateUser(db, admin.ID, database.UserPatch{IsActive: &inactive}); err != nil {
		t.Fatalf("deactivate admin: %v", err)
	}

	cfg := &config.Config{Admin: config.Admin{
		Username:      "admin",
		Password:      "NewStrongPass123",
		ResetPassword: true,
	}}
	if err := bootstrapAdmin(db, cfg, discardLogger()); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}

	loaded, err := database.GetUserByID(db, admin.ID)
	if err != nil {
		t.Fatalf("reload admin: %v", err)
	}
	if !loaded.IsAdmin() || !loaded.IsActive || !loaded.MustChangePassword {
		t.Fatalf("reset admin has wrong flags: %+v", loaded)
	}
	if !auth.CheckPassword(loaded.PasswordHash, "NewStrongPass123") {
		t.Fatal("new password must verify")
	}
	if auth.CheckPassword(loaded.PasswordHash, "old-password-1") {
		t.Fatal("old password must stop working")
	}
	if loaded.Email == nil || *loaded.Email != "admin@example.org" {
		t.Fatalf("email must be preserved, got %v", loaded.Email)
	}

	page, err := database.ListAudit(db, database.AuditFilter{
		Action: database.ActionUserResetPassword,
		Page:   1,
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	if page.Total != 1 {
		t.Fatalf("want 1 reset audit entry, got %d", page.Total)
	}
	if page.Items[0].Username != "system:config" {
		t.Fatalf("unexpected audit actor: %q", page.Items[0].Username)
	}
	if page.Items[0].Details == nil || !strings.Contains(*page.Items[0].Details, "admin.reset_password") {
		t.Fatalf("audit details must mention the config flag: %v", page.Items[0].Details)
	}
}

func TestBootstrapAdminCreatesMissingUserAndAudits(t *testing.T) {
	db := newBootstrapTestDB(t)

	if _, err := database.CreateUser(db, "bob", "hash-b", database.RoleUser, ""); err != nil {
		t.Fatalf("create bob: %v", err)
	}

	cfg := &config.Config{Admin: config.Admin{
		Username:      "admin",
		Password:      "NewStrongPass123",
		ResetPassword: true,
	}}
	if err := bootstrapAdmin(db, cfg, discardLogger()); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}

	admin, err := database.GetUserByUsername(db, "admin")
	if err != nil {
		t.Fatalf("get admin: %v", err)
	}
	if !admin.IsAdmin() || !admin.IsActive || !admin.MustChangePassword {
		t.Fatalf("created admin has wrong flags: %+v", admin)
	}
	if !auth.CheckPassword(admin.PasswordHash, "NewStrongPass123") {
		t.Fatal("created admin password must verify")
	}

	page, err := database.ListAudit(db, database.AuditFilter{
		Action: database.ActionUserCreate,
		Page:   1,
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	if page.Total != 1 {
		t.Fatalf("want 1 create audit entry, got %d", page.Total)
	}
	if page.Items[0].Username != "system:config" {
		t.Fatalf("unexpected audit actor: %q", page.Items[0].Username)
	}
}
