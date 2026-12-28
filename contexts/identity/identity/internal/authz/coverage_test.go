package authz_test

import (
	"sort"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/authz"
)

// enforcedScope is a scope some service checks (RequireScopes / ensure_scopes) on behalf of
// a signed-in user. Keep this list in step with the services: a new scope gate added in any
// service must be declared here, and this test then proves identity can actually issue it.
type enforcedScope struct {
	scope   string
	service string
}

var enforcedScopes = []enforcedScope{
	{"listing.read", "listing"},
	{"listing.write", "listing, payment (seller-bound wallet/payout/refund), analytics, promotion (ad campaigns)"},
	{"shop.read", "shop"},
	{"shop.write", "shop"},
	{"search:read", "search"},
	{"search:write", "search"},
	{"engagement:read", "engagement"},
	{"engagement:write", "engagement"},
	{"recommendations:read", "ai"},
	{"ai:use", "ai"},
	{"order.admin", "order (ForceFailSaga with admin; admin override on GetOrder, GetSagaState, UpdateOrderStatus, shipment and return RPCs)"},
	{"promotion.admin", "promotion (admin-only voucher and campaign RPCs with admin; admin branch of CreateVoucher, CreateCampaign and CreateAdCampaign), gateway edge policy"},
	{"eval.label", "eval"},
	{"eval.admin", "eval"},
	{"voucher.view", "promotion, admin app"},
	{"voucher.edit", "promotion, gateway edge policy"},
	{"campaign.view", "promotion, gateway edge policy"},
	{"campaign.edit", "promotion, gateway edge policy"},
	{"shop.view", "shop, gateway edge policy"},
	{"shop.suspend", "shop, gateway edge policy"},
	{"staff.manage", "identity StaffService, gateway edge policy"},
	{"kyc.view", "verification, gateway edge policy"},
	{"kyc.open_document", "verification, gateway edge policy"},
	{"kyc.decide", "verification, gateway edge policy"},
	{"user.view", "identity AccountAdminService, gateway edge policy"},
	{"user.set_status", "identity AccountAdminService, gateway edge policy"},
	{"admin", "gateway edge policy, engagement, verification, audit, promotion, payment, analytics, listing (admin-only RPCs and ownership overrides)"},
}

// serviceOnlyScopes are enforced by a service but deliberately granted to no user role;
// they live only on a service principal (design D9).
var serviceOnlyScopes = []enforcedScope{
	{"inventory.write", "reserved for listing stock RPCs; today they gate on SERVICE + listing.write (authz-hardening-wave2)"},
	{"order.read", "order (GetOrder for a service principal, held by payment and engagement)"},
	{"promotion.reserve", "promotion (ValidateAndReserve service path, CommitReservation, ReleaseReservation; held by service-order)"},
	{"audit.write", "audit (WriteAuditEvent; held by any audit-producing service)"},
	{"identity.read", "identity (GetPublicProfiles for a service principal, held by notification, engagement and chat)"},
	{"identity.mail", "identity AccountMailService IssueAccountMail (held by service-notification)"},
	{"features.read", "analytics FeatureService GetOnlineFeatures/DescribeFeatures (held by service-ai)"},
	{"features.dataset", "analytics FeatureService BuildDataset/GetDatasetBuild (held by service-recsys, the recsys trainer)"},
	{"consent.read", "identity ConsentLookupService GetUserConsent (held by service-eval)"},
	{"eval.run", "eval run RPCs (held by service-ai)"},
	{"shop.import", "shop ImportShop (held by service-listing)"},
}

// serviceOnlyHeld returns every (role, scope) pair in the given role table that grants a
// service-only scope; a correct table yields none.
func serviceOnlyHeld(table map[string][]string) []string {
	var held []string
	for role, scopes := range table {
		for _, s := range scopes {
			for _, so := range serviceOnlyScopes {
				if s == so.scope {
					held = append(held, role+":"+s)
				}
			}
		}
	}
	return held
}

// A user role holding features.read or features.dataset must be detected.
func TestServiceOnlyGuardCatchesFeatureScopes(t *testing.T) {
	for _, sc := range []string{"features.read", "features.dataset"} {
		got := serviceOnlyHeld(map[string][]string{"buyer": {"listing.read", sc}})
		if len(got) != 1 || got[0] != "buyer:"+sc {
			t.Fatalf("guard missed %s granted to a role: %v", sc, got)
		}
	}
	for _, sc := range []string{"consent.read", "eval.run", "shop.import"} {
		got := serviceOnlyHeld(map[string][]string{"labeler": {"eval.label", sc}})
		if len(got) != 1 || got[0] != "labeler:"+sc {
			t.Fatalf("guard missed %s granted to labeler: %v", sc, got)
		}
	}
	if got := serviceOnlyHeld(map[string][]string{"buyer": {"listing.read"}}); len(got) != 0 {
		t.Fatalf("false positive: %v", got)
	}
}

