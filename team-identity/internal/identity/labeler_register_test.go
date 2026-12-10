package identity_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/team-identity/internal/store/storetest"
)

func TestRegisterWithLabelerRoleYieldsBuyer(t *testing.T) { // scenario: Register with role labeler yields a buyer
	repo := storetest.NewInMemoryUserRepository()
	svc := newSvc(t, repo, storetest.NewInMemorySessionRepository())
	ctx := context.Background()

	if _, err := svc.Register(ctx, "wannabe", "password123", "labeler"); err != nil {
		t.Fatalf("Register: %v", err)
	}
	res, err := svc.Login(ctx, "wannabe", "password123")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	for _, s := range res.Scopes {
		if s == "eval.label" || s == "eval.admin" {
			t.Fatalf("self-registered account must not carry %q: %v", s, res.Scopes)
		}
	}
	if len(res.Scopes) == 0 {
		t.Fatalf("expected buyer scopes, got none")
	}
}
