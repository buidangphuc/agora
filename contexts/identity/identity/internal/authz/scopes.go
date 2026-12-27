// Package authz maps roles to scopes. This is deliberately a small in-code table
// (basic RBAC); it is the seam to grow into a real permission model later.
package authz

import (
	"slices"

	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

// Known roles.
const (
	RoleAdmin   = "admin"
	RoleSeller  = "seller"
	RoleBuyer   = "buyer"
	RoleLabeler = "labeler"
	RoleStaff   = "staff"
)

// roleScopes is the role → scopes table. Scopes match what services enforce via
// RequireScopes (listing.read/write, search:read/write, engagement:read/write,
// recommendations:read, ai:use, shop.read/write) plus the `admin` marker, `order.admin` (the order service admin overrides and
// ForceFailSaga) and `promotion.admin` (the promotion service admin-only voucher and campaign RPCs and the admin
// branch of its mixed RPCs; the gateway service edge policy), all granted to the admin role only.
// recommendations:read and ai:use are the ai gates (gateway-and-ai-hardening D7,
// order-domain-correctness); they are not in the gateway's public (anonymous) scope set.
//
// Nine SERVICE-ONLY scopes are deliberately granted to NO role; they live only on a
// service principal and are declared in coverage_test.go (serviceOnlyScopes):
//   - inventory.write   reserved for the listing service stock RPCs (not enforced yet: they gate on
//     a SERVICE principal with listing.write; authz-hardening-wave2 moves them here)
//   - order.read        the order service GetOrder, held by the service principals of the payment service
//     and the engagement service
//   - promotion.reserve the promotion service voucher saga RPCs and flash-sale stock holds
//     (Reserve/Commit/ReleaseFlashSaleStock), held by service-order
//   - audit.write       the audit service WriteAuditEvent, held by audit-producing services
//   - identity.read     the identity service GetPublicProfiles, held by the notification,
//     engagement and chat services
//   - identity.mail     the identity service IssueAccountMail, held by the notification service
//   - features.read     FeatureService online serving, held by service-ai
//   - features.dataset  FeatureService BuildDataset/GetDatasetBuild, held by the recsys trainer
//   - shop.import       the shop service ImportShop, held by service-listing
//
// See TestServiceOnlyScopesGrantedToNoRole.
var roleScopes = map[string][]string{
	RoleAdmin:   append([]string{"listing.read", "listing.write", "search:read", "search:write", "engagement:read", "engagement:write", "recommendations:read", "ai:use", "admin", "order.admin", "promotion.admin", "eval.label", "eval.admin", "shop.read", "shop.write"}, staffperm.All()...),
	RoleStaff:   {"listing.read", "search:read", "shop.read"},
	RoleLabeler: {"eval.label"},
	RoleSeller:  {"listing.read", "listing.write", "shop.read", "shop.write", "search:read", "search:write", "engagement:read", "engagement:write", "recommendations:read", "ai:use"},
	RoleBuyer:   {"listing.read", "shop.read", "search:read", "search:write", "engagement:read", "engagement:write", "recommendations:read", "ai:use"},
}

// ScopesForRoles returns the deduped union of scopes granted by the given roles.
func ScopesForRoles(roles []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, r := range roles {
		for _, s := range roleScopes[r] {
			if _, ok := seen[s]; ok {
				continue
			}
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	return out
}

// NormalizeRole validates a self-assignable role at registration; unknown or
// admin (seeded only) falls back to buyer.
func NormalizeRole(role string) string {
	switch role {
	case RoleSeller:
		return RoleSeller
	case RoleBuyer:
		return RoleBuyer
	default:
		return RoleBuyer
	}
}

// IsPublicRPC reports whether an identity RPC is callable without a Principal
// or scopes: the caller is not yet (or no longer) holding a valid access token.
func IsPublicRPC(fullMethod string) bool {
	switch fullMethod {
	case "/platform.identity.v1.AuthService/RefreshSession",
		"/platform.identity.v1.AuthService/Login",
		"/platform.identity.v1.AuthService/Register",
		"/platform.identity.v1.AuthService/ConfirmEmail",
		"/platform.identity.v1.AuthService/RequestPasswordReset",
		"/platform.identity.v1.AuthService/ResetPassword":
		return true
	}
	return false
}

// StatusActive is the only account status that keeps the full role scopes.
const StatusActive = "active"

// ScopesForUser returns the role scopes plus the permissions of the groups of the
// person, narrowed by account status. Fail closed: any status other than exactly
// "active" (restricted, unknown, empty) drops listing.write, shop.write and every
// permission of the staff catalogue. A group permission that the catalogue does not know, or that
// only the owner holds, is dropped. The shared role table is never mutated.
func ScopesForUser(roles []string, status string, permissions []string) []string {
	if status == "deleted" {
		return []string{}
	}
	scopes := ScopesForRoles(roles)
	for _, p := range permissions {
		if staffperm.Grantable(p) && !slices.Contains(scopes, p) {
			scopes = append(scopes, p)
		}
	}
	if status == StatusActive {
		return scopes
	}
	return slices.DeleteFunc(scopes, func(s string) bool {
		return s == "listing.write" || s == "shop.write" || staffperm.Known(s)
	})
}

// IsUserOnlyRPC reports whether an identity RPC is principal-scoped: it needs a user principal and no
// dedicated scope.
func IsUserOnlyRPC(fullMethod string) bool {
	switch fullMethod {
	case "/platform.identity.v1.AuthService/SetMyEmail",
		"/platform.identity.v1.AuthService/ResendEmailVerification",
		"/platform.identity.v1.AuthService/UpdateMyProfile",
		"/platform.identity.v1.PrivacyService/RecordConsent",
		"/platform.identity.v1.PrivacyService/ListMyConsents",
		"/platform.identity.v1.PrivacyService/RequestAccountDeletion",
		"/platform.identity.v1.PrivacyService/CancelAccountDeletion",
		"/platform.identity.v1.PrivacyService/GetAccountDeletionStatus",
		"/platform.identity.v1.PrivacyService/ExportMyData":
		return true
	}
	return false
}
