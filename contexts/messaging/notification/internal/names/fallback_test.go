package names_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
)

func TestAnUnusableShopNameFallsBackToTheShopLabel(t *testing.T) {
	for name, shop := range map[string]*shopFake{
		"shop service down":    {err: status.Error(codes.Unavailable, "down")},
		"blank shop name":      {shops: []*shopv1.ShopSummary{{OwnerId: "seller-1", Name: "   "}}},
		"shop of another user": {shops: []*shopv1.ShopSummary{{OwnerId: "seller-2", Name: "Other Shop"}}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newResolver(t, shop, &identityFake{profiles: []*identityv1.PublicProfile{{UserId: "seller-1", DisplayName: "seller.one"}}})
			if got := r.ResolveSenderName(context.Background(), "seller-1", "seller-1"); got != "Shop #seller" {
				t.Fatalf("name = %q, want the label of the shop", got)
			}
			if calls, _, _ := shop.snapshot(); calls != 1 {
				t.Fatalf("shop calls = %d, want 1", calls)
			}
		})
	}
}

func TestAProfileNameIsTrimmedAndOfTheSender(t *testing.T) {
	for name, tc := range map[string]struct {
		profile *identityv1.PublicProfile
		want    string
	}{
		"padded profile name":     {&identityv1.PublicProfile{UserId: "buyer-1", DisplayName: "  an.nguyen  "}, "an.nguyen"},
		"profile of another user": {&identityv1.PublicProfile{UserId: "buyer-2", DisplayName: "buyer.two"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := newResolver(t, &shopFake{}, &identityFake{profiles: []*identityv1.PublicProfile{tc.profile}})
			if got := r.ResolveSenderName(context.Background(), "buyer-1", "seller-1"); got != tc.want {
				t.Fatalf("name = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAnUnknownSellerMeansNoShopLookup(t *testing.T) {
	lf := &shopFake{shops: []*shopv1.ShopSummary{{OwnerId: "user-1", Name: "Some Shop"}}}
	r := newResolver(t, lf, &identityFake{profiles: []*identityv1.PublicProfile{{UserId: "user-1", DisplayName: "user.one"}}})
	if got := r.ResolveSenderName(context.Background(), "user-1", ""); got != "user.one" {
		t.Fatalf("name = %q, want the profile name", got)
	}
	if calls, _, _ := lf.snapshot(); calls != 0 {
		t.Fatalf("shop calls = %d, want 0", calls)
	}
}
