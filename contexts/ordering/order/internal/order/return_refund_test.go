package order_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

type returnEnv struct {
	svc    *order.OrderService
	orders *store.PostgresOrderRepository
	outbox *pgOutbox
}

func newReturnEnv(t *testing.T) returnEnv {
	outbox := newPGOutbox(t.Context(), t)
	orders := outbox.orders()
	returns := outbox.returns(store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow))
	return returnEnv{svc: newSvc(t, orders, nil, returns, nil, nil, nil), orders: orders, outbox: outbox}
}

// paidOrder is an order paid online (Pending -> Paid records paid_at) and shipped.
func (e returnEnv) paidOrder(t *testing.T, total int64) store.Order {
	t.Helper()
	ctx := context.Background()
	o, err := e.orders.CreateOrder(ctx, store.Order{Items: oneLine(total), BuyerID: "buyer", SellerID: "seller", TotalAmount: total})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusPaid, []store.OrderStatus{store.OrderStatusPending}, ""); err != nil {
		t.Fatal(err)
	}
	if o, err = e.orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusShipped, []store.OrderStatus{store.OrderStatusPaid}, "TRK-"+o.ID); err != nil {
		t.Fatal(err)
	}
	deliver(t, e.orders, o.ID)
	if o, err = e.orders.GetOrder(ctx, o.ID); err != nil {
		t.Fatal(err)
	}
	return o
}

// codOrder is a cash-on-delivery order handed over from Pending: no paid_at.
func (e returnEnv) codOrder(t *testing.T, total int64) store.Order {
	t.Helper()
	ctx := context.Background()
	o, err := e.orders.CreateOrder(ctx, store.Order{Items: oneLine(total), BuyerID: "buyer", SellerID: "seller", TotalAmount: total})
	if err != nil {
		t.Fatal(err)
	}
	if o, err = e.orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusShipped, []store.OrderStatus{store.OrderStatusPending}, "TRK-"+o.ID); err != nil {
		t.Fatal(err)
	}
	deliver(t, e.orders, o.ID)
	if o, err = e.orders.GetOrder(ctx, o.ID); err != nil {
		t.Fatal(err)
	}
	if o.PaidAt != nil {
		t.Fatal("a COD hand-over must not record paid_at")
	}
	return o
}

func (e returnEnv) refundRows(ctx context.Context, returnID string) int {
	n := 0
	for _, r := range e.outbox.EnqueuedRows(ctx) {
		if r.EventID == events.UndoDecidedEventID("return:"+returnID) {
			n++
		}
	}
	return n
}

func TestCreateReturnRequest_Cap(t *testing.T) {
	ctx := context.Background()
	e := newReturnEnv(t)
	o := e.paidOrder(t, 500000)

	if _, err := e.svc.CreateReturnRequest(ctx, "buyer", o.ID, "r", 300000, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateReturnRequest(ctx, "buyer", o.ID, "r", 300000, 0); !errors.Is(err, order.ErrInvalidRefundAmount) {
		t.Fatalf("over the remainder: want ErrInvalidRefundAmount, got %v", err)
	}
	rest, err := e.svc.CreateReturnRequest(ctx, "buyer", o.ID, "r", 0, 0)
	if err != nil || rest.RefundAmount != 200000 {
		t.Fatalf("no amount defaults to the remainder: %+v %v", rest, err)
	}
	if _, err := e.svc.CreateReturnRequest(ctx, "buyer", o.ID, "r", -5, 0); !errors.Is(err, order.ErrNothingToReturn) {
		t.Fatalf("remainder 0 without amount: want ErrNothingToReturn, got %v", err)
	}
	if _, err := e.svc.CreateReturnRequest(ctx, "buyer", o.ID, "r", 1, 0); !errors.Is(err, order.ErrInvalidRefundAmount) {
		t.Fatalf("remainder 0 with amount: want ErrInvalidRefundAmount, got %v", err)
	}
	// A rejected return frees its amount.
	if _, err := moveReturn(ctx, e.svc, rest.ID, store.ReturnStatusRejected); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateReturnRequest(ctx, "buyer", o.ID, "r", 200000, 0); err != nil {
		t.Fatalf("freed amount: %v", err)
	}
}

func TestDecideReturn_RefundWritesOneFact(t *testing.T) {
	ctx := context.Background()
	e := newReturnEnv(t)
	o := e.paidOrder(t, 500000)
	r, err := e.svc.CreateReturnRequest(ctx, "buyer", o.ID, "r", 200000, 0)
	if err != nil {
		t.Fatal(err)
	}
	// PENDING -> REFUNDED is refused and writes nothing.
	if _, err := moveReturn(ctx, e.svc, r.ID, store.ReturnStatusRefundDecided); !errors.Is(err, order.ErrInvalidReturnStatus) {
		t.Fatalf("want ErrInvalidReturnStatus, got %v", err)
	}
	if got, _ := e.svc.GetReturnRequest(ctx, r.ID); got.Status != store.ReturnStatusPending {
		t.Fatalf("status %v", got.Status)
	}
	if _, err := moveReturn(ctx, e.svc, r.ID, store.ReturnStatusApproved); err != nil {
		t.Fatal(err)
	}
	if n := e.refundRows(t.Context(), r.ID); n != 0 {
		t.Fatalf("approve wrote %d rows", n)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	wins, refused := 0, 0
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := moveReturn(ctx, e.svc, r.ID, store.ReturnStatusRefundDecided)
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				wins++
			} else if errors.Is(err, order.ErrInvalidReturnStatus) {
				refused++
			} else {
				t.Errorf("unexpected: %v", err)
			}
		}()
	}
	wg.Wait()
	if wins != 1 || refused != 7 {
		t.Fatalf("wins=%d refused=%d", wins, refused)
	}
	if n := e.refundRows(t.Context(), r.ID); n != 1 {
		t.Fatalf("want 1 UndoDecided row, got %d", n)
	}
}

func TestARefundOfACashReturnLeavesTheCashToTheSeller(t *testing.T) {
	ctx := context.Background()
	e := newReturnEnv(t)
	o := e.codOrder(t, 500000)
	r, err := e.svc.CreateReturnRequest(ctx, "buyer", o.ID, "r", 200000, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := moveReturn(ctx, e.svc, r.ID, store.ReturnStatusApproved); err != nil {
		t.Fatalf("approve on COD: %v", err)
	}
	got, err := moveReturn(ctx, e.svc, r.ID, store.ReturnStatusRefundDecided)
	if err != nil || got.Status != store.ReturnStatusRefundDecided {
		t.Fatalf("refund on COD = %v, %v", got.Status, err)
	}
	if got.Undo == nil || got.Undo.MoneyState != orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES {
		t.Fatalf("undo = %+v, want the cash owed", got.Undo)
	}
	rows := e.outbox.EnqueuedRows(ctx)
	if len(rows) != 1 || rows[0].EventID != events.UndoDecidedEventID("return:"+r.ID) || undoChannel(t, rows[0].Payload) != orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH {
		t.Fatalf("COD refund wrote %d outbox rows, want one cash undo", len(rows))
	}
	if _, err := moveReturn(ctx, e.svc, r.ID, store.ReturnStatusRejected); !errors.Is(err, order.ErrInvalidReturnStatus) {
		t.Fatalf("a decided refund was rejected: %v", err)
	}
}
