package edge_test

import (
	"net/http"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

var documentAndAccountProcedures = map[string]string{
	"platform.verification.v1.VerificationService/ListKycSubmissions": staffperm.KycView,
	"platform.verification.v1.VerificationService/GetKycDocumentUrl":  staffperm.KycOpenDocument,
	"platform.verification.v1.VerificationService/ReviewKyc":          staffperm.KycDecide,
	"platform.identity.v1.AccountAdminService/ListUsers":              staffperm.UserView,
	"platform.identity.v1.AccountAdminService/SetUserStatus":          staffperm.UserSetStatus,
}

func TestDocumentAndAccountProceduresNeedTheirPermission(t *testing.T) {
	call := edgeWithCountingUpstream(t)
	members := []string{
		staffperm.KycView, staffperm.KycOpenDocument, staffperm.KycDecide, staffperm.UserView, staffperm.UserSetStatus,
	}
	for method, permission := range documentAndAccountProcedures {
		for _, held := range members {
			scopes := []string{"listing.read", held}
			if held == permission {
				requireForwarded(t, call, method, held, scopes)
			} else {
				requireRefused(t, call, method, held, scopes, http.StatusForbidden)
			}
		}
		requireRefused(t, call, method, "seller", []string{"listing.read", "listing.write"}, http.StatusForbidden)
		requireRefused(t, call, method, "admin scope only", []string{"admin"}, http.StatusForbidden)
		requireRefused(t, call, method, "visitor", nil, http.StatusUnauthorized)
	}
}