// uncoveredScopes returns every declared scope that none of the roles is granted.
func uncoveredScopes(declared []enforcedScope, roles []string) []string {
	granted := map[string]bool{}
	for _, s := range authz.ScopesForRoles(roles) {
		granted[s] = true
	}
	var missing []string
	for _, e := range declared {
		if !granted[e.scope] {
			missing = append(missing, e.scope+" (enforced by "+e.service+")")
		}
	}
	sort.Strings(missing)
	return missing
}

func TestEveryEnforcedScopeIsGrantedToSomeRole(t *testing.T) {
	roles := []string{authz.RoleBuyer, authz.RoleSeller, authz.RoleAdmin, authz.RoleLabeler, authz.RoleStaff}
	if missing := uncoveredScopes(enforcedScopes, roles); len(missing) > 0 {
		t.Fatalf("scopes enforced by a service but granted to no role: %v", missing)
	}
}

func TestCoverageCheckNamesAnUngrantedScope(t *testing.T) {
	declared := append(append([]enforcedScope{}, enforcedScopes...), enforcedScope{"ghost:write", "team-ghost"})
	missing := uncoveredScopes(declared, []string{authz.RoleBuyer, authz.RoleSeller, authz.RoleAdmin, authz.RoleLabeler, authz.RoleStaff})
	if len(missing) != 1 || missing[0] != "ghost:write (enforced by team-ghost)" {
		t.Fatalf("expected the ungranted scope to be named, got %v", missing)
	}
}

func TestServiceOnlyScopesGrantedToNoRole(t *testing.T) { // scenario: The service-only scopes are granted to no role
	declared := map[string]bool{}
	for _, so := range serviceOnlyScopes {
		declared[so.scope] = true
	}
	for _, sc := range []string{"consent.read", "eval.run"} {
		if !declared[sc] {
			t.Fatalf("%s must be declared in serviceOnlyScopes", sc)
		}
	}
	for _, role := range []string{authz.RoleBuyer, authz.RoleSeller, authz.RoleAdmin, authz.RoleLabeler, authz.RoleStaff} {
		for _, s := range authz.ScopesForRoles([]string{role}) {
			for _, so := range serviceOnlyScopes {
				if s == so.scope {
					t.Errorf("role %s must not be granted service-only scope %s (%s)", role, s, so.service)
				}
			}
		}
	}
	all := authz.ScopesForRoles([]string{authz.RoleBuyer, authz.RoleSeller, authz.RoleAdmin, authz.RoleLabeler, authz.RoleStaff})
	for _, s := range all {
		for _, so := range serviceOnlyScopes {
			if s == so.scope {
				t.Fatalf("service-only scope %s is granted by the role table", s)
			}
		}
	}
}

// Scenario: Anonymous and service principals cannot record consent
// Scenario: Anonymous caller cannot list
// PrivacyService is principal-scoped: every RPC is user-principal-only and none is public, so no role needs a
// dedicated scope and an anonymous or service caller is refused by the handler's RequireUser.
func TestPrivacyServiceRPCsAreUserOnlyAndNeverPublic(t *testing.T) {
	const prefix = "/platform.identity.v1.PrivacyService/"
	for _, m := range []string{"RecordConsent", "ListMyConsents", "RequestAccountDeletion", "CancelAccountDeletion", "GetAccountDeletionStatus", "ExportMyData"} {
		if !authz.IsUserOnlyRPC(prefix + m) {
			t.Errorf("PrivacyService/%s must be user-principal-only", m)
		}
		if authz.IsPublicRPC(prefix + m) {
			t.Errorf("PrivacyService/%s must not be public", m)
		}
	}
	for _, m := range []string{
		"/platform.identity.v1.AuthService/Register",
		"/platform.identity.v1.AuthService/Login",
		"/platform.identity.v1.AccountAdminService/ListUsers",
		"/platform.identity.v1.PrivacyService/Unknown",
		"/platform.identity.v1.PrivacyServiceX/RecordConsent",
		"",
	} {
		if authz.IsUserOnlyRPC(m) {
			t.Errorf("%q must not be classified user-only", m)
		}
	}
	for _, role := range []string{authz.RoleBuyer, authz.RoleSeller, authz.RoleAdmin} {
		for _, s := range authz.ScopesForRoles([]string{role}) {
			if s == "consent.write" || s == "privacy.write" {
				t.Errorf("role %s must not need a privacy scope, got %s", role, s)
			}
		}
	}
}

// Scenario: Account email: An unknown, used or expired link is refused with one error
// Scenario: Password reset: The gateway forwards the reset calls without a session
func TestAccountEmailRPCClasses(t *testing.T) {
	const prefix = "/platform.identity.v1."
	for rpc, want := range map[string]struct{ public, userOnly bool }{
		"AuthService/ConfirmEmail":            {public: true},
		"AuthService/RequestPasswordReset":    {public: true},
		"AuthService/ResetPassword":           {public: true},
		"AuthService/SetMyEmail":              {userOnly: true},
		"AuthService/ResendEmailVerification": {userOnly: true},
		"AuthService/UpdateMyProfile":         {userOnly: true},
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
