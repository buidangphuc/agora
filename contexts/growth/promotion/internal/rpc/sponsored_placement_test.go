package rpc_test

import (
	"testing"

	"google.golang.org/grpc/codes"

	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func TestListSponsoredSlotsReadsTheTypedPlacement(t *testing.T) {
	r := startRig(t, rigOpts{})
	if _, err := r.ads.CreateAdCampaign(sellerCtx(t), &promotionv1.CreateAdCampaignRequest{ListingId: "l1", Bid: 1000, Budget: 5000}); err != nil {
		t.Fatalf("seed campaign: %v", err)
	}
	resp, err := r.ads.ListSponsoredSlots(anonCtx(t), &promotionv1.ListSponsoredSlotsRequest{
		AdPlacement: promotionv1.AdPlacement_AD_PLACEMENT_HOME, Limit: 2,
	})
	if err != nil || len(resp.GetSlots()) != 1 || len(resp.GetListingIds()) != 0 {
		t.Fatalf("home = %+v, %v; want one slot", resp, err)
	}
	resp, err = r.ads.ListSponsoredSlots(anonCtx(t), &promotionv1.ListSponsoredSlotsRequest{
		AdPlacement: promotionv1.AdPlacement_AD_PLACEMENT_SEARCH, Placement: "home", Limit: 2, //nolint:staticcheck
	})
	if err != nil || len(resp.GetSlots()) != 0 {
		t.Fatalf("search without a category = %+v, %v; want no slot", resp, err)
	}
	_, err = r.ads.ListSponsoredSlots(anonCtx(t), &promotionv1.ListSponsoredSlotsRequest{AdPlacement: 99, Placement: "home"}) //nolint:staticcheck
	if code(err) != codes.InvalidArgument {
		t.Fatalf("unknown ad_placement: %v, want InvalidArgument", err)
	}
}
