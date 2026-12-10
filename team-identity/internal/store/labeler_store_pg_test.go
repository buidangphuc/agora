package store_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/buidangphuc/team-identity/internal/store"
	"github.com/buidangphuc/team-identity/internal/store/storetest"
)

const labelerHash = "$argon2id$stored-hash-not-clear"

func scalar[T any](t *testing.T, e regEnv, q string, args ...any) T {
	t.Helper()
	var v T
	if err := e.pool.QueryRow(context.Background(), q, args...).Scan(&v); err != nil {
		t.Fatalf("query %q: %v", q, err)
	}
	return v
}

func createLabeler(t *testing.T, e regEnv, id, name string) store.User {
	t.Helper()
	u, err := e.users.Create(context.Background(), store.User{
		ID: id, Username: name, PasswordHash: labelerHash,
		Roles: []string{"labeler"}, MustChangePassword: true,
	})
	if err != nil {
		t.Fatalf("create labeler: %v", err)
	}
	return u
}

func TestMigration24AddsMustChangePasswordDefaultFalse(t *testing.T) { // scenario: Normal accounts never get the flag / Migration and store
	dsn := schemaDSN(t)
	migrateTo(t, dsn, 23)
	pool := openPool(t, dsn)
	if _, err := pool.Exec(context.Background(), `INSERT INTO users (id, username, password_hash, roles) VALUES ('old1','old1','h','{buyer}')`); err != nil {
		t.Fatalf("seed pre-migration user: %v", err)
	}
	migrateTo(t, dsn, 24)
	var flag bool
	if err := pool.QueryRow(context.Background(), `SELECT must_change_password FROM users WHERE id='old1'`).Scan(&flag); err != nil {
		t.Fatalf("must_change_password column missing after migration 24: %v", err)
	}
	if flag {
		t.Fatalf("existing user must read must_change_password=false")
	}
	var nullable string
	if err := pool.QueryRow(context.Background(), `SELECT is_nullable FROM information_schema.columns WHERE table_name='users' AND column_name='must_change_password' AND table_schema=current_schema()`).Scan(&nullable); err != nil {
		t.Fatalf("column info: %v", err)
	}
	if nullable != "NO" {
		t.Fatalf("must_change_password must be NOT NULL, is_nullable=%s", nullable)
	}
}

func TestCreateLabelerPersistsRoleStatusFlagAndHash(t *testing.T) { // scenario: Admin creates a labeler / The one-time password is shown once and not stored in clear
	e := newRegEnv(t)
	createLabeler(t, e, "lab1", "labeler.one")
	got, err := e.users.GetByID(context.Background(), "lab1")
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if len(got.Roles) != 1 || got.Roles[0] != "labeler" {
		t.Fatalf("roles = %v, want [labeler]", got.Roles)
	}
	if got.Status != store.StatusActive {
		t.Fatalf("status = %q, want active", got.Status)
	}
	if !got.MustChangePassword {
		t.Fatalf("MustChangePassword = false, want true")
	}
	if got.PasswordHash != labelerHash {
		t.Fatalf("PasswordHash = %q, want the stored hash", got.PasswordHash)
	}
	byName, err := e.users.GetByUsername(context.Background(), "labeler.one")
	if err != nil || !byName.MustChangePassword {
		t.Fatalf("GetByUsername flag = %v err=%v, want true", byName.MustChangePassword, err)
	}
	if n := scalar[bool](t, e, `SELECT must_change_password FROM users WHERE id='lab1'`); !n {
		t.Fatalf("column must_change_password not set")
	}
}

func TestNormalAccountNeverGetsFlag(t *testing.T) { // scenario: Normal accounts never get the flag
	e := newRegEnv(t)
	if _, err := e.users.Create(context.Background(), store.User{ID: "b1", Username: "buyer1", PasswordHash: "h", Roles: []string{"buyer"}}); err != nil {
		t.Fatalf("create: %v", err)
	}
	u, err := e.users.GetByID(context.Background(), "b1")
	if err != nil || u.MustChangePassword {
		t.Fatalf("buyer flag = %v err=%v, want false", u.MustChangePassword, err)
	}
}

func TestCreateLabelerWritesNoConsentLegalOrOutboxRows(t *testing.T) { // scenario: No terms or consent rows and no UserRegistered event
	e := newRegEnv(t)
	createLabeler(t, e, "lab2", "labeler.two")
	if n := scalar[int](t, e, `SELECT count(*) FROM consents WHERE user_id='lab2'`); n != 0 {
		t.Fatalf("consent rows = %d, want 0", n)
	}
	if n := scalar[int](t, e, `SELECT count(*) FROM users WHERE id='lab2' AND (seller_terms_version IS NOT NULL OR seller_terms_accepted_at IS NOT NULL)`); n != 0 {
		t.Fatalf("legal acceptance recorded for labeler")
	}
	if n := scalar[int](t, e, `SELECT count(*) FROM identity_outbox_events WHERE aggregate_id='lab2'`); n != 0 {
		t.Fatalf("outbox events = %d, want 0", n)
	}
}

func TestCreateLabelerDuplicateUsernameConflictsAndKeepsExisting(t *testing.T) { // scenario: Duplicate username
	e := newRegEnv(t)
	createLabeler(t, e, "lab3", "dup.name")
	_, err := e.users.Create(context.Background(), store.User{ID: "lab4", Username: "dup.name", PasswordHash: "other", Roles: []string{"labeler"}, MustChangePassword: true})
	if !errors.Is(err, store.ErrConflict) {
		t.Fatalf("err = %v, want ErrConflict", err)
	}
	u, err := e.users.GetByUsername(context.Background(), "dup.name")
	if err != nil || u.ID != "lab3" || u.PasswordHash != labelerHash {
		t.Fatalf("existing account changed: %+v err=%v", u, err)
	}
}

func TestInMemoryTwinRoundTripsMustChangePassword(t *testing.T) { // scenario: Admin creates a labeler
	repo := storetest.NewInMemoryUserRepository()
	ctx := context.Background()
	if _, err := repo.Create(ctx, store.User{ID: "l1", Username: "twin.lab", PasswordHash: "h", Roles: []string{"labeler"}, MustChangePassword: true}); err != nil {
		t.Fatalf("create: %v", err)
	}
	u, err := repo.GetByID(ctx, "l1")
	if err != nil || !u.MustChangePassword || u.Status != store.StatusActive {
		t.Fatalf("twin user = %+v err=%v", u, err)
	}
}

func TestMigration24FilesDeclareNotNullDefaultFalseFlag(t *testing.T) { // scenario: Normal accounts never get the flag / Migration and store
	up := migrationSQL(t, "0024_must_change_password.up.sql")
	for _, want := range []string{"must_change_password", "BOOLEAN", "NOT NULL", "DEFAULT false"} {
		if !containsFold(up, want) {
			t.Fatalf("0024 up migration lacks %q:\n%s", want, up)
		}
	}
	down := migrationSQL(t, "0024_must_change_password.down.sql")
	if !containsFold(down, "DROP COLUMN") || !containsFold(down, "must_change_password") {
		t.Fatalf("0024 down migration must drop the column:\n%s", down)
	}
}

func containsFold(s, sub string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(sub))
}
