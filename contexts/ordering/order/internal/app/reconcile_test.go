package app_test

import (
	"bytes"
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/app"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

type heldStock struct {
	listingv1.UnimplementedListingServiceServer
}

func (heldStock) BatchGetReservations(_ context.Context, req *listingv1.BatchGetReservationsRequest) (*listingv1.BatchGetReservationsResponse, error) {
	resp := &listingv1.BatchGetReservationsResponse{}
	for _, id := range req.GetReservationIds() {
		resp.Reservations = append(resp.Reservations, &listingv1.ReservationState{
			ReservationId: id, Status: listingv1.ReservationStatus_RESERVATION_STATUS_COMMITTED, Quantity: 2,
		})
	}
	return resp, nil
}

func TestReconcileRunsWithTheLoginOfTheService(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	listingv1.RegisterListingServiceServer(srv, heldStock{})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	url := migratedURL(t)
	c := dial(t, url)
	if _, err := c.Exec(t.Context(), `INSERT INTO orders (id, buyer_id, seller_id, status, total_amount) VALUES ('o1', 'b', 's', $1, 1)`, int32(store.OrderStatusCancelled)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Exec(t.Context(), `INSERT INTO order_reservations (id, saga_id, order_id, listing_id, quantity, status, expires_at) VALUES ('r1', 'saga', 'o1', 'L', 2, 3, now())`); err != nil {
		t.Fatal(err)
	}
	s := orderSettings(0, url, deadBroker)
	s.Upstream.DomainAddr = lis.Addr().String()
	day := func(offset int) string { return time.Now().AddDate(0, 0, offset).Format("2006-01-02") }
	var out bytes.Buffer
	if err := app.Reconcile(t.Context(), s, []string{"-from", day(-1), "-to", day(1)}, &out); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if !strings.Contains(out.String(), "cancelled_order_stock") || !strings.Contains(out.String(), "1 difference(s)") {
		t.Errorf("output = %q, want the one held reservation", out.String())
	}
	if n := countRows(t, url, "reconciliation_items"); n != 1 {
		t.Errorf("%d items are stored, want 1", n)
	}
}
