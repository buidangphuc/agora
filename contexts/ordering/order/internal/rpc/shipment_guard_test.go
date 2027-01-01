package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (r orderRig) add(t *testing.T, id string, st store.OrderStatus) {
	t.Helper()
	if _, err := r.orders.CreateOrder(context.Background(), sendable(store.Order{Items: oneLine(1), ID: id, BuyerID: "buyer_1", SellerID: "sa", Status: st})); err != nil {
		t.Fatal(err)
	}
}

func TestAStrangerCannotShip(t *testing.T) {
	r := newOrderRig(t, &fakeAudit{})
	_, err := r.h.UpdateOrderStatus(scopedUser("stranger_1", "order.write"), ship("ord_p"))
	wantCode(t, err, codes.PermissionDenied)
	if got := r.status(t, "ord_p"); got != store.OrderStatusPaid {
		t.Fatalf("order = %v, want Paid", got)
	}
}

func TestUpdateOrderStatusPendingTargetRefused(t *testing.T) {
	r := newOrderRig(t, &fakeAudit{})
	r.add(t, "ord_done", store.OrderStatusCompleted)
	_, err := r.h.UpdateOrderStatus(sellerUser(), &orderv1.UpdateOrderStatusRequest{Id: "ord_done", Status: orderv1.OrderStatus_ORDER_STATUS_PENDING})
	wantCode(t, err, codes.PermissionDenied)
	if got := r.status(t, "ord_done"); got != store.OrderStatusCompleted {
		t.Fatalf("order = %v, want Completed", got)
	}
}

func TestUpdateOrderStatusPaidTargetRefused(t *testing.T) {
	r := newOrderRig(t, &fakeAudit{})
	r.add(t, "ord_open", store.OrderStatusPending)
	_, err := r.h.UpdateOrderStatus(sellerUser(), &orderv1.UpdateOrderStatusRequest{Id: "ord_open", Status: orderv1.OrderStatus_ORDER_STATUS_PAID})
	wantCode(t, err, codes.PermissionDenied)
	if got := r.status(t, "ord_open"); got != store.OrderStatusPending {
		t.Fatalf("order = %v, want Pending", got)
	}
}

func TestFiveTakenCodesAnswerInternal(t *testing.T) {
	orders := fake.NewInMemoryOrderRepository()
	for _, o := range []store.Order{
		{ID: "ord_p", BuyerID: "buyer_1", SellerID: "sa", Status: store.OrderStatusPaid},
		{ID: "ord_other", BuyerID: "buyer_1", SellerID: "sa", Status: store.OrderStatusShipped, TrackingNumber: "CC0000000422"},
	} {
		if _, err := orders.CreateOrder(context.Background(), sendable(o)); err != nil {
			t.Fatal(err)
		}
	}
	svc := newSvc(t, orders, nil, nil, nil, nil, nil, order.WithParcelCodes(func() (string, error) { return "CC0000000422", nil }))
	h := newHandler(t, svc, nil, nil, withAudit(&fakeAudit{}))

	_, err := h.UpdateOrderStatus(sellerUser(), ship("ord_p"))

	wantCode(t, err, codes.Internal)
}
