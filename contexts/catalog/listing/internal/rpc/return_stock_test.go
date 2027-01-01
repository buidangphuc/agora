package rpc_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/rpc"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

func returned(id string, quantity int32) *listingv1.ReturnedUnits {
	return &listingv1.ReturnedUnits{ReservationId: id, Quantity: quantity}
}

func TestOnlyAServiceReturnsUnits(t *testing.T) {
	repo := storetest.NewInMemoryListingRepository(store.Listing{ID: "L1", Stock: 5, SellerID: "s", Status: "published"})
	if err := repo.ReserveStockIdempotent(t.Context(), "r1", "L1", "", 2, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := repo.CommitReservation(t.Context(), "r1"); err != nil {
		t.Fatal(err)
	}
	h := rpc.NewListingHandler(listing.NewListingService(repo), nil, nil)
	service := typedCtx("service-order", "service", "listing.write")
	stock := func() int32 {
		l, err := repo.Get(t.Context(), "L1")
		if err != nil {
			t.Fatal(err)
		}
		return l.Stock
	}
	many := make([]*listingv1.ReturnedUnits, 201)
	for i := range many {
		many[i] = returned(fmt.Sprint(i), 1)
	}
	one := []*listingv1.ReturnedUnits{returned("r1", 1)}
	for name, tc := range map[string]struct {
		ctx   context.Context
		key   string
		items []*listingv1.ReturnedUnits
		want  codes.Code
	}{
		"visitor":                   {t.Context(), "K1", one, codes.Unauthenticated},
		"seller":                    {typedCtx("s", "user", "listing.write"), "K1", one, codes.PermissionDenied},
		"service without the scope": {typedCtx("service-x", "service", "listing.read"), "K1", one, codes.PermissionDenied},
		"no key":                    {service, "", one, codes.InvalidArgument},
		"long key":                  {service, strings.Repeat("k", 201), one, codes.InvalidArgument},
		"no item":                   {service, "K1", nil, codes.InvalidArgument},
		"201 items":                 {service, "K1", many, codes.InvalidArgument},
		"no reservation":            {service, "K1", []*listingv1.ReturnedUnits{returned("", 1)}, codes.InvalidArgument},
		"named twice":               {service, "K1", []*listingv1.ReturnedUnits{returned("r1", 1), returned("r1", 1)}, codes.InvalidArgument},
		"0 units":                   {service, "K1", []*listingv1.ReturnedUnits{returned("r1", 0)}, codes.InvalidArgument},
		"unknown reservation":       {service, "K1", []*listingv1.ReturnedUnits{returned("r9", 1)}, codes.NotFound},
		"too many units":            {service, "K1", []*listingv1.ReturnedUnits{returned("r1", 3)}, codes.FailedPrecondition},
	} {
		if _, err := h.ReturnStock(tc.ctx, &listingv1.ReturnStockRequest{ReturnKey: tc.key, Items: tc.items}); code(err) != tc.want {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
	if got := stock(); got != 3 {
		t.Fatalf("stock after the refusals = %d, want 3", got)
	}
	if _, err := h.ReturnStock(service, &listingv1.ReturnStockRequest{ReturnKey: "K1", Items: one}); err != nil {
		t.Fatalf("service: %v", err)
	}
	if got := stock(); got != 4 {
		t.Fatalf("stock = %d, want 4", got)
	}
	_, err := h.ReturnStock(service, &listingv1.ReturnStockRequest{ReturnKey: "K1", Items: []*listingv1.ReturnedUnits{returned("r1", 2)}})
	if st := status.Convert(err); st.Code() != codes.FailedPrecondition || st.Message() != "return_key already used for other units" {
		t.Errorf("a taken key = %v", err)
	}
	resp, err := h.BatchGetReservations(service, &listingv1.BatchGetReservationsRequest{ReservationIds: []string{"r1"}})
	if err != nil || resp.GetReservations()[0].GetReturnedQuantity() != 1 {
		t.Fatalf("reservations = %v, %v; want 1 returned unit", resp, err)
	}
}
