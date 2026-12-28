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
	cash := func(id string, share int64, valued bool) string {
		exec(`UPDATE orders SET paid_at = NULL, xu_amount = $2 WHERE id = $1`, id, share)
		if valued {
			exec(`UPDATE order_returns SET valued_at = now(), cash_part = refund_amount WHERE order_id = $1`, id)
		}
		return id
	}
	discounted := func(id string) string {
		exec(`UPDATE orders SET platform_discount_amount = 200 WHERE id = $1`, id)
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
		cash(withReturn(store.ReturnStatusApproved, 0), 500, false),
		discounted(cash(withReturn(store.ReturnStatusApproved, 0), 0, false)),
		withReturn(store.ReturnStatusRejected, day),
	}
	closed := []string{
		completed(),
		withReturn(store.ReturnStatusRejected, 8*day),
		withReturn(store.ReturnStatusRefunded, 0),
		cash(withReturn(store.ReturnStatusApproved, 0), 500, true),
		cash(withReturn(store.ReturnStatusApproved, 0), 0, false),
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
