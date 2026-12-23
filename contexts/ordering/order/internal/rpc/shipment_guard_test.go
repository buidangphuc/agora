package rpc_test

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (r orderRig) add(t *testing.T, id string, st store.OrderStatus) {
	t.Helper()
	if _, err := r.orders.CreateOrder(context.Background(), store.Order{ID: id, BuyerID: "buyer_1", SellerID: "sa", Status: st}); err != nil {
		t.Fatal(err)
	}
}

func TestCreateShipmentStrangerDenied(t *testing.T) {
	r := newOrderRig(t, &fakeAudit{})
	_, err := r.h.CreateShipment(scopedUser("stranger_1", "order.write"), shipReq("ord_p", "SPX"))
	wantCode(t, err, codes.PermissionDenied)
	r.noShipment(t, "ord_p")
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

func TestCreateShipmentDuplicateTrackingCodeIsAlreadyExists(t *testing.T) {
	r := newOrderRig(t, &fakeAudit{})
	r.add(t, "ord_other", store.OrderStatusPaid)
	if _, err := r.h.CreateShipment(sellerUser(), shipReq("ord_other", "SPX")); err != nil {
		t.Fatal(err)
	}
	_, err := r.h.CreateShipment(sellerUser(), shipReq("ord_p", "SPX"))
	wantCode(t, err, codes.AlreadyExists)
	if strings.Contains(err.Error(), "TRK-SECRET-1") {
		t.Fatalf("the message must not carry the tracking code: %v", err)
	}
	r.noShipment(t, "ord_p")
	if got := r.status(t, "ord_p"); got != store.OrderStatusPaid {
		t.Fatalf("order = %v, want Paid", got)
	}
}
