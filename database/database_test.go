package database

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/bcrypt"
)

func newTestDB(t *testing.T) *testHandle {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &testHandle{db: db}
}

type testHandle struct {
	db *sqlx.DB
}

// hashRefresh повторяет формат хэша refresh-токена (sha256 hex).
func hashRefresh(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func testHash(t *testing.T, password string) string {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	return string(hash)
}

func testCheck(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func TestMigrateIsIdempotentAndCreatesSchema(t *testing.T) {
	h := newTestDB(t)

	if err := Migrate(h.db, nil); err != nil {
		t.Fatalf("first migrate: %v", err)
	}
	if err := Migrate(h.db, nil); err != nil {
		t.Fatalf("second migrate must be a no-op: %v", err)
	}

	var count int
	if err := h.db.Get(&count, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('users','refresh_tokens','audit_logs','schema_migrations')`); err != nil {
		t.Fatalf("schema query: %v", err)
	}
	if count != 4 {
		t.Fatalf("want 4 tables, got %d", count)
	}

	var version string
	if err := h.db.Get(&version, `SELECT version FROM schema_migrations ORDER BY version LIMIT 1`); err != nil {
		t.Fatalf("migrations row: %v", err)
	}
	if version != "0001_init.sql" {
		t.Fatalf("unexpected migration version %q", version)
	}
}

func TestJournalModeIsWAL(t *testing.T) {
	h := newTestDB(t)
	var mode string
	if err := h.db.Get(&mode, "PRAGMA journal_mode"); err != nil {
		t.Fatalf("pragma: %v", err)
	}
	if mode != "wal" {
		t.Fatalf("want wal, got %q", mode)
	}
}

func newMigratedDB(t *testing.T) *testHandle {
	t.Helper()
	h := newTestDB(t)
	if err := Migrate(h.db, nil); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return h
}

func TestSeedAdminOnlyOnce(t *testing.T) {
	h := newMigratedDB(t)

	created, err := SeedAdmin(h.db, "admin", "admin_password", "$2a$12$fake", nil)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	if !created {
		t.Fatal("first seed must create admin")
	}

	user, err := GetUserByUsername(h.db, "ADMIN")
	if err != nil {
		t.Fatalf("get admin: %v", err)
	}
	if !user.IsAdmin() || !user.IsActive {
		t.Fatalf("seeded admin must be active admin: %+v", user)
	}
	if !user.MustChangePassword {
		t.Fatal("seeded admin must be forced to change password")
	}

	created, err = SeedAdmin(h.db, "admin", "admin_password", "$2a$12$fake", nil)
	if err != nil {
		t.Fatalf("second seed: %v", err)
	}
	if created {
		t.Fatal("second seed must be a no-op")
	}
}

func TestRecoverAdminCreatesMissingAdminOnNonEmptyDB(t *testing.T) {
	h := newMigratedDB(t)

	if _, err := CreateUser(h.db, "bob", "hash-b", RoleUser, ""); err != nil {
		t.Fatalf("create bob: %v", err)
	}

	hash := testHash(t, "new-admin-password")
	user, created, err := RecoverAdmin(h.db, "admin", hash)
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	if !created {
		t.Fatal("missing admin must be created")
	}
	if !user.IsAdmin() || !user.IsActive || !user.MustChangePassword {
		t.Fatalf("recovered admin has wrong flags: %+v", user)
	}
	if !testCheck(user.PasswordHash, "new-admin-password") {
		t.Fatal("recovered password must verify")
	}
}

func TestRecoverAdminResetsExistingUser(t *testing.T) {
	h := newMigratedDB(t)

	oldHash := testHash(t, "old-password-1")
	alice, err := CreateUserWithFlags(h.db, "Alice", oldHash, RoleUser, "alice@example.org", false)
	if err != nil {
		t.Fatalf("create alice: %v", err)
	}
	inactive := false
	if _, err := UpdateUser(h.db, alice.ID, UserPatch{IsActive: &inactive}); err != nil {
		t.Fatalf("deactivate alice: %v", err)
	}
	if err := SaveUserTOTPSecret(h.db, alice.ID, "totp-secret"); err != nil {
		t.Fatalf("save totp: %v", err)
	}
	if err := ConfirmUserTOTP(h.db, alice.ID); err != nil {
		t.Fatalf("confirm totp: %v", err)
	}
	if err := ReplaceRecoveryCodes(h.db, alice.ID, []string{"recovery-1", "recovery-2"}); err != nil {
		t.Fatalf("recovery codes: %v", err)
	}
	tokenHash := hashRefresh("refresh-token")
	if err := StoreRefreshToken(h.db, alice.ID, tokenHash, "family-1", time.Now().Add(time.Hour), "127.0.0.1", "test"); err != nil {
		t.Fatalf("store refresh: %v", err)
	}

	newHash := testHash(t, "new-password-1")
	user, created, err := RecoverAdmin(h.db, "ALICE", newHash)
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	if created {
		t.Fatal("existing user must not be recreated")
	}
	if !user.IsAdmin() || !user.IsActive || !user.MustChangePassword {
		t.Fatalf("recovered user has wrong flags: %+v", user)
	}
	if !testCheck(user.PasswordHash, "new-password-1") {
		t.Fatal("new password must verify")
	}
	if testCheck(user.PasswordHash, "old-password-1") {
		t.Fatal("old password must stop working")
	}
	if user.Email == nil || *user.Email != "alice@example.org" {
		t.Fatalf("email must be preserved, got %v", user.Email)
	}
	if _, err := GetUserTOTP(h.db, alice.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("TOTP must be deleted, got %v", err)
	}
	if n, err := CountUnusedRecoveryCodes(h.db, alice.ID); err != nil || n != 0 {
		t.Fatalf("recovery codes must be deleted, got n=%d err=%v", n, err)
	}
	token, err := GetRefreshTokenByHash(h.db, tokenHash)
	if err != nil {
		t.Fatalf("get refresh: %v", err)
	}
	if !token.Revoked() {
		t.Fatal("refresh token must be revoked")
	}
}

func TestRecoverAdminRejectsEmptyUsername(t *testing.T) {
	h := newMigratedDB(t)
	if _, _, err := RecoverAdmin(h.db, "   ", "hash"); err == nil {
		t.Fatal("empty username must be rejected")
	}
}

func TestUsersCRUD(t *testing.T) {
	h := newMigratedDB(t)

	alice, err := CreateUser(h.db, "Alice", "hash-a", RoleAdmin, "alice@example.org")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if alice.Role != RoleAdmin || alice.MustChangePassword {
		t.Fatalf("unexpected created user: %+v", alice)
	}

	// username уникален без учёта регистра
	if _, err := CreateUser(h.db, "alice", "hash-b", RoleUser, ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("want ErrConflict, got %v", err)
	}
	if _, err := CreateUser(h.db, "bob", "hash-b", "superuser", ""); err == nil {
		t.Fatal("invalid role must be rejected")
	}

	bob, err := CreateUser(h.db, "bob", "hash-b", RoleUser, "")
	if err != nil {
		t.Fatalf("create bob: %v", err)
	}

	users, err := ListUsers(h.db)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(users) != 2 {
		t.Fatalf("want 2 users, got %d", len(users))
	}

	inactive := false
	role := RoleAdmin
	mustChange := true
	newHash := "hash-c"
	updated, err := UpdateUser(h.db, bob.ID, UserPatch{
		Role:               &role,
		IsActive:           &inactive,
		PasswordHash:       &newHash,
		MustChangePassword: &mustChange,
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Role != RoleAdmin || updated.IsActive || !updated.MustChangePassword || updated.PasswordHash != newHash {
		t.Fatalf("update not applied: %+v", updated)
	}

	admins, err := CountActiveAdmins(h.db)
	if err != nil {
		t.Fatalf("count admins: %v", err)
	}
	if admins != 1 {
		t.Fatalf("want 1 active admin (alice), got %d", admins)
	}

	if _, err := UpdateUser(h.db, 999, UserPatch{Role: &role}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}

	if err := DeleteUser(h.db, bob.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := DeleteUser(h.db, bob.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete must report ErrNotFound, got %v", err)
	}
	if _, err := GetUserByID(h.db, bob.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted user must be gone, got %v", err)
	}
}

func TestRefreshTokensLifecycle(t *testing.T) {
	h := newMigratedDB(t)

	user, err := CreateUser(h.db, "carol", "hash", RoleUser, "")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	expires := time.Now().Add(time.Hour)
	if err := StoreRefreshToken(h.db, user.ID, hashRefresh("t1"), "fam-1", expires, "203.0.113.1", "test-agent"); err != nil {
		t.Fatalf("store: %v", err)
	}
	if err := StoreRefreshToken(h.db, user.ID, hashRefresh("t1"), "fam-1", expires, "", ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate hash must conflict, got %v", err)
	}

	rec, err := GetRefreshTokenByHash(h.db, hashRefresh("t1"))
	if err != nil {
		t.Fatalf("get by hash: %v", err)
	}
	if rec.Revoked() || rec.Expired(time.Now()) {
		t.Fatalf("fresh token must be active: %+v", rec)
	}
	if rec.IP == nil || *rec.IP != "203.0.113.1" {
		t.Fatalf("ip not stored: %+v", rec)
	}
	if rec.UserAgent == nil || *rec.UserAgent != "test-agent" {
		t.Fatalf("user agent not stored: %+v", rec)
	}

	if err := RevokeRefreshToken(h.db, rec.ID); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	rec, _ = GetRefreshTokenByHash(h.db, hashRefresh("t1"))
	if !rec.Revoked() {
		t.Fatal("token must be revoked")
	}

	if err := StoreRefreshToken(h.db, user.ID, hashRefresh("t2"), "fam-1", expires, "", ""); err != nil {
		t.Fatalf("store t2: %v", err)
	}
	revoked, err := RevokeFamily(h.db, "fam-1")
	if err != nil {
		t.Fatalf("revoke family: %v", err)
	}
	if revoked != 1 {
		t.Fatalf("want 1 newly revoked token, got %d", revoked)
	}

	if _, err := GetRefreshTokenByHash(h.db, hashRefresh("nope")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}

	purged, err := PurgeExpiredRefreshTokens(h.db, time.Now().Add(24*time.Hour))
	if err != nil {
		t.Fatalf("purge: %v", err)
	}
	if purged != 2 {
		t.Fatalf("want 2 purged rows, got %d", purged)
	}
}

func TestAuditAppendAndList(t *testing.T) {
	h := newMigratedDB(t)

	zone := "example.org."
	if err := AppendAudit(h.db, AuditEntry{
		Username: "alice", Action: ActionRecordCreate, Zone: &zone,
		RecordName: strPtrTest("www.example.org."), RecordType: strPtrTest("A"),
		OldValue: strPtrTest(`null`), NewValue: strPtrTest(`{"type":"A"}`),
	}); err != nil {
		t.Fatalf("append: %v", err)
	}
	if err := AppendAudit(h.db, AuditEntry{
		Username: "bob", Action: ActionLoginFailed, Status: StatusFailure,
		Details: strPtrTest("неверный пароль"),
	}); err != nil {
		t.Fatalf("append: %v", err)
	}

	page, err := ListAudit(h.db, AuditFilter{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if page.Total != 2 || len(page.Items) != 2 || page.Page != 1 || page.Pages != 1 {
		t.Fatalf("unexpected page: %+v", page)
	}
	// по умолчанию сортировка по id DESC — последняя запись первой
	if page.Items[0].Action != ActionLoginFailed {
		t.Fatalf("unexpected order: %+v", page.Items)
	}
	if page.Items[1].Zone == nil || *page.Items[1].Zone != zone {
		t.Fatalf("zone not stored: %+v", page.Items[1])
	}

	byUser, err := ListAudit(h.db, AuditFilter{Username: "ali"})
	if err != nil {
		t.Fatalf("filter user: %v", err)
	}
	if byUser.Total != 1 || byUser.Items[0].Username != "alice" {
		t.Fatalf("user filter failed: %+v", byUser)
	}

	byAction, err := ListAudit(h.db, AuditFilter{Action: ActionLoginFailed})
	if err != nil {
		t.Fatalf("filter action: %v", err)
	}
	if byAction.Total != 1 || byAction.Items[0].Status != StatusFailure {
		t.Fatalf("action filter failed: %+v", byAction)
	}

	byZone, err := ListAudit(h.db, AuditFilter{Zone: "example"})
	if err != nil {
		t.Fatalf("filter zone: %v", err)
	}
	if byZone.Total != 1 {
		t.Fatalf("zone filter failed: %+v", byZone)
	}

	today := time.Now().UTC().Format("2006-01-02")
	byDate, err := ListAudit(h.db, AuditFilter{From: today, To: today})
	if err != nil {
		t.Fatalf("filter date: %v", err)
	}
	if byDate.Total != 2 {
		t.Fatalf("date filter should include today's entries: %+v", byDate)
	}

	old, err := ListAudit(h.db, AuditFilter{To: "2000-01-01"})
	if err != nil {
		t.Fatalf("filter old date: %v", err)
	}
	if old.Total != 0 {
		t.Fatalf("expected no entries for year 2000, got %d", old.Total)
	}
}

func TestAuditPaginationAndLimitCap(t *testing.T) {
	h := newMigratedDB(t)

	for i := 0; i < 5; i++ {
		if err := AppendAudit(h.db, AuditEntry{Username: "alice", Action: ActionZoneCreate}); err != nil {
			t.Fatalf("append: %v", err)
		}
	}

	page, err := ListAudit(h.db, AuditFilter{Page: 2, Limit: 2})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if page.Total != 5 || page.Pages != 3 || len(page.Items) != 2 || page.Page != 2 {
		t.Fatalf("unexpected pagination: %+v", page)
	}

	capped, err := ListAudit(h.db, AuditFilter{Limit: 1000})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(capped.Items) != 5 {
		t.Fatalf("want 5 items, got %d", len(capped.Items))
	}
}

func TestCascadeDeleteRemovesRefreshTokens(t *testing.T) {
	h := newMigratedDB(t)
	user, err := CreateUser(h.db, "dave", "hash", RoleUser, "")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := StoreRefreshToken(h.db, user.ID, hashRefresh("x"), "fam", time.Now().Add(time.Hour), "", ""); err != nil {
		t.Fatalf("store: %v", err)
	}
	if err := DeleteUser(h.db, user.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	var n int
	if err := h.db.Get(&n, "SELECT COUNT(*) FROM refresh_tokens"); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Fatalf("refresh tokens must cascade, got %d", n)
	}
}

func strPtrTest(s string) *string { return &s }
