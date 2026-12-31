package order_test

import (
	"context"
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

func TestTheSweepClosesOnlyOrdersWithoutAnOpenReturn(t *testing.T) {
	ctx := t.Context()
	db := newPGOutbox(ctx, t)
	orders := db.orders()
	returns := db.returns(store.WithReturnsClosedOutbox(events.BuildReturnsClosedOutboxRow))
	svc := newSvc(t, orders, nil, returns, nil, nil, nil, nil, order.WithClock(time.Now))
	now := time.Now()

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	completed := func() string {
		t.Helper()
		o, err := orders.CreateOrder(context.Background(), store.Order{
			BuyerID: "buyer_1", SellerID: "seller_1", TotalAmount: 3000, Currency: "VND",
			Items: []store.OrderItem{{ListingID: "lst_1", Quantity: 1, UnitPrice: 3000}},
		})
		if err != nil {
			t.Fatal(err)
		}
		exec(`UPDATE orders SET status = 4, paid_at = now(), return_window_ends_at = $2 WHERE id = $1`, o.ID, now.Add(-time.Hour))
		return o.ID
	}
	withReturn := func(status store.ReturnStatus, age time.Duration) string {
		t.Helper()
		id := completed()
		ret, err := returns.CreateReturn(ctx, store.OrderReturn{
			OrderID: id, BuyerID: "buyer_1", SellerID: "seller_1", Reason: "r", RefundAmount: 1000,
		})
		if err != nil {
			t.Fatal(err)
		}
		exec(`UPDATE order_returns SET status = $2, status_changed_at = $3 WHERE id = $1`, ret.ID, int32(status), now.Add(-age))
		return id
	}
	cash := func(state string) string {
		id := withReturn(store.ReturnStatusRefundDecided, 0)
		exec(`UPDATE orders SET paid_at = NULL WHERE id = $1`, id)
		exec(`INSERT INTO order_undos (id, order_id, seq, kind, return_id, actor, channel, before_value, value, goods_value, shipping_value,
				money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, decided_at, booking_state)
			SELECT 'return:' || id, order_id, 1, 'return', id, 'seller', 'seller_cash', 0, refund_amount, refund_amount, 0, refund_amount, 0, 0, false, $2, now(), now(), 'booked'
			FROM order_returns WHERE order_id = $1`, id, state)
		return id
	}
	day := 24 * time.Hour

	paid, shipped, inWindow := completed(), completed(), completed()
	exec(`UPDATE orders SET status = 2 WHERE id = $1`, paid)
	exec(`UPDATE orders SET status = 3 WHERE id = $1`, shipped)
	exec(`UPDATE orders SET return_window_ends_at = $2 WHERE id = $1`, inWindow, now.Add(time.Hour))
	stay := []string{
		paid, shipped, inWindow,
		withReturn(store.ReturnStatusPending, 0),
		withReturn(store.ReturnStatusApproved, 0),
		cash("seller_owes"),
		cash("seller_says_paid"),
		cash("seller_owes_ruled"),
		withReturn(store.ReturnStatusRejected, day),
	}
	closed := []string{
		completed(),
		withReturn(store.ReturnStatusRejected, 8*day),
		withReturn(store.ReturnStatusRefundDecided, 0),
		cash("cash_done"),
		cash("cash_closed"),
	}

	svc.SweepLifecycle(ctx, now)

	var got []string
	for _, row := range db.EnqueuedRows(ctx) {
		if row.EventType != events.OrderReturnsClosedEventType {
			continue
		}
		var env eventsv1.EventEnvelope
		if err := proto.Unmarshal(row.Payload, &env); err != nil {
			t.Fatal(err)
		}
		var ev orderv1.OrderReturnsClosed
		if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
			t.Fatal(err)
		}
		if ev.GetSellerId() != "seller_1" || ev.GetOrderId() != row.AggregateID ||
			env.GetEventId() != "order-returns-closed:"+row.AggregateID {
			t.Fatalf("event of %s: %v id %s", row.AggregateID, &ev, env.GetEventId())
		}
		got = append(got, ev.GetOrderId())
	}
	slices.Sort(got)
	slices.Sort(closed)
	if !slices.Equal(got, closed) {
		t.Fatalf("closed orders %v, want %v (open ones %v)", got, closed, stay)
	}
}

type releaseRig struct {
	t      *testing.T
	db     *pgOutbox
	orders *store.PostgresOrderRepository
	svc    *order.OrderService
	now    time.Time
}

func newReleaseRig(t *testing.T) *releaseRig {
	t.Helper()
	db := newPGOutbox(t.Context(), t)
	orders := db.orders()
	returns := db.returns(store.WithReturnsClosedOutbox(events.BuildReturnsClosedOutboxRow))
	svc := newSvc(t, orders, nil, returns, nil, nil, nil, nil, order.WithClock(time.Now))
	return &releaseRig{t: t, db: db, orders: orders, svc: svc, now: time.Now()}
}

func (r *releaseRig) exec(sql string, args ...any) {
	r.t.Helper()
	if _, err := r.db.pool.Exec(r.t.Context(), sql, args...); err != nil {
		r.t.Fatal(err)
	}
}

