package order_test

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

type askRig struct {
	t       *testing.T
	svc     *order.OrderService
	orders  *store.PostgresOrderRepository
	returns *store.PostgresReturnRepository
	outbox  *pgOutbox
}

func newAskRig(t *testing.T) *askRig {
	t.Helper()
	r := &askRig{t: t, outbox: newPGOutbox(t.Context(), t)}
	r.orders = r.outbox.orders(store.WithUndoOutbox(events.BuildUndoDecidedOutboxRow),
		store.WithUndoRepeatOutbox(events.BuildUndoMoneyRepeatedOutboxRow))
	r.returns = r.outbox.returns(store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow))
	r.svc = newSvc(t, r.orders, nil, r.returns, nil, nil, nil)
	return r
}

func (r *askRig) placed(status store.OrderStatus, paid bool) store.Order {
	r.t.Helper()
	o, err := r.orders.CreateOrder(r.t.Context(), store.Order{Items: oneLine(500000), BuyerID: "buyer_1", SellerID: "seller_1", TotalAmount: 500000, Currency: "VND"})
	if err != nil {
		r.t.Fatal(err)
	}
	if _, err := r.outbox.pool.Exec(r.t.Context(), `UPDATE orders SET status = $2, paid_at = CASE WHEN $3 THEN now() END, delivered_at = CASE WHEN $2 = 4 THEN now() END WHERE id = $1`,
		o.ID, int32(status), paid); err != nil {
		r.t.Fatal(err)
	}
	return o
}

func (r *askRig) cancelledPaid() (string, string) {
	r.t.Helper()
	o := r.placed(store.OrderStatusPaid, true)
	if _, err := r.orders.UpdateOrderStatusFrom(r.t.Context(), o.ID, store.OrderStatusCancelled, []store.OrderStatus{store.OrderStatusPaid}, ""); err != nil {
		r.t.Fatal(err)
	}
	return o.ID, "cancel:" + o.ID
}

func (r *askRig) cashRefund(refundID string, bearer orderv1.UndoBearer) (string, store.Undo) {
	r.t.Helper()
	o := r.placed(store.OrderStatusCompleted, false)
	u, err := r.returns.RefundGoodwill(r.t.Context(), o.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_STAFF},
		store.Goodwill{RefundID: refundID, Goods: 10000, Note: "late", BorneBy: bearer}, time.Now())
	if err != nil {
		r.t.Fatal(err)
	}
	return o.ID, u
}

func (r *askRig) answer(orderID, undoID string, version int32, at time.Time, change func(*store.UndoAnswer)) {
	r.t.Helper()
	a := store.UndoAnswer{UndoID: undoID, OrderID: orderID, Version: version, Booking: paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED}
	if change != nil {
		change(&a)
	}
	if _, err := r.orders.ApplyUndoAnswer(r.t.Context(), a, at); err != nil {
		r.t.Fatal(err)
	}
}

func (r *askRig) sweep(at time.Time) {
	r.t.Helper()
	if _, err := r.svc.AskUndosAgain(context.Background(), at); err != nil {
		r.t.Fatal(err)
	}
}

func (r *askRig) asked(start time.Time) (map[string][]int, map[string][]orderv1.UndoMoneyState) {
	r.t.Helper()
	minutes, states := map[string][]int{}, map[string][]orderv1.UndoMoneyState{}
	for _, row := range r.outbox.EnqueuedRows(r.t.Context()) {
		if row.EventType != "platform.order.v1.UndoMoneyRepeated" {
			continue
		}
		var env eventsv1.EventEnvelope
		var q orderv1.UndoMoneyRepeated
		if err := proto.Unmarshal(row.Payload, &env); err != nil {
			r.t.Fatal(err)
		}
		if err := proto.Unmarshal(env.GetPayload(), &q); err != nil {
			r.t.Fatal(err)
		}
		minute := int(math.Round(env.GetOccurredAt().AsTime().Sub(start).Minutes()))
		minutes[row.AggregateID] = append(minutes[row.AggregateID], minute)
		states[row.AggregateID] = append(states[row.AggregateID], q.GetMoneyState())
	}
	return minutes, states
}

