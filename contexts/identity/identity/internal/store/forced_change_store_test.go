package store_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
)

func TestUpdatePasswordClearsMustChangeFlagPg(t *testing.T) { // scenario: ChangePassword is allowed while a change is forced
	e := newRegEnv(t)
	createLabeler(t, e, "lab9", "labeler.nine")
	if err := e.users.UpdatePassword(context.Background(), "lab9", labelerHash, "$argon2id$new-hash", "", revokeEnqueue); err != nil {
		t.Fatalf("UpdatePassword: %v", err)
	}
	u, err := e.users.GetByID(context.Background(), "lab9")
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if u.MustChangePassword {
		t.Fatalf("flag still set after UpdatePassword")
	}
	if u.PasswordHash != "$argon2id$new-hash" {
		t.Fatalf("hash not updated")
	}
	if n := scalar[bool](t, e, `SELECT must_change_password FROM users WHERE id='lab9'`); n {
		t.Fatalf("column must_change_password still true")
	}
}

func TestUpdatePasswordClearsMustChangeFlagInMemory(t *testing.T) { // scenario: ChangePassword is allowed while a change is forced
	repo := storetest.NewInMemoryUserRepository()
	ctx := context.Background()
	if _, err := repo.Create(ctx, store.User{ID: "l9", Phone: storetest.Phone("twin.nine"), PasswordHash: "h", Roles: []string{"labeler"}, MustChangePassword: true}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := repo.UpdatePassword(ctx, "l9", "h", "h2", "", nil); err != nil {
		t.Fatalf("UpdatePassword: %v", err)
	}
	u, err := repo.GetByID(ctx, "l9")
	if err != nil || u.MustChangePassword {
		t.Fatalf("twin flag = %v err=%v, want cleared", u.MustChangePassword, err)
	}
}
