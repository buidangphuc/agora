package authz_test

import (
	"sort"
	"testing"

	"github.com/buidangphuc/team-identity/internal/authz"
)

// enforcedScope is a scope some service checks (RequireScopes / ensure_scopes) on behalf of
// a signed-in user. Keep this list in step with the services: a new scope gate added in any
// service must be declared here, and this test then proves identity can actually issue it.
type enforcedScope struct {
	scope   string
	service string
}

var enforcedScopes = []enforcedScope{
	{"listing.read", "team-domain"},
	{"listing.write", "team-domain, team-payment (seller-bound wallet/payout/refund), team-analytics, team-promotion (ad campaigns)"},
	{"search:read", "team-search"},
	{"search:write", "team-search"},
	{"engagement:read", "team-engagement"},
	{"engagement:write", "team-engagement"},
	{"recommendations:read", "team-ai"},
	{"ai:use", "team-ai"},
	{"order.admin", "team-order (ForceFailSaga with admin; admin override on GetOrder, GetSagaState, UpdateOrderStatus, shipment and return RPCs)"},
	{"promotion.admin", "team-promotion (admin-only voucher and campaign RPCs with admin; admin branch of CreateVoucher, CreateCampaign and CreateAdCampaign), team-gateway edge policy"},
	{"eval.label", "team-eval"},
	{"eval.admin", "team-eval"},
	{"admin", "team-gateway edge policy, team-engagement, team-verification, team-audit, team-promotion, team-payment, team-analytics, team-domain (admin-only RPCs and ownership overrides)"},
}

// serviceOnlyScopes are enforced by a service but deliberately granted to no user role;
// they live only on a service principal (design D9).
var serviceOnlyScopes = []enforcedScope{
	{"inventory.write", "reserved for team-domain stock RPCs; today they gate on SERVICE + listing.write (authz-hardening-wave2)"},
	{"order.read", "team-order (GetOrder for a service principal, held by team-payment and team-engagement)"},
	{"promotion.reserve", "team-promotion (ValidateAndReserve service path, CommitReservation, ReleaseReservation; held by service-team-order)"},
	{"audit.write", "team-audit (WriteAuditEvent; held by any audit-producing service)"},
	{"identity.read", "team-identity (GetPublicProfiles for a service principal, held by team-notification)"},
	{"features.read", "team-analytics FeatureService GetOnlineFeatures/DescribeFeatures (held by service-team-ai)"},
	{"features.dataset", "team-analytics FeatureService BuildDataset/GetDatasetBuild (held by service-platform-recsys, the recsys trainer)"},
	{"consent.read", "team-identity ConsentLookupService GetUserConsent (held by service-team-eval)"},
	{"eval.run", "team-eval run RPCs (held by service-team-ai)"},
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
	for _, sc := range []string{"consent.read", "eval.run"} {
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
	roles := []string{authz.RoleBuyer, authz.RoleSeller, authz.RoleAdmin, authz.RoleLabeler}
	if missing := uncoveredScopes(enforcedScopes, roles); len(missing) > 0 {
		t.Fatalf("scopes enforced by a service but granted to no role: %v", missing)
	}
}

func TestCoverageCheckNamesAnUngrantedScope(t *testing.T) {
	declared := append(append([]enforcedScope{}, enforcedScopes...), enforcedScope{"ghost:write", "team-ghost"})
	missing := uncoveredScopes(declared, []string{authz.RoleBuyer, authz.RoleSeller, authz.RoleAdmin, authz.RoleLabeler})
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
	for _, role := range []string{authz.RoleBuyer, authz.RoleSeller, authz.RoleAdmin, authz.RoleLabeler} {
		for _, s := range authz.ScopesForRoles([]string{role}) {
			for _, so := range serviceOnlyScopes {
				if s == so.scope {
					t.Errorf("role %s must not be granted service-only scope %s (%s)", role, s, so.service)
				}
			}
		}
	}
	all := authz.ScopesForRoles([]string{authz.RoleBuyer, authz.RoleSeller, authz.RoleAdmin, authz.RoleLabeler})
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