func TestWhenAnUndoIsAskedAbout(t *testing.T) {
	r := newAskRig(t)
	silent, _ := r.cancelledPaid()
	onWay, onWayUndo := r.cancelledPaid()
	refused, refusedUndo := r.cancelledPaid()
	paid, paidUndo := r.cancelledPaid()
	cash, cashUndo := r.cashRefund("g-cash", orderv1.UndoBearer_UNDO_BEARER_SELLER)
	start := time.Now().Truncate(time.Microsecond)
	for i := 0; i <= 2*24*60; i++ {
		at := start.Add(time.Duration(i) * time.Minute)
		switch i {
		case 1:
			r.answer(refused, refusedUndo, 1, at, func(a *store.UndoAnswer) {
				a.Booking, a.Code = paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED, paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_PAYMENT
			})
			r.answer(paid, paidUndo, 1, at, func(a *store.UndoAnswer) { a.Transfer = paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID })
			r.answer(cash, cashUndo.ID, 1, at, nil)
		case 60:
			r.answer(onWay, onWayUndo, 1, at, func(a *store.UndoAnswer) { a.Transfer = paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_ON_THE_WAY })
		}
		r.sweep(at)
	}
	got, _ := r.asked(start)
	var hourly []int
	for m := 10; m <= 2*24*60; m += 60 {
		hourly = append(hourly, m)
	}
	if !slices.Equal(got[silent], hourly) {
		t.Errorf("never answered: %v", got[silent])
	}
	if !slices.Equal(got[onWay], []int{10, 60 + 24*60}) {
		t.Errorf("on its way: %v", got[onWay])
	}
	if len(got[refused])+len(got[paid])+len(got[cash]) != 0 {
		t.Errorf("answered ones: %v %v %v", got[refused], got[paid], got[cash])
	}
}

func TestTheEndOfTheCashIsAskedForUntilItIsKnown(t *testing.T) {
	r := newAskRig(t)
	known, knownUndo := r.cashRefund("g-known", orderv1.UndoBearer_UNDO_BEARER_AGORA)
	lost, lostUndo := r.cashRefund("g-lost", orderv1.UndoBearer_UNDO_BEARER_AGORA)
	seller, sellerUndo := r.cashRefund("g-seller", orderv1.UndoBearer_UNDO_BEARER_SELLER)
	r.answer(known, knownUndo.ID, 1, time.Now(), nil)
	r.answer(lost, lostUndo.ID, 1, time.Now(), nil)
	r.answer(seller, sellerUndo.ID, 1, time.Now(), nil)
	for _, u := range []store.Undo{knownUndo, lostUndo, sellerUndo} {
		if _, err := r.returns.ConfirmCash(t.Context(), u.ReturnID, store.By{}); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now().Truncate(time.Microsecond)
	cashDone := func(a *store.UndoAnswer) { a.CashDone = true }
	r.answer(known, knownUndo.ID, 2, start, cashDone)
	for i := 0; i <= 300; i++ {
		at := start.Add(time.Duration(i) * time.Minute)
		if i == 75 {
			r.answer(lost, lostUndo.ID, 2, at, cashDone)
		}
		r.sweep(at)
	}
	got, states := r.asked(start)
	if !slices.Equal(got[lost], []int{10, 70}) || len(got[known])+len(got[seller]) != 0 {
		t.Fatalf("asked %v", got)
	}
	for _, s := range states[lost] {
		if s != orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE {
			t.Fatalf("money state = %v", s)
		}
	}
}

func TestTheLifecycleSweepAsksAgain(t *testing.T) {
	r := newAskRig(t)
	id, _ := r.cancelledPaid()
	start := time.Now()
	r.svc.SweepLifecycle(t.Context(), start.Add(11*time.Minute))
	if got, _ := r.asked(start); len(got[id]) != 1 {
		t.Fatalf("asked %v", got)
	}
}

func TestARulingOnCashIsToldTwice(t *testing.T) {
	r := newAskRig(t)
	orderID, u := r.cashRefund("R1", orderv1.UndoBearer_UNDO_BEARER_SELLER)
	start := time.Now().Truncate(time.Microsecond)
	r.answer(orderID, u.ID, 1, start, nil)
	ruling := store.Ruling{DisputeNews: store.DisputeNews{DisputeID: "d-1", OrderID: orderID, ReturnID: u.ReturnID, Version: 2, At: start}, End: store.HoldRuledForBuyer, Whole: true}
	if _, _, err := r.returns.RuleReturn(t.Context(), ruling, start); err != nil {
		t.Fatal(err)
	}
	for i := 0; i <= 30; i++ {
		r.sweep(start.Add(time.Duration(i) * time.Minute))
	}
	if _, err := r.returns.ConfirmCash(t.Context(), u.ReturnID, store.By{}); err != nil {
		t.Fatal(err)
	}
	for i := 31; i <= 300; i++ {
		r.sweep(start.Add(time.Duration(i) * time.Minute))
	}
	_, states := r.asked(start)
	want := []orderv1.UndoMoneyState{
		orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE,
	}
	if !slices.Equal(states[orderID], want) {
		t.Fatalf("asked with %v", states[orderID])
	}
}
