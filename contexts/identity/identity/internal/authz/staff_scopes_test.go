package authz_test

import (
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/authz"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func sortedScopes(s []string) []string {
	out := slices.Clone(s)
	slices.Sort(out)
	return out
}

func TestStaffPermissionsClashWithNoOtherScope(t *testing.T) {
	others := authz.ScopesForRoles([]string{authz.RoleBuyer, authz.RoleSeller, authz.RoleLabeler, authz.RoleStaff})
	for _, so := range serviceOnlyScopes {
		others = append(others, so.scope)
	}
	for _, name := range staffperm.All() {
		if slices.Contains(others, name) {
			t.Errorf("%s is in the catalogue and is another scope", name)
		}
	}
	if staffperm.Grantable(staffperm.StaffManage) {
		t.Error("staff.manage must not be grantable to a group")
	}
}

func TestTheOwnerHoldsTheWholeCatalogue(t *testing.T) {
	before := []string{"listing.read", "listing.write", "search:read", "search:write", "engagement:read", "engagement:write", "recommendations:read", "ai:use", "admin", "order.admin", "promotion.admin", "eval.label", "eval.admin", "shop.read", "shop.write"}
	got := authz.ScopesForUser([]string{authz.RoleAdmin}, "active", nil)
	want := append(slices.Clone(before), staffperm.All()...)
	if !slices.Equal(sortedScopes(got), sortedScopes(want)) {
		t.Errorf("owner scopes = %v, want %v", got, want)
	}
}

func TestOnlyAnActiveAccountHasStaffPermissions(t *testing.T) {
	groups := []string{staffperm.VoucherView, staffperm.VoucherEdit}
	visitor := []string{"listing.read", "search:read", "shop.read"}
	for _, status := range []string{"restricted", "suspended", "banned", "", "Active", "unknown"} {
		if got := authz.ScopesForUser([]string{authz.RoleStaff}, status, groups); !slices.Equal(sortedScopes(got), visitor) {
			t.Errorf("staff with status %q = %v, want %v", status, got, visitor)
		}
		for _, s := range authz.ScopesForUser([]string{authz.RoleAdmin}, status, nil) {
			if staffperm.Known(s) {
				t.Errorf("owner with status %q holds %s", status, s)
			}
		}
	}
	if got := authz.ScopesForUser([]string{authz.RoleStaff}, "deleted", groups); len(got) != 0 {
		t.Errorf("deleted = %v", got)
	}
}

func TestAStaffScopeListIsTheVisitorPlusTheGroups(t *testing.T) {
	got := authz.ScopesForUser([]string{authz.RoleStaff}, "active",
		[]string{"voucher.view", "voucher.view", "voucher.fly", "admin", "audit.write", staffperm.StaffManage})
	want := []string{"listing.read", "search:read", "shop.read", "voucher.view"}
	if !slices.Equal(sortedScopes(got), want) {
		t.Errorf("scopes = %v, want %v", got, want)
	}
	if authz.NormalizeRole(authz.RoleStaff) != authz.RoleBuyer {
		t.Error("staff must not be self-assignable")
	}
}
