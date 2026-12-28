package authz_test

import (
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/authz"
)

func TestTheScopesOfAShop(t *testing.T) {
	for role, want := range map[string]struct{ read, write bool }{
		authz.RoleBuyer:   {read: true},
		authz.RoleSeller:  {read: true, write: true},
		authz.RoleAdmin:   {read: true, write: true},
		authz.RoleStaff:   {read: true},
		authz.RoleLabeler: {},
	} {
		got := authz.ScopesForRoles([]string{role})
		if has := slices.Contains(got, "shop.read"); has != want.read {
			t.Errorf("%s holds shop.read = %v, want %v", role, has, want.read)
		}
		if has := slices.Contains(got, "shop.write"); has != want.write {
			t.Errorf("%s holds shop.write = %v, want %v", role, has, want.write)
		}
		if slices.Contains(got, "shop.import") {
			t.Errorf("%s holds shop.import", role)
		}
	}
	if got := authz.ScopesForRoles([]string{authz.RoleLabeler}); !slices.Equal(got, []string{"eval.label"}) {
		t.Errorf("labeler = %v, want only eval.label", got)
	}
}

func TestARestrictedSellerCannotManageTheShop(t *testing.T) {
	for _, status := range []string{"restricted", "suspended", "unknown"} {
		got := authz.ScopesForUser([]string{authz.RoleSeller}, status, nil)
		if slices.Contains(got, "shop.write") || slices.Contains(got, "listing.write") {
			t.Errorf("status %q keeps a right to sell: %v", status, got)
		}
		if !slices.Contains(got, "shop.read") {
			t.Errorf("status %q lost shop.read: %v", status, got)
		}
	}
}
