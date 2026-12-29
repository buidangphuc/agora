package edge_test

import (
	"net/http"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

var disputeStaffProcedures = map[string]string{
	"platform.engagement.v1.EngagementService/ListDisputes":   staffperm.DisputeView,
	"platform.engagement.v1.EngagementService/ResolveDispute": staffperm.DisputeDecide,
}

func TestDisputeProceduresNeedTheirPermission(t *testing.T) {
	call := edgeWithCountingUpstream(t)
	for method, permission := range disputeStaffProcedures {
		for _, held := range []string{staffperm.DisputeView, staffperm.DisputeDecide} {
			scopes := []string{"listing.read", held}
			if held == permission {
				requireForwarded(t, call, method, held, scopes)
			} else {
				requireRefused(t, call, method, held, scopes, http.StatusForbidden)
			}
		}
		requireRefused(t, call, method, "admin", []string{"admin"}, http.StatusForbidden)
		requireRefused(t, call, method, "seller", []string{"listing.read", "listing.write"}, http.StatusForbidden)
		requireRefused(t, call, method, "visitor", nil, http.StatusUnauthorized)
	}
}
