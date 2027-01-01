package order_test

import (
	"context"
	"testing"

	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

func variantListing() *listingv1.Listing {
	return &listingv1.Listing{
		Id: "l1", Title: "Áo", Price: 500000, SellerId: "s1", ImageKeys: []string{"listing.jpg", "other.jpg"},
		Variants: []*listingv1.Variant{
			{Id: "full", Name: "Đỏ", Price: 400000, ImageUrl: "variant.jpg"},
			{Id: "bare", Name: "Xanh"},
		},
	}
}

func TestAddedVariantFallsBackToItsListing(t *testing.T) {
	noImages := variantListing()
	noImages.ImageKeys = nil
	for _, tc := range []struct {
		name, variant string
		listing       *listingv1.Listing
		want          store.CartItem
	}{
		{"own values", "full", variantListing(), store.CartItem{VariantName: "Đỏ", UnitPrice: 400000, ImageURL: "variant.jpg"}},
		{"listing price and image", "bare", variantListing(), store.CartItem{VariantName: "Xanh", UnitPrice: 500000, ImageURL: "listing.jpg"}},
		{"no image anywhere", "bare", noImages, store.CartItem{VariantName: "Xanh", UnitPrice: 500000}},
		{"no variant", "", variantListing(), store.CartItem{UnitPrice: 500000, ImageURL: "listing.jpg"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := newFlashCart(t, &flashDomain{listings: map[string]*listingv1.Listing{"l1": tc.listing}}, nil)

			items, _, err := svc.AddToCart(context.Background(), "b1", "l1", tc.variant, 1)

			if err != nil || len(items) != 1 {
				t.Fatalf("cart = %+v, %v; want one line", items, err)
			}
			got, want := items[0], tc.want
			want.ID, want.UserID, want.ListingID, want.VariantID = got.ID, "b1", "l1", tc.variant
			want.Title, want.SellerID, want.Quantity = "Áo", "s1", 1
			if got != want {
				t.Errorf("line = %+v, want %+v", got, want)
			}
		})
	}
}

func TestAddToCartQuantityBelowOneIsOneAndRepeatsAddUp(t *testing.T) {
	for _, tc := range []struct {
		name string
		adds []int32
		want int32
	}{
		{"zero", []int32{0}, 1},
		{"negative", []int32{-3}, 1},
		{"twice", []int32{2, 2}, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := newFlashCart(t, &flashDomain{listings: map[string]*listingv1.Listing{"l1": variantListing()}}, nil)
			var items []store.CartItem
			for _, q := range tc.adds {
				var err error
				if items, _, err = svc.AddToCart(context.Background(), "b1", "l1", "full", q); err != nil {
					t.Fatal(err)
				}
			}
			if len(items) != 1 || items[0].Quantity != tc.want {
				t.Fatalf("cart = %+v, want one line with quantity %d", items, tc.want)
			}
		})
	}
}

func TestAddToCartWithoutAListingInTheAnswerAddsNothing(t *testing.T) {
	carts := fake.NewInMemoryCartRepository()
	svc := newCart(t, carts, &mockOrderServiceRepo{}, &flashDomain{listings: map[string]*listingv1.Listing{"l1": nil}}, nil)

	if _, _, err := svc.AddToCart(context.Background(), "b1", "l1", "", 1); err == nil {
		t.Error("an answer without a listing was accepted")
	}
	if items, err := carts.GetCart(context.Background(), "b1"); err != nil || len(items) != 0 {
		t.Errorf("cart = %+v, %v; want empty", items, err)
	}
}

func (f *flashDomain) ReturnStock(context.Context, *listingv1.ReturnStockRequest, ...grpc.CallOption) (*listingv1.ReturnStockResponse, error) {
	return &listingv1.ReturnStockResponse{}, nil
}
