package rpc_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const (
	waitingState = paymentv1.UndoBookingState_UNDO_BOOKING_STATE_WAITING
	bookedState  = paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED
)

type retryRig struct {
	h       *rpc.OrderHandler
	audit   *fakeAudit
	outbox  *pgOutbox
	orders  *store.PostgresOrderRepository
	orderID string
	undoID  string
}

func newRetryRig(t *testing.T) *retryRig {
	t.Helper()
	r := &retryRig{audit: &fakeAudit{}, outbox: newPGOutbox(t.Context(), t)}
	r.orders = r.outbox.orders(store.WithUndoOutbox(events.BuildUndoDecidedOutboxRow),
		store.WithUndoRepeatOutbox(events.BuildUndoMoneyRepeatedOutboxRow))
	r.h = newHandler(t, newSvc(t, r.orders, nil, nil, nil, nil, nil), nil, nil, withAudit(r.audit))
	o, err := r.orders.CreateOrder(t.Context(), store.Order{Items: oneLine(300000), BuyerID: "buyer_1", SellerID: "seller_1", TotalAmount: 300000, Currency: "VND"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.orders.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusPaid, []store.OrderStatus{store.OrderStatusPending}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.orders.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusCancelled, []store.OrderStatus{store.OrderStatusPaid}, ""); err != nil {
		t.Fatal(err)
	}
	r.orderID, r.undoID = o.ID, "cancel:"+o.ID
	return r
}

func (r *retryRig) answer(t *testing.T, version int32, booking paymentv1.UndoBookingState) bool {
	t.Helper()
	a := store.UndoAnswer{UndoID: r.undoID, OrderID: r.orderID, Version: version, Booking: booking}
	if booking != bookedState {
		a.Code = paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_PAYMENT
	}
	applied, err := r.orders.ApplyUndoAnswer(t.Context(), a, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return applied
}

func (r *retryRig) state(t *testing.T) (booking, code string, version int32, next *time.Time) {
	t.Helper()
	if err := r.outbox.pool.QueryRow(t.Context(), `SELECT booking_state, answer_code, answer_version, next_ask_at FROM order_undos WHERE id = $1`, r.undoID).
		Scan(&booking, &code, &version, &next); err != nil {
		t.Fatal(err)
	}
	return
}

func (r *retryRig) questions(t *testing.T) int {
	t.Helper()
	n := 0
	for _, row := range r.outbox.EnqueuedRows(t.Context()) {
		if row.EventType == "platform.order.v1.UndoMoneyRepeated" {
			n++
		}
	}
	return n
}

func (r *retryRig) retry(ctx context.Context, undoID string) (*orderv1.RetryUndoBookingResponse, error) {
	return r.h.RetryUndoBooking(ctx, &orderv1.RetryUndoBookingRequest{UndoId: undoID})
}

func decider() context.Context { return scopedUser("adm-1", staffperm.RefundDecide) }

func TestARefusedUndoIsTriedAgain(t *testing.T) {
	r := newRetryRig(t)
	r.answer(t, 1, paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED)
	res, err := r.retry(decider(), r.undoID)
	if err != nil {
		t.Fatal(err)
	}
	booking, code, version, next := r.state(t)
	if res.GetBookingState() != waitingState || res.GetUndoId() != r.undoID || booking != "waiting" || code != "above_payment" || version != 1 || next == nil || r.questions(t) != 1 {
		t.Fatal(res, booking, code, version, next, r.questions(t))
	}
	if r.answer(t, 1, paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED) {
		t.Fatal("the old answer was applied again")
	}
	r.answer(t, 2, bookedState)
	if booking, _, _, _ := r.state(t); booking != "booked" {
		t.Fatal(booking)
	}
	wantAudit(t, r.audit, auditCall{"adm-1", "order.undo_retry", "order", r.orderID, map[string]string{
		"undo_id": r.undoID, "booking_state": "refused", "answer_code": "above_payment",
	}})
}

func TestABookedUndoCanBeAskedAboutToo(t *testing.T) {
	r := newRetryRig(t)
	r.answer(t, 1, bookedState)
	_, _, _, before := r.state(t)
	res, err := r.retry(decider(), r.undoID)
	if err != nil {
		t.Fatal(err)
	}
	booking, _, _, next := r.state(t)
	if res.GetBookingState() != bookedState || booking != "booked" || before != nil || next != nil || r.questions(t) != 1 {
		t.Fatal(res, booking, before, next, r.questions(t))
	}
}

func TestNobodyElseAsksAgain(t *testing.T) {
	r := newRetryRig(t)
	_, err := r.retry(context.Background(), r.undoID)
	wantCode(t, err, codes.Unauthenticated)
	for name, ctx := range map[string]context.Context{
		"the buyer":  scopedUser("buyer_1"),
		"the seller": scopedUser("seller_1"),
		"a member":   scopedUser("adm-2", staffperm.RefundView, staffperm.PaymentRefund),
		"a service":  serviceWith(staffperm.All()...),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := r.retry(ctx, r.undoID)
			wantCode(t, err, codes.PermissionDenied)
		})
	}
	if r.audit.n() != 0 || r.questions(t) != 0 {
		t.Fatal(r.audit.calls, r.questions(t))
	}
}

func TestWhatCannotBeAskedAgain(t *testing.T) {
	r := newRetryRig(t)
	_, err := r.retry(decider(), "")
	wantCode(t, err, codes.InvalidArgument)
	_, err = r.retry(decider(), "cancel:nothing")
	wantCode(t, err, codes.NotFound)
	if _, err := r.outbox.pool.Exec(t.Context(), `UPDATE order_undos SET decided_event = ''`); err != nil {
		t.Fatal(err)
	}
	_, err = r.retry(decider(), r.undoID)
	wantReason(t, err, codes.FailedPrecondition, "UNDO_NOT_REPEATABLE")
	if r.audit.n() != 0 || r.questions(t) != 0 {
		t.Fatal(r.audit.calls, r.questions(t))
	}
}

func TestAskingAgainIsAuditedFirst(t *testing.T) {
	r := newRetryRig(t)
	r.answer(t, 1, paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED)
	r.audit.err = errors.New("audit is down")
	_, err := r.retry(decider(), r.undoID)
	wantCode(t, err, codes.Unavailable)
	if booking, _, _, _ := r.state(t); booking != "refused" || r.questions(t) != 0 {
		t.Fatal(booking, r.questions(t))
	}
}
