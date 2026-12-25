package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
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
		ID: id, Phone: storetest.Phone(name), PasswordHash: labelerHash,
		Roles: []string{"labeler"}, MustChangePassword: true,
	})
	if err != nil {
		t.Fatalf("create labeler: %v", err)
	}
	return u
}

func TestMustChangePasswordIsNotNullAndDefaultsToFalse(t *testing.T) { // scenario: Normal accounts never get the flag / Migration and store
	pool := latestPool(t)
	if _, err := pool.Exec(context.Background(), `INSERT INTO users (id, phone, password_hash, roles) VALUES ('old1','old1','h','{buyer}')`); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	var flag bool
	if err := pool.QueryRow(context.Background(), `SELECT must_change_password FROM users WHERE id='old1'`).Scan(&flag); err != nil {
		t.Fatalf("must_change_password column missing: %v", err)
	}
	if flag {
		t.Fatalf("a user written without the flag must read must_change_password=false")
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
	byName, err := e.users.GetByLogin(context.Background(), storetest.Login("labeler.one"))
	if err != nil || !byName.MustChangePassword {
		t.Fatalf("GetByUsername flag = %v err=%v, want true", byName.MustChangePassword, err)
	}
	if n := scalar[bool](t, e, `SELECT must_change_password FROM users WHERE id='lab1'`); !n {
		t.Fatalf("column must_change_password not set")
	}
}

func TestNormalAccountNeverGetsFlag(t *testing.T) { // scenario: Normal accounts never get the flag
	e := newRegEnv(t)
	if _, err := e.users.Create(context.Background(), store.User{ID: "b1", Phone: storetest.Phone("buyer1"), PasswordHash: "h", Roles: []string{"buyer"}}); err != nil {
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
	_, err := e.users.Create(context.Background(), store.User{ID: "lab4", Phone: storetest.Phone("dup.name"), PasswordHash: "other", Roles: []string{"labeler"}, MustChangePassword: true})
	if !errors.Is(err, store.ErrConflict) {
		t.Fatalf("err = %v, want ErrConflict", err)
	}
	u, err := e.users.GetByLogin(context.Background(), storetest.Login("dup.name"))
	if err != nil || u.ID != "lab3" || u.PasswordHash != labelerHash {
		t.Fatalf("existing account changed: %+v err=%v", u, err)
	}
}

func TestInMemoryTwinRoundTripsMustChangePassword(t *testing.T) { // scenario: Admin creates a labeler
	repo := storetest.NewInMemoryUserRepository()
	ctx := context.Background()
	if _, err := repo.Create(ctx, store.User{ID: "l1", Phone: storetest.Phone("twin.lab"), PasswordHash: "h", Roles: []string{"labeler"}, MustChangePassword: true}); err != nil {
		t.Fatalf("create: %v", err)
	}
	u, err := repo.GetByID(ctx, "l1")
	if err != nil || !u.MustChangePassword || u.Status != store.StatusActive {
		t.Fatalf("twin user = %+v err=%v", u, err)
	}
}
