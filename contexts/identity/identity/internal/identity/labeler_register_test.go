package identity_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/authz"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
)

func TestRegisterWithLabelerRoleYieldsBuyer(t *testing.T) { // scenario: Register with role labeler yields a buyer
	if authz.RoleLabeler != "labeler" {
		t.Fatalf("authz.RoleLabeler = %q, want labeler", authz.RoleLabeler)
	}
	if got := authz.ScopesForRoles([]string{authz.RoleLabeler}); !reflect.DeepEqual(got, []string{"eval.label"}) {
		t.Fatalf("labeler scopes = %v, want [eval.label]", got)
	}
	repo := storetest.NewInMemoryUserRepository()
	svc := newSvc(t, repo, storetest.NewInMemorySessionRepository())
	ctx := context.Background()

	if _, err := svc.Register(ctx, storetest.Phone("wannabe"), "password123", "labeler"); err != nil {
		t.Fatalf("Register: %v", err)
	}
	u, err := repo.GetByLogin(ctx, storetest.Login("wannabe"))
	if err != nil {
		t.Fatalf("GetByUsername: %v", err)
	}
	if !reflect.DeepEqual(u.Roles, []string{"buyer"}) {
		t.Fatalf("roles = %v, want [buyer]", u.Roles)
	}
	res, err := svc.Login(ctx, storetest.Phone("wannabe"), "password123")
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
