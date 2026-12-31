package rpc_test

import (
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

func TestUpdateListingRenameIsListed(t *testing.T) {
	repo := storetest.NewInMemoryListingRepository(
		store.Listing{ID: "L-1", Title: "old", Currency: "VND", Price: 100, Status: "published", SellerID: "seller-a", Stock: 4},
		store.Listing{ID: "L-2", Title: "other", Currency: "VND", Price: 100, Status: "published", SellerID: "seller-b", Stock: 4},
	)
	client := startServer(t, repo)
	ctx, cancel := principalCtxAs(t, "seller-a", "user", "listing.read,listing.write")
	defer cancel()

	if _, err := client.UpdateListing(ctx, &listingv1.UpdateListingRequest{Listing: &listingv1.Listing{
		Id: "L-1", Title: "new", Currency: "VND", Price: 100, Stock: 4,
	}}); err != nil {
		t.Fatal(err)
	}

	got, err := client.GetListing(ctx, &listingv1.GetListingRequest{Id: "L-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got.GetListing().GetTitle() != "new" {
		t.Errorf("GetListing title = %q, want new", got.GetListing().GetTitle())
	}
	mine, err := client.ListMyListings(ctx, &listingv1.ListMyListingsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if ls := mine.GetListings(); len(ls) != 1 || ls[0].GetId() != "L-1" || ls[0].GetTitle() != "new" || ls[0].GetPrice() != 100 {
		t.Errorf("ListMyListings = %v, want L-1 titled new", ls)
	}
}

func TestReserveStockOfANonPublishedListingAnswersNotReservable(t *testing.T) {
	for _, st := range []string{"draft", "rejected"} {
		t.Run(st, func(t *testing.T) {
			repo := storetest.NewInMemoryListingRepository(store.Listing{ID: "L-1", Title: "Phone", Status: store.ListingStatus(st), SellerID: "seller-a", Stock: 5})
			client := startServer(t, repo)
			ctx, cancel := principalCtxAs(t, "service-order", "service", "listing.read,listing.write")
			defer cancel()

			_, err := client.ReserveStock(ctx, &listingv1.ReserveStockRequest{ListingId: "L-1", Quantity: 1, ReservationId: "r1"})

			if s := status.Convert(err); s.Code() != codes.FailedPrecondition || s.Message() != "listing is not reservable" {
				t.Fatalf("reserve = %v, want FailedPrecondition listing is not reservable", err)
			}
			if got, err := repo.Get(t.Context(), "L-1"); err != nil || got.Stock != 5 {
				t.Fatalf("stock = %d (%v), want 5", got.Stock, err)
			}
		})
	}
}
