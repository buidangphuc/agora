package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
)

func TestInMemoryUserRepository(t *testing.T) {
	repo := storetest.NewInMemoryUserRepository()
	ctx := context.Background()

	// 1. Create user
	u := store.User{
		ID:           "u123",
		Phone:        storetest.Phone("test_repo_user"),
		PasswordHash: "oldhash",
		Roles:        []string{"buyer"},
	}
	created, err := repo.Create(ctx, u)
	if err != nil {
		t.Fatalf("unexpected error creating user: %v", err)
	}
	if created.ID != "u123" {
		t.Errorf("expected ID u123, got %s", created.ID)
	}

	// 2. Duplicate create fails
	_, err = repo.Create(ctx, u)
	if err == nil {
		t.Errorf("expected duplicate error")
	}

	// 3. GetByUsername
	byName, err := repo.GetByLogin(ctx, storetest.Login("test_repo_user"))
	if err != nil {
		t.Fatalf("unexpected error get by login: %v", err)
	}
	if byName.ID != "u123" {
		t.Errorf("expected u123, got %s", byName.ID)
	}

	// 4. GetByID
	byID, err := repo.GetByID(ctx, "u123")
	if err != nil {
		t.Fatalf("unexpected error get by id: %v", err)
	}
	if byID.Phone != storetest.Phone("test_repo_user") {
		t.Errorf("phone = %s", byID.Phone)
	}

	// 5. UpdatePassword
	err = repo.UpdatePassword(ctx, "u123", "oldhash", "newhash", "", nil)
	if err != nil {
		t.Fatalf("unexpected error updating password: %v", err)
	}
	updated, _ := repo.GetByID(ctx, "u123")
	if updated.PasswordHash != "newhash" {
		t.Errorf("expected newhash, got %s", updated.PasswordHash)
	}

	// 6. Reset tokens
	token := store.PasswordResetToken{
		TokenHash: "hash123",
		UserID:    "u123",
		ExpiresAt: time.Now().Add(15 * time.Minute),
		Used:      false,
		CreatedAt: time.Now(),
	}
	err = repo.CreateResetToken(ctx, token)
	if err != nil {
		t.Fatalf("unexpected error creating reset token: %v", err)
	}

	gotToken, err := repo.GetResetToken(ctx, "hash123")
	if err != nil {
		t.Fatalf("unexpected error getting reset token: %v", err)
	}
	if gotToken.UserID != "u123" || gotToken.Used {
		t.Errorf("unexpected token data: %+v", gotToken)
	}

	err = repo.ResetPassword(ctx, "hash123", "resethash", time.Now(), nil)
	if err != nil {
		t.Fatalf("unexpected error resetting password: %v", err)
	}

	usedToken, _ := repo.GetResetToken(ctx, "hash123")
	if !usedToken.Used {
		t.Errorf("expected token used=true")
	}

	// Non-existent token
	_, err = repo.GetResetToken(ctx, "nonexistent")
	if err == nil {
		t.Errorf("expected error for non-existent token")
	}
}
