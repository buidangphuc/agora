package order_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
)

type batchRig struct {
	orders  *faultyOrders
	returns *faultyReturns
	domain  *upstreamtest.Domain
	logs    *syncBuf
	svc     *order.OrderService
	now     time.Time
}

func newBatchRig(t *testing.T, shape func(*store.Order, time.Time)) *batchRig {
	t.Helper()
	ctx := context.Background()
	sagas := fake.NewInMemorySagaRepository()
	r := &batchRig{
		orders: newFaultyOrders(), returns: newFaultyReturns(),
		domain: upstreamtest.NewDomain(map[string]int32{"lst_1": 3}),
		logs:   &syncBuf{}, now: time.Now().Add(time.Hour),
	}
	r.svc = newSvc(t, r.orders, nil, r.returns, nil, r.domain, nil,
		slog.New(slog.NewTextHandler(r.logs, nil)),
		order.WithSagaRepository(sagas),
		order.WithReleaseRetry(time.Second, 2, time.Millisecond))
	for i, id := range []string{"1", "2", "3"} {
		o := store.Order{ID: id, SellerID: "seller", Items: []store.OrderItem{{ListingID: "lst_1", Quantity: 1}}}
		shape(&o, r.now.Add(time.Duration(i-10)*time.Minute))
		if _, err := r.orders.CreateOrder(ctx, o); err != nil {
			t.Fatal(err)
		}
		res, err := sagas.CreateReservation(ctx, store.Reservation{ID: "res-" + id, SagaID: "saga", ListingID: "lst_1", Quantity: 1})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.domain.ReserveStock(ctx, reserveReq(res)); err != nil {
			t.Fatal(err)
		}
		if err := sagas.CommitReservation(ctx, res.ID, id); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func (r *batchRig) requireOrders(t *testing.T, first, others store.OrderStatus) {
	t.Helper()
	for id, want := range map[string]store.OrderStatus{"1": first, "2": others, "3": others} {
		o, err := r.orders.GetOrder(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if o.Status != want {
			t.Errorf("order %s status = %d, want %d", id, o.Status, want)
		}
	}
}

func dueForCompletion(o *store.Order, at time.Time) {
	o.Status, o.AutoCompleteAt, o.DeliveredAt = store.OrderStatusShipped, &at, &at
}

func TestAutoCompleteGoesOnAfterAFailedOrder(t *testing.T) {
	r := newBatchRig(t, dueForCompletion)
	r.orders.writeErr["1"] = errStoreDown

	n, err := r.svc.AutoCompleteShipped(context.Background(), r.now)

	if n != 2 || err != nil {
		t.Fatalf("completed %d (%v), want 2 and no error", n, err)
	}
	r.requireOrders(t, store.OrderStatusShipped, store.OrderStatusCompleted)
	if !strings.Contains(r.logs.String(), "level=ERROR") {
		t.Error("the failed order left no error log")
	}
}

func TestAutoCompleteCountsNoLostRace(t *testing.T) {
	r := newBatchRig(t, dueForCompletion)
	r.orders.writeErr["2"] = store.ErrStatusConflict

	n, err := r.svc.AutoCompleteShipped(context.Background(), r.now)

	if n != 2 || err != nil {
		t.Fatalf("completed %d (%v), want 2 and no error", n, err)
	}
	if strings.Contains(r.logs.String(), "level=ERROR") {
		t.Errorf("a lost race was logged as an error: %s", r.logs.String())
	}
}

func TestReturnSweepsGoOnAfterAFailedReturn(t *testing.T) {
	for _, tc := range []struct {
		name     string
		from, to store.ReturnStatus
		sweep    func(*order.OrderService, context.Context, time.Time) (int, error)
	}{
		{"approve", store.ReturnStatusPending, store.ReturnStatusApproved, (*order.OrderService).AutoApproveReturns},
		{"refund", store.ReturnStatusApproved, store.ReturnStatusRefundDecided, (*order.OrderService).AutoRefundReturns},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			r := newBatchRig(t, func(o *store.Order, at time.Time) { o.Status, o.PaidAt = store.OrderStatusShipped, &at })
			for i, id := range []string{"1", "2", "3"} {
				at := r.now.Add(time.Duration(i-10) * time.Minute)
				if _, err := r.returns.CreateReturn(ctx, store.OrderReturn{ID: id, OrderID: id, Status: tc.from, AutoRefundAt: &at}); err != nil {
					t.Fatal(err)
				}
			}
			r.returns.moveErr["1"] = errStoreDown

			n, err := tc.sweep(r.svc, ctx, r.now)

			if n != 2 || err != nil {
				t.Fatalf("moved %d (%v), want 2 and no error", n, err)
			}
			for id, want := range map[string]store.ReturnStatus{"1": tc.from, "2": tc.to, "3": tc.to} {
				if got, err := r.returns.GetReturn(ctx, id); err != nil || got.Status != want {
					t.Errorf("return %s status = %d (%v), want %d", id, got.Status, err, want)
				}
			}
		})
	}
}

func TestExpiryGoesOnAfterAFailedClaim(t *testing.T) {
	r := newBatchRig(t, func(o *store.Order, at time.Time) {
		o.Status, o.PaymentMethod, o.PaymentDueAt = store.OrderStatusPending, onlineMethod, &at
	})
	r.orders.writeErr["1"] = errStoreDown

	r.svc.SweepLifecycle(context.Background(), r.now)

	r.requireOrders(t, store.OrderStatusPending, store.OrderStatusCancelled)
	if got := r.domain.Stock("lst_1"); got != 2 {
		t.Errorf("stock = %d, want the 2 units of the cancelled orders back", got)
	}
}

func TestBannedSellerCancelGoesOnAfterAFailedClaim(t *testing.T) {
	ctx := context.Background()
	r := newBatchRig(t, func(o *store.Order, _ time.Time) { o.Status = store.OrderStatusPending })
	if err := r.orders.SetSellerBanned(ctx, "seller", true, r.now); err != nil {
		t.Fatal(err)
	}
	r.orders.writeErr["1"] = errStoreDown

	n, err := r.svc.CancelBannedSellerOrders(ctx)

	if n != 2 || err != nil {
		t.Fatalf("cancelled %d (%v), want 2 and no error", n, err)
	}
	r.requireOrders(t, store.OrderStatusPending, store.OrderStatusCancelled)
	if got := r.domain.Stock("lst_1"); got != 2 {
		t.Errorf("stock = %d, want the 2 units of the cancelled orders back", got)
	}
}

func TestSweepThatCannotListItsWorkReportsTheError(t *testing.T) {
	for name, sweep := range map[string]func(*order.OrderService, context.Context, time.Time) (int, error){
		"complete": (*order.OrderService).AutoCompleteShipped,
		"approve":  (*order.OrderService).AutoApproveReturns,
		"refund":   (*order.OrderService).AutoRefundReturns,
		"banned": func(s *order.OrderService, ctx context.Context, _ time.Time) (int, error) {
			return s.CancelBannedSellerOrders(ctx)
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newBatchRig(t, dueForCompletion)
			r.orders.listErr[name], r.returns.listErr[name] = errStoreDown, errStoreDown
			if n, err := sweep(r.svc, context.Background(), r.now); n != 0 || !errors.Is(err, errStoreDown) {
				t.Fatalf("sweep = %d, %v; want 0 and the store error", n, err)
			}
		})
	}
}