func (r *releaseRig) order(status store.OrderStatus, paid bool) string {
	r.t.Helper()
	o, err := r.orders.CreateOrder(r.t.Context(), store.Order{
		BuyerID: "buyer_1", SellerID: "seller_1", TotalAmount: 3000, Currency: "VND",
		Items: []store.OrderItem{{ListingID: "lst_1", Quantity: 1, UnitPrice: 3000}},
	})
	if err != nil {
		r.t.Fatal(err)
	}
	var paidAt *time.Time
	if paid {
		paidAt = &r.now
	}
	r.exec(`UPDATE orders SET status = $2, paid_at = $3, return_window_ends_at = $4 WHERE id = $1`,
		o.ID, int32(status), paidAt, r.now.Add(-time.Hour))
	return o.ID
}

func (r *releaseRig) book(orderID string) {
	r.t.Helper()
	ok, err := r.orders.ApplyUndoAnswer(r.t.Context(), store.UndoAnswer{
		UndoID: "cancel:" + orderID, OrderID: orderID, Version: 1, Booking: paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED,
	}, r.now)
	if err != nil || !ok {
		r.t.Fatalf("book %s: %v %v", orderID, ok, err)
	}
}

func (r *releaseRig) released() []string {
	r.t.Helper()
	r.svc.SweepLifecycle(r.t.Context(), r.now)
	var got []string
	for _, row := range r.db.EnqueuedRows(r.t.Context()) {
		if row.EventType == events.OrderReturnsClosedEventType {
			got = append(got, row.AggregateID)
		}
	}
	slices.Sort(got)
	return got
}

func (r *releaseRig) want(ids ...string) {
	r.t.Helper()
	slices.Sort(ids)
	if got := r.released(); !slices.Equal(got, ids) {
		r.t.Fatalf("released %v, want %v", got, ids)
	}
}

func TestAnUndoThatIsNotBookedHoldsTheOrder(t *testing.T) {
	r := newReleaseRig(t)
	withUndo := func(booking, code, money string) string {
		t.Helper()
		id := r.order(store.OrderStatusCompleted, true)
		r.exec(`INSERT INTO order_undos (id, order_id, seq, kind, actor, channel, before_value, value, goods_value, shipping_value,
				money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, decided_at, booking_state, answer_code, note)
			VALUES ('rpc:' || $1, $1, 1, 'goodwill', 'staff', 'provider', 0, 1000, 1000, 0, 1000, 0, 0, false, $4, now(), now(), $2, $3, 'n')`,
			id, booking, code, money)
		return id
	}
	waiting := withUndo("waiting", "", "to_send")
	refused := withUndo("refused", "above_payment", "to_send")
	stuck := withUndo("booked", "", "stuck")

	r.want(stuck)

	r.exec(`UPDATE order_undos SET booking_state = 'booked', answer_code = '' WHERE order_id = ANY($1)`, []string{waiting, refused})
	r.want(waiting, refused, stuck)
}

func TestACancelledOrderIsReleasedWhenItsUndoIsBooked(t *testing.T) {
	r := newReleaseRig(t)
	ctx := t.Context()
	var ids []string
	for _, from := range []store.OrderStatus{store.OrderStatusPending, store.OrderStatusPaid, store.OrderStatusShipped} {
		for _, paid := range []bool{true, false} {
			id := r.order(from, paid)
			if _, err := r.orders.UpdateOrderStatusFrom(ctx, id, store.OrderStatusCancelled, []store.OrderStatus{from}, ""); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, id)
		}
	}
	returns := r.db.returns()
	open, err := returns.CreateReturn(ctx, store.OrderReturn{OrderID: ids[4], BuyerID: "buyer_1", SellerID: "seller_1", Reason: "r", RefundAmount: 1000})
	if err != nil {
		t.Fatal(err)
	}
	owed, err := returns.CreateReturn(ctx, store.OrderReturn{
		OrderID: ids[5], BuyerID: "buyer_1", SellerID: "seller_1", Reason: "r", RefundAmount: 1000, Status: store.ReturnStatusRefundDecided,
	})
	if err != nil {
		t.Fatal(err)
	}
	r.exec(`INSERT INTO order_undos (id, order_id, seq, kind, return_id, actor, channel, before_value, value, goods_value, shipping_value,
			money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, decided_at, booking_state)
		VALUES ('return:' || $1, $2, 2, 'return', $1, 'seller', 'seller_cash', 0, 1000, 1000, 0, 1000, 0, 0, false, 'seller_owes', now(), now(), 'booked')`,
		owed.ID, ids[5])

	r.want()
	var done []string
	for _, id := range ids {
		r.book(id)
		done = append(done, id)
		r.want(slices.Clone(done)...)
	}

	for _, row := range r.db.EnqueuedRows(ctx) {
		if row.EventType != events.OrderReturnsClosedEventType {
			continue
		}
		var env eventsv1.EventEnvelope
		var ev orderv1.OrderReturnsClosed
		if err := proto.Unmarshal(row.Payload, &env); err != nil {
			t.Fatal(err)
		}
		if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
			t.Fatal(err)
		}
		if !ev.GetAllGoodsUndone() {
			t.Fatalf("event of %s: all_goods_undone is false", ev.GetOrderId())
		}
	}
	if ret, err := returns.GetReturn(ctx, open.ID); err != nil || ret.Status != store.ReturnStatusPending {
		t.Fatalf("the open return = %v, %v", ret.Status, err)
	}
}
