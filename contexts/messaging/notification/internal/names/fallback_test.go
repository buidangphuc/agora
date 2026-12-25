package names_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

func TestAnUnusableShopNameFallsBackToTheSellersOwnProfile(t *testing.T) {
	for name, tc := range map[string]struct {
		listing *listingFake
		profile *identityv1.PublicProfile
		want    string
	}{
		"listing service down": {
			&listingFake{err: status.Error(codes.Unavailable, "down")},
			&identityv1.PublicProfile{UserId: "seller-1", DisplayName: "seller.one"}, "seller.one",
		},
		"blank shop name": {
			&listingFake{shops: []*listingv1.ShopSummary{{SellerId: "seller-1", DisplayName: "   "}}},
			&identityv1.PublicProfile{UserId: "seller-1", DisplayName: "seller.one"}, "seller.one",
		},
		"shop of another seller": {
			&listingFake{shops: []*listingv1.ShopSummary{{SellerId: "seller-2", DisplayName: "Other Shop"}}},
			&identityv1.PublicProfile{UserId: "seller-1", DisplayName: "seller.one"}, "seller.one",
		},
		"padded profile name": {
			&listingFake{},
			&identityv1.PublicProfile{UserId: "seller-1", DisplayName: "  an.nguyen  "}, "an.nguyen",
		},
		"profile of another user": {
			&listingFake{},
			&identityv1.PublicProfile{UserId: "seller-2", DisplayName: "seller.two"}, "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newResolver(t, tc.listing, &identityFake{profiles: []*identityv1.PublicProfile{tc.profile}})
			if got := r.ResolveSenderName(context.Background(), "seller-1", "seller-1"); got != tc.want {
				t.Fatalf("name = %q, want %q", got, tc.want)
			}
			if calls, _, _ := tc.listing.snapshot(); calls != 1 {
				t.Fatalf("listing calls = %d, want 1", calls)
			}
		})
	}
}

func TestAnUnknownSellerMeansNoShopLookup(t *testing.T) {
	lf := &listingFake{shops: []*listingv1.ShopSummary{{SellerId: "user-1", DisplayName: "Some Shop"}}}
	r := newResolver(t, lf, &identityFake{profiles: []*identityv1.PublicProfile{{UserId: "user-1", DisplayName: "user.one"}}})
	if got := r.ResolveSenderName(context.Background(), "user-1", ""); got != "user.one" {
		t.Fatalf("name = %q, want the profile name", got)
	}
	if calls, _, _ := lf.snapshot(); calls != 0 {
		t.Fatalf("listing calls = %d, want 0", calls)
	}
}
