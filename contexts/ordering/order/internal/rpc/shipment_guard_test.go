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
	if _, err := r.orders.CreateOrder(context.Background(), sendable(store.Order{ID: id, BuyerID: "buyer_1", SellerID: "sa", Status: st})); err != nil {
		t.Fatal(err)
	}
}

func TestCreateShipmentStrangerDenied(t *testing.T) {
	r := newOrderRig(t, &fakeAudit{})
	_, err := r.h.CreateShipment(scopedUser("stranger_1", "order.write"), shipReq("ord_p", "Chuồn Chuồn"))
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

func TestATypedCodeIsRefused(t *testing.T) {
	shipped := orderv1.OrderStatus_ORDER_STATUS_SHIPPED
	completed := orderv1.OrderStatus_ORDER_STATUS_COMPLETED
	for name, caller := range map[string]context.Context{"seller": sellerUser(), "staff": adminUser()} {
		t.Run(name, func(t *testing.T) {
			w := &fakeAudit{}
			r := newOrderRig(t, w)
			r.add(t, "ord_sent", store.OrderStatusShipped)
			calls := map[string]func() error{
				"create shipment": func() error {
					_, err := r.h.CreateShipment(caller, &orderv1.CreateShipmentRequest{OrderId: "ord_p", TrackingCode: "TRK-TYPED"})
					return err
				},
				"ship": func() error {
					_, err := r.h.UpdateOrderStatus(caller, &orderv1.UpdateOrderStatusRequest{Id: "ord_p", Status: shipped, TrackingNumber: "TRK-TYPED"})
					return err
				},
				"complete": func() error {
					_, err := r.h.UpdateOrderStatus(caller, &orderv1.UpdateOrderStatusRequest{Id: "ord_sent", Status: completed, TrackingNumber: "TRK-TYPED"})
					return err
				},
			}
			for call, do := range calls {
				wantRefusal(t, do(), codes.InvalidArgument, "a tracking code is not accepted", "TRACKING_CODE_NOT_ACCEPTED")
				if t.Failed() {
					t.Fatalf("%s took a typed code", call)
				}
			}
			if w.n() != 0 {
				t.Fatalf("audit calls = %d, want 0", w.n())
			}
			r.noShipment(t, "ord_p")
			if got := r.status(t, "ord_p"); got != store.OrderStatusPaid {
				t.Fatalf("order = %v, want Paid", got)
			}
			if got := r.status(t, "ord_sent"); got != store.OrderStatusShipped {
				t.Fatalf("order = %v, want Shipped", got)
			}
		})
	}
	t.Run("stranger", func(t *testing.T) {
		r := newOrderRig(t, &fakeAudit{})
		_, err := r.h.CreateShipment(scopedUser("stranger_1", "order.write"), &orderv1.CreateShipmentRequest{OrderId: "ord_p", TrackingCode: "TRK-TYPED"})
		wantCode(t, err, codes.PermissionDenied)
		_, err = r.h.UpdateOrderStatus(scopedUser("stranger_1", "order.write"), &orderv1.UpdateOrderStatusRequest{Id: "ord_p", Status: shipped, TrackingNumber: "TRK-TYPED"})
		wantCode(t, err, codes.PermissionDenied)
	})
	t.Run("blank and a carrier alone", func(t *testing.T) {
		r := newOrderRig(t, &fakeAudit{})
		r.add(t, "ord_blank", store.OrderStatusPaid)
		if _, err := r.h.CreateShipment(sellerUser(), &orderv1.CreateShipmentRequest{OrderId: "ord_p", Carrier: "Chuồn Chuồn", TrackingCode: "  "}); err != nil {
			t.Fatal(err)
		}
		if _, err := r.h.UpdateOrderStatus(sellerUser(), &orderv1.UpdateOrderStatusRequest{Id: "ord_blank", Status: shipped, TrackingNumber: "  "}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestFiveTakenCodesAnswerInternal(t *testing.T) {
	ships := fake.NewInMemoryShipmentRepository()
	orders := fake.NewInMemoryOrderRepositoryWith(ships)
	if _, err := orders.CreateOrder(context.Background(), sendable(store.Order{ID: "ord_p", BuyerID: "buyer_1", SellerID: "sa", Status: store.OrderStatusPaid})); err != nil {
		t.Fatal(err)
	}
	if _, err := ships.CreateShipment(context.Background(), store.Shipment{OrderID: "ord_other", TrackingCode: "CC0000000422"}); err != nil {
		t.Fatal(err)
	}
	svc := newSvc(t, orders, nil, nil, ships, nil, nil, nil, order.WithParcelCodes(func() (string, error) { return "CC0000000422", nil }))
	h := newHandler(t, svc, nil, nil, withAudit(&fakeAudit{}))

	_, err := h.CreateShipment(sellerUser(), &orderv1.CreateShipmentRequest{OrderId: "ord_p"})

	wantCode(t, err, codes.Internal)
}
