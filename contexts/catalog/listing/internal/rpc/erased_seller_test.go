package rpc_test

import (
	"context"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/rpc"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

var errErased = fmt.Errorf("lock seller 6f9619ff: %w", store.ErrSellerErased)

type erasedListingRepo struct {
	*storetest.InMemoryListingRepository
}

func (erasedListingRepo) CreateCapped(context.Context, store.Listing, int64) (store.Listing, error) {
	return store.Listing{}, errErased
}

type erasedBundleRepo struct {
	*storetest.InMemoryBundleRepository
}

func (erasedBundleRepo) Create(context.Context, store.Bundle) (store.Bundle, error) {
	return store.Bundle{}, errErased
}

// Scenario: The refusal is a permission error
func TestWritesOfAnErasedSellerArePermissionDenied(t *testing.T) {
	listings := erasedListingRepo{storetest.NewInMemoryListingRepository(
		store.Listing{ID: "l1", SellerID: "seller_a", Price: 1000},
		store.Listing{ID: "l2", SellerID: "seller_a", Price: 1000},
	)}
	shops := failingStorefrontRepo{InMemoryStorefrontRepository: storetest.NewInMemoryStorefrontRepository(), err: errErased}
	h := rpc.NewListingHandler(listing.NewListingService(listings), nil, nil).
		WithBundles(listing.NewBundleService(erasedBundleRepo{storetest.NewInMemoryBundleRepository()}, listings)).
		WithStorefront(listing.NewStorefrontService(shops, "http://localhost:9000/listing-images"))
	ctx := typedCtx("seller_a", "user", "listing.read", "listing.write")

	calls := map[string]func() error{
		"CreateListing": func() error {
			_, err := h.CreateListing(ctx, &listingv1.CreateListingRequest{Listing: &listingv1.Listing{
				Title: "x", Price: 1000, Stock: 1, Currency: "VND",
			}})
			return err
		},
		"CreateBundle": func() error {
			_, err := h.CreateBundle(ctx, &listingv1.CreateBundleRequest{
				Title: "b", ListingIds: []string{"l1", "l2"}, BundlePrice: 1500,
			})
			return err
		},
		"UpsertStorefront": func() error {
			_, err := h.UpsertStorefront(ctx, &listingv1.UpsertStorefrontRequest{
				Storefront: &listingv1.Storefront{Slug: "shop-a"},
			})
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			st := status.Convert(call())
			if st.Code() != codes.PermissionDenied || st.Message() != "account no longer exists" {
				t.Errorf("got %v %q, want PermissionDenied %q", st.Code(), st.Message(), "account no longer exists")
			}
		})
	}
}
