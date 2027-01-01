package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestCreateShipment_CancelledOrderIsFailedPrecondition(t *testing.T) {
	orders := fake.NewInMemoryOrderRepository()
	if _, err := orders.CreateOrder(context.Background(), store.Order{ID: "ord_c", BuyerID: "buyer_1", SellerID: "seller_1", Status: store.OrderStatusCancelled}); err != nil {
		t.Fatal(err)
	}
	ships := fake.NewInMemoryShipmentRepository()
	h := newHandler(t, newSvc(t, orders, nil, nil, ships, nil, nil, nil), nil, nil, withAudit(&fakeAudit{}))
	_, err := h.CreateShipment(incomingPrincipalCtx("seller_1", "seller"), &orderv1.CreateShipmentRequest{OrderId: "ord_c", Carrier: "Chuồn Chuồn"})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("want FailedPrecondition, got %v", err)
	}
	if _, err := ships.GetShipmentByOrderID(context.Background(), "ord_c"); err == nil {
		t.Fatal("no shipment may exist")
	}
	if o, _ := orders.GetOrder(context.Background(), "ord_c"); o.Status != store.OrderStatusCancelled {
		t.Fatalf("order must stay Cancelled, got %v", o.Status)
	}
}
