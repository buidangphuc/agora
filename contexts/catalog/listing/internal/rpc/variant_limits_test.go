package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/rpc"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

const highestVariantPrice = 1_000_000_000_000

func variantHandler(stock int32) (*rpc.ListingHandler, *storetest.InMemoryListingRepository) {
	repo := storetest.NewInMemoryListingRepository(store.Listing{
		ID: "L-1", Title: "Phone", Currency: "VND", Price: 100, Status: "published", SellerID: "seller-a",
		Variants: []store.Variant{{ID: "V1", Name: "Red", Price: 100, Stock: stock}},
	})
	svc := listing.NewListingServiceWithOutbox(repo, storetest.NewInMemoryTxWriter(repo)).WithAudit(auditx.NewGate(&metaAudit{}, nil))
	return rpc.NewListingHandler(svc, nil, nil), repo
}

func variantUpdate(variants ...*listingv1.Variant) *listingv1.UpdateListingRequest {
	return &listingv1.UpdateListingRequest{Listing: &listingv1.Listing{
		Id: "L-1", Title: "Phone", Currency: "VND", Price: 100, Status: listingv1.ListingStatus_LISTING_STATUS_PUBLISHED, Variants: variants,
	}}
}

func TestCreateListingVariantPriceMaximum(t *testing.T) {
	h, repo := createHandler(t)
	over := okListing()
	over.Variants = []*listingv1.Variant{{Options: named("ok"), Price: 100}, {Options: named("over"), Price: highestVariantPrice + 1}}
	if _, err := h.CreateListing(ownerCtx(), createReq(over)); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("one above the maximum: code = %v (%v), want InvalidArgument", status.Code(err), err)
	}
	if n := countBySeller(t, repo); n != 0 {
		t.Fatalf("rows written = %d, want 0", n)
	}
	highest := okListing()
	highest.Variants = []*listingv1.Variant{{Options: named("highest"), Price: highestVariantPrice}}
	resp, err := h.CreateListing(ownerCtx(), createReq(highest))
	if err != nil || resp.GetListing().GetVariants()[0].GetPrice() != highestVariantPrice {
		t.Fatalf("maximum: %+v (%v), want it stored", resp.GetListing().GetVariants(), err)
	}
}

func TestUpdateListingVariantPriceMaximum(t *testing.T) {
	for name, ctx := range map[string]context.Context{"owner": ownerCtx(), "admin": adminCtx()} {
		t.Run(name, func(t *testing.T) {
			h, repo := variantHandler(5)
			for _, over := range []*listingv1.UpdateListingRequest{
				variantUpdate(&listingv1.Variant{Id: "V1", Options: named("Red"), Price: highestVariantPrice + 1}),
				variantUpdate(&listingv1.Variant{Id: "V1", Options: named("Red"), Price: 100}, &listingv1.Variant{Options: named("Blue"), Price: highestVariantPrice + 1}),
			} {
				if _, err := h.UpdateListing(ctx, over); status.Code(err) != codes.InvalidArgument {
					t.Fatalf("one above the maximum: code = %v (%v), want InvalidArgument", status.Code(err), err)
				}
			}
			if got, _ := repo.Get(t.Context(), "L-1"); len(got.Variants) != 1 || got.Variants[0].Price != 100 {
				t.Fatalf("variants after the refusals = %+v, want them unchanged", got.Variants)
			}
			highest := variantUpdate(
				&listingv1.Variant{Id: "V1", Options: named("Red"), Price: highestVariantPrice},
				&listingv1.Variant{Options: named("Blue"), Price: highestVariantPrice},
			)
			if _, err := h.UpdateListing(ctx, highest); err != nil {
				t.Fatalf("maximum: %v", err)
			}
			got, _ := repo.Get(t.Context(), "L-1")
			if len(got.Variants) != 2 || got.Variants[0].Price != highestVariantPrice || got.Variants[1].Price != highestVariantPrice {
				t.Fatalf("variants = %+v, want both at the maximum", got.Variants)
			}
		})
	}
}
