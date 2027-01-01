package rpc_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestStaffCancelAnOrderThatHangs(t *testing.T) {
	const day = 24 * time.Hour
	for name, tc := range map[string]struct {
		age       time.Duration
		delivered bool
		hangs     bool
		auditErr  error
	}{
		"15 days":             {15 * day, false, true, nil},
		"13 days":             {13 * day, false, false, nil},
		"15 days, delivered":  {15 * day, true, false, nil},
		"15 days, audit down": {15 * day, false, true, errAuditDown},
	} {
		t.Run(name, func(t *testing.T) {
			r := newSagaRig(t)
			ctx := context.Background()
			if _, err := r.orders.UpdateOrderStatusFrom(ctx, r.order.ID, store.OrderStatusPaid, []store.OrderStatus{store.OrderStatusPending}, ""); err != nil {
				t.Fatal(err)
			}
			o, err := r.orders.UpdateOrderStatusFrom(ctx, r.order.ID, store.OrderStatusShipped, []store.OrderStatus{store.OrderStatusPaid}, "TRK-1")
			if err != nil {
				t.Fatal(err)
			}
			since := time.Now().Add(-tc.age)
			o.ShippedAt = &since
			if tc.delivered {
				o.DeliveredAt = &since
			}
			if _, err := r.orders.CreateOrder(ctx, o); err != nil {
				t.Fatal(err)
			}
			audit := &fakeAudit{err: tc.auditErr}
			h := newHandler(t, r.svc, nil, nil, withAudit(audit))
			_, err = h.ForceFailSaga(adminCtx(), &orderv1.ForceFailSagaRequest{OrderId: o.ID})
			got, gerr := r.orders.GetOrder(ctx, o.ID)
			if gerr != nil || audit.n() != 1 {
				t.Fatalf("read %v, %d audit rows", gerr, audit.n())
			}
			if tc.auditErr != nil {
				if err == nil || got.Status != store.OrderStatusShipped || r.domain.Stock("lst_1") != 8 {
					t.Fatalf("without an audit row: %v, %v, stock %d", err, got.Status, r.domain.Stock("lst_1"))
				}
				return
			}
			if !tc.hangs {
				wantReason(t, err, codes.FailedPrecondition, "ORDER_STATUS_NOT_ALLOWED")
				if got.Status != store.OrderStatusShipped || r.domain.Stock("lst_1") != 8 {
					t.Fatalf("something changed: %v, stock %d", got.Status, r.domain.Stock("lst_1"))
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != store.OrderStatusCancelled || got.CancelReason != int32(orderv1.CancelReason_CANCEL_REASON_ADMIN_FORCE_FAIL) ||
				store.CancelActor(got.CancelReason) != orderv1.UndoActor_UNDO_ACTOR_STAFF || r.domain.Stock("lst_1") != 10 {
				t.Fatalf("order = %v reason %d, stock %d", got.Status, got.CancelReason, r.domain.Stock("lst_1"))
			}
		})
	}
}

type deliveries interface {
	MarkDelivered(ctx context.Context, orderID, code string, at time.Time) (bool, error)
}

type failer interface {
	Helper()
	Fatalf(format string, args ...any)
}

func deliver(t failer, orders store.OrderRepository, id string) {
	t.Helper()
	o, err := orders.GetOrder(context.Background(), id)
	if err != nil {
		t.Fatalf("read order %s: %v", id, err)
		return
	}
	if o.DeliveredAt != nil || o.Status != store.OrderStatusShipped {
		return
	}
	marked, err := orders.(deliveries).MarkDelivered(context.Background(), id, o.TrackingNumber, time.Now())
	if err != nil || !marked {
		t.Fatalf("deliver order %s: %v, %v", id, marked, err)
	}
}
