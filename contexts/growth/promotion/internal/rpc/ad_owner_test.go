package rpc_test

import (
	"slices"
	"testing"

	"google.golang.org/grpc/codes"

	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func TestOnlyTheSellerAdvertisesAListing(t *testing.T) {
	rec := &recordingAudit{}
	r := startRig(t, rigOpts{audit: rec})
	req := &promotionv1.CreateAdCampaignRequest{ListingId: "l1", Bid: 10, Budget: 100}
	everything := append(slices.Clone(staffperm.All()), "listing.write", "admin", "promotion.admin")
	if _, err := r.ads.CreateAdCampaign(authCtx(t, "owner-1", everything...), req); code(err) != codes.PermissionDenied {
		t.Fatalf("owner of the marketplace: got %v, want PermissionDenied", err)
	}
	slots, err := r.ads.ListSponsoredSlots(anonCtx(t), &promotionv1.ListSponsoredSlotsRequest{})
	if err != nil || len(slots.GetListingIds()) != 0 {
		t.Fatalf("no campaign may exist: %v %v", slots.GetListingIds(), err)
	}
	rec.requireNone(t, "owner of the marketplace")

	created, err := r.ads.CreateAdCampaign(sellerCtx(t), req)
	if err != nil {
		t.Fatalf("seller: %v", err)
	}
	id := created.GetCampaign().GetId()
	noSeller := authCtx(t, "seller-1", "admin", "promotion.admin", "campaign.edit")
	_, listErr := r.ads.ListMyAdCampaigns(noSeller, &promotionv1.ListMyAdCampaignsRequest{})
	_, pauseErr := r.ads.PauseAdCampaign(noSeller, &promotionv1.PauseAdCampaignRequest{CampaignId: id})
	_, resumeErr := r.ads.ResumeAdCampaign(noSeller, &promotionv1.ResumeAdCampaignRequest{CampaignId: id})
	for name, err := range map[string]error{"list": listErr, "pause": pauseErr, "resume": resumeErr} {
		if code(err) != codes.PermissionDenied {
			t.Errorf("%s without listing.write: got %v, want PermissionDenied", name, err)
		}
	}
	rec.requireNone(t, "ads")
}
