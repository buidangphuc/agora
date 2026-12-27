package authz_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/authz"
)

func TestScopesForRoles(t *testing.T) {
	t.Run("Admin Scopes", func(t *testing.T) {
		scopes := authz.ScopesForRoles([]string{authz.RoleAdmin})
		if len(scopes) == 0 {
			t.Fatalf("expected non-empty admin scopes")
		}
	})

	t.Run("Buyer Scopes", func(t *testing.T) {
		scopes := authz.ScopesForRoles([]string{authz.RoleBuyer})
		if len(scopes) == 0 {
			t.Fatalf("expected non-empty buyer scopes")
		}
	})

	t.Run("Seller Scopes", func(t *testing.T) {
		scopes := authz.ScopesForRoles([]string{authz.RoleSeller})
		if len(scopes) == 0 {
			t.Fatalf("expected non-empty seller scopes")
		}
	})
}

func TestNormalizeRole(t *testing.T) {
	if authz.NormalizeRole("seller") != authz.RoleSeller {
		t.Errorf("expected RoleSeller")
	}
	if authz.NormalizeRole("buyer") != authz.RoleBuyer {
		t.Errorf("expected RoleBuyer")
	}
	if authz.NormalizeRole("admin") != authz.RoleBuyer {
		t.Errorf("expected admin self-assignment to fallback to RoleBuyer")
	}
	if authz.NormalizeRole("invalid") != authz.RoleBuyer {
		t.Errorf("expected fallback to RoleBuyer")
	}
}

func TestUserRolesCarryRecommendationsAndAI(t *testing.T) {
	for _, role := range []string{authz.RoleBuyer, authz.RoleSeller, authz.RoleAdmin} {
		got := map[string]bool{}
		for _, s := range authz.ScopesForRoles([]string{role}) {
			got[s] = true
		}
		for _, want := range []string{"recommendations:read", "ai:use"} {
			if !got[want] {
				t.Errorf("role %s missing scope %s", role, want)
			}
		}
	}
}

// order.admin is a role scope held by the admin role and no other (authz-residuals-2).
func TestOrderAdminIsAdminOnly(t *testing.T) {
	held := func(role, scope string) bool {
		for _, s := range authz.ScopesForRoles([]string{role}) {
			if s == scope {
				return true
			}
		}
		return false
	}
	has := func(role string) bool { return held(role, "order.admin") }
	for _, r := range []string{authz.RoleSeller, authz.RoleBuyer} {
		if held(r, "admin") {
			t.Fatalf("%s role must not be issued admin", r)
		}
	}
	if !has(authz.RoleAdmin) {
		t.Fatal("admin role must be issued order.admin")
	}
	for _, r := range []string{authz.RoleSeller, authz.RoleBuyer} {
		if has(r) {
			t.Fatalf("%s role must not be issued order.admin", r)
		}
	}
}

func TestPromotionAdminIsAdminOnly(t *testing.T) {
	has := func(role string) bool {
		for _, s := range authz.ScopesForRoles([]string{role}) {
			if s == "promotion.admin" {
				return true
			}
		}
		return false
	}
	if !has(authz.RoleAdmin) {
		t.Fatal("admin role must be issued promotion.admin")
	}
	for _, r := range []string{authz.RoleSeller, authz.RoleBuyer} {
		if has(r) {
			t.Fatalf("%s role must not be issued promotion.admin", r)
		}
		for _, s := range authz.ScopesForRoles([]string{r}) {
			if s == "admin" {
				t.Fatalf("%s role must not be issued admin", r)
			}
		}
	}
}

func TestAdminTokenScopesIncludeAllAdminMarkers(t *testing.T) {
	got := map[string]bool{}
	for _, s := range authz.ScopesForUser([]string{authz.RoleAdmin}, authz.StatusActive, nil) {
		got[s] = true
	}
	for _, want := range []string{"admin", "order.admin", "promotion.admin"} {
		if !got[want] {
			t.Fatalf("admin token scopes miss %q: %v", want, got)
		}
	}
}
