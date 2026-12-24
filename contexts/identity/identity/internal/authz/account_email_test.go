package authz_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/authz"
)

// Scenario: Account email: Other callers cannot get a link token
func TestIdentityMailScopeBelongsToNotificationOnly(t *testing.T) {
	for _, p := range []string{"service-notification", "service-eval", "service-ai", "service-order", ""} {
		if got, want := holds(p, "identity.mail"), p == "service-notification"; got != want {
			t.Errorf("%q holds identity.mail = %v, want %v", p, got, want)
		}
	}
	declared := false
	for _, so := range serviceOnlyScopes {
		declared = declared || so.scope == "identity.mail"
	}
	if !declared {
		t.Error("identity.mail must be declared in serviceOnlyScopes")
	}
	for _, s := range authz.ScopesForRoles([]string{authz.RoleBuyer, authz.RoleSeller, authz.RoleAdmin, authz.RoleLabeler}) {
		if s == "identity.mail" {
			t.Error("a user role holds identity.mail")
		}
	}
}

// Scenario: Account email: An unknown, used or expired link is refused with one error
func TestAccountEmailRPCClasses(t *testing.T) {
	const prefix = "/platform.identity.v1."
	for rpc, want := range map[string]struct{ public, userOnly bool }{
		"AuthService/ConfirmEmail":            {public: true},
		"AuthService/SetMyEmail":              {userOnly: true},
		"AuthService/ResendEmailVerification": {userOnly: true},
		"AccountMailService/IssueAccountMail": {},
	} {
		if got := authz.IsPublicRPC(prefix + rpc); got != want.public {
			t.Errorf("IsPublicRPC(%s) = %v, want %v", rpc, got, want.public)
		}
		if got := authz.IsUserOnlyRPC(prefix + rpc); got != want.userOnly {
			t.Errorf("IsUserOnlyRPC(%s) = %v, want %v", rpc, got, want.userOnly)
		}
	}
}
