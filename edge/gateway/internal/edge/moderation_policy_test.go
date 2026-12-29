package edge_test

import (
	"net/http"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

var moderationProcedures = map[string]string{
	"platform.listing.v1.ListingService/ListModerationQueue":     staffperm.ModerationView,
	"platform.listing.v1.ListingService/ModerateListing":         staffperm.ModerationDecide,
	"platform.engagement.v1.EngagementService/ListReports":       staffperm.ReportView,
	"platform.engagement.v1.EngagementService/ResolveReport":     staffperm.ReportDecide,
	"platform.engagement.v1.EngagementService/ListHiddenReviews": staffperm.ReviewView,
	"platform.engagement.v1.EngagementService/HideReview":        staffperm.ReviewHide,
	"platform.engagement.v1.EngagementService/UnhideReview":      staffperm.ReviewHide,
}

func TestModerationProceduresNeedTheirPermission(t *testing.T) {
	call := edgeWithCountingUpstream(t)
	members := []string{
		staffperm.ModerationView, staffperm.ModerationDecide, staffperm.ReportView,
		staffperm.ReportDecide, staffperm.ReviewView, staffperm.ReviewHide,
	}
	for method, permission := range moderationProcedures {
		for _, held := range members {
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
