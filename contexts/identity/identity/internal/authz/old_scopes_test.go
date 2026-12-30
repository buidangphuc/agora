package authz_test

import (
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/authz"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func TestNoRoleHoldsAnOldScope(t *testing.T) {
	old := []string{"admin", "order.admin", "promotion.admin"}
	for _, role := range []string{authz.RoleBuyer, authz.RoleSeller, authz.RoleAdmin, authz.RoleLabeler, authz.RoleStaff} {
		for _, status := range []string{authz.StatusActive, "restricted"} {
			got := authz.ScopesForUser([]string{role}, status, []string{"admin", "order.admin", "promotion.admin"})
			for _, s := range old {
				if slices.Contains(got, s) {
					t.Errorf("%s %s holds %s", status, role, s)
				}
			}
		}
	}
	owner := authz.ScopesForUser([]string{authz.RoleAdmin}, authz.StatusActive, nil)
	for _, name := range staffperm.All() {
		if !slices.Contains(owner, name) {
			t.Errorf("owner lacks %s", name)
		}
	}
	seen := map[string]bool{}
	for _, s := range owner {
		if seen[s] {
			t.Errorf("owner holds %s twice", s)
		}
		seen[s] = true
	}
}
