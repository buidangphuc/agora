package authz_test

import (
	"reflect"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/authz"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func scopeSet(s []string) map[string]bool {
	m := map[string]bool{}
	for _, x := range s {
		m[x] = true
	}
	return m
}

func TestLabelerTokenCarriesExactlyOneScope(t *testing.T) { // scenario: A labeler token carries exactly one scope
	got := authz.ScopesForUser([]string{"labeler"}, authz.StatusActive, nil)
	if !reflect.DeepEqual(got, []string{"eval.label"}) {
		t.Fatalf("labeler scopes = %v, want [eval.label]", got)
	}
	set := scopeSet(got)
	for _, banned := range []string{"ai:use", "listing.read", "search:read", "admin"} {
		if set[banned] {
			t.Fatalf("labeler token must not carry %q", banned)
		}
	}
}

func TestNormalizeRoleFallsBackToBuyer(t *testing.T) { // scenario: Unknown and admin role inputs still fall back to buyer
	for _, in := range []string{"admin", "labeler", "LABELER", "", "moderator"} {
		if got := authz.NormalizeRole(in); got != authz.RoleBuyer {
			t.Errorf("NormalizeRole(%q) = %q, want buyer", in, got)
		}
	}
}

func TestAdminTokenCarriesEvalScopes(t *testing.T) { // scenario: An admin token carries the eval scopes
	set := scopeSet(authz.ScopesForUser([]string{authz.RoleAdmin}, authz.StatusActive, nil))
	for _, want := range []string{"eval.label", "eval.admin", "admin", "order.admin", "promotion.admin", "recommendations:read", "ai:use"} {
		if !set[want] {
			t.Errorf("admin token misses %q", want)
		}
	}
}

func TestBuyerAndSellerCarryNoEvalScope(t *testing.T) { // scenario: Buyer and seller tokens carry no eval scope
	for _, role := range []string{authz.RoleBuyer, authz.RoleSeller} {
		set := scopeSet(authz.ScopesForUser([]string{role}, authz.StatusActive, nil))
		for _, banned := range []string{"eval.label", "eval.admin"} {
			if set[banned] {
				t.Errorf("%s token must not carry %q", role, banned)
			}
		}
	}
}

func TestDeletedAdminLosesEveryScope(t *testing.T) { // scenario: A deleted admin loses every scope including the eval scopes
	got := authz.ScopesForUser([]string{authz.RoleAdmin}, store.StatusDeleted, nil)
	if len(got) != 0 {
		t.Fatalf("deleted admin scopes = %v, want empty", got)
	}
}
