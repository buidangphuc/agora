package rpc_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/rpc"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

func TestOnlyAServiceReadsReservations(t *testing.T) {
	repo := storetest.NewInMemoryListingRepository(store.Listing{ID: "L1", Stock: 5, SellerID: "s", Status: "published"})
	if err := repo.ReserveStockIdempotent(t.Context(), "r1", "L1", "", 2, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	h := rpc.NewListingHandler(listing.NewListingService(repo), nil, nil)
	service := typedCtx("service-order", "service", "listing.write")
	for name, tc := range map[string]struct {
		ctx  context.Context
		ids  []string
		want codes.Code
	}{
		"visitor":                   {t.Context(), []string{"r1"}, codes.Unauthenticated},
		"seller":                    {typedCtx("s", "user", "listing.write"), []string{"r1"}, codes.PermissionDenied},
		"service without the scope": {typedCtx("service-x", "service", "listing.read"), []string{"r1"}, codes.PermissionDenied},
		"no id":                     {service, nil, codes.InvalidArgument},
		"201 ids":                   {service, make([]string, 201), codes.InvalidArgument},
	} {
		if _, err := h.BatchGetReservations(tc.ctx, &listingv1.BatchGetReservationsRequest{ReservationIds: tc.ids}); code(err) != tc.want {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
	resp, err := h.BatchGetReservations(service, &listingv1.BatchGetReservationsRequest{ReservationIds: []string{"r1", "r2"}})
	if err != nil || len(resp.GetReservations()) != 1 {
		t.Fatalf("reservations = %v, %v; want one", resp, err)
	}
	if got := resp.GetReservations()[0]; got.GetReservationId() != "r1" || got.GetQuantity() != 2 || got.GetStatus() != listingv1.ReservationStatus_RESERVATION_STATUS_ACTIVE {
		t.Errorf("reservation = %v", got)
	}
}
