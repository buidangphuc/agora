package events_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (r *rig) twoLineOrder() store.Order {
	r.t.Helper()
	return r.createOrder(store.Order{
		TotalAmount: 535000, ShippingFee: 35000, Currency: "VND",
		Items: []store.OrderItem{
			{ListingID: "listing-1", VariantID: "var-1", Quantity: 2, UnitPrice: 200000},
			{ListingID: "listing-2", Quantity: 1, UnitPrice: 100000},
		},
	})
}

func (r *rig) backdateSale(id string) time.Time {
	r.t.Helper()
	paidAt := time.Date(2026, 10, 5, 9, 30, 0, 0, time.UTC)
	_, err := r.pool.Exec(context.Background(), `UPDATE orders SET paid_at = $2 WHERE id = $1`, id, paidAt)
	require.NoError(r.t, err)
	return paidAt
}

func (r *rig) factOf(eventID string, into proto.Message) {
	r.t.Helper()
	var payload []byte
	require.NoError(r.t, r.pool.QueryRow(context.Background(),
		`SELECT payload FROM order_outbox_events WHERE event_id = $1`, eventID).Scan(&payload))
	decodeEnvelope(r.t, payload, into)
}

func (r *rig) approvedReturn(o store.Order, amount int64) string {
	r.t.Helper()
	ctx := context.Background()
	var was int32
	require.NoError(r.t, r.pool.QueryRow(ctx, `SELECT status FROM orders WHERE id = $1`, o.ID).Scan(&was))
	_, err := r.pool.Exec(ctx, `UPDATE orders SET status = 3, delivered_at = now() WHERE id = $1`, o.ID)
	require.NoError(r.t, err)
	ret, err := r.returns.CreateReturnCapped(ctx, store.OrderReturn{
		OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "damaged", RefundAmount: amount,
	}, time.Now())
	require.NoError(r.t, err)
	_, err = r.pool.Exec(ctx, `UPDATE orders SET status = $2 WHERE id = $1`, o.ID, was)
	require.NoError(r.t, err)
	_, err = r.returns.TransitionReturn(ctx, ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER})
	require.NoError(r.t, err)
	return ret.ID
}

func (r *rig) refund(returnID string) error {
	_, err := r.returns.RefundReturn(context.Background(), returnID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER})
	return err
}

func (r *rig) refundFact(returnID string) *orderv1.UndoDecided {
	r.t.Helper()
	var ev orderv1.UndoDecided
	r.factOf(events.UndoDecidedEventID("return:"+returnID), &ev)
	return &ev
}

func assertSaleLines(t *testing.T, got []*orderv1.OrderLineItemFact) {
	t.Helper()
	want := map[string]*orderv1.OrderLineItemFact{
		"listing-1": {ListingId: "listing-1", VariantId: "var-1", SellerId: "seller-1", Quantity: 2, UnitPrice: 200000, Currency: "VND"},
		"listing-2": {ListingId: "listing-2", SellerId: "seller-1", Quantity: 1, UnitPrice: 100000, Currency: "VND"},
	}
	require.Len(t, got, len(want))
	for _, line := range got {
		assert.True(t, proto.Equal(want[line.GetListingId()], line), "line %v", line)
	}
}

func TestCancelledPaidOrderNamesItsLinesAndSaleTime(t *testing.T) {
	r := newRig(t)
	o := r.twoLineOrder()
	r.pay(o.ID)
	paidAt := r.backdateSale(o.ID)
	_, err := r.orders.UpdateOrderStatusFrom(context.Background(), o.ID, store.OrderStatusCancelled, cancelFrom, "")
	require.NoError(t, err)

	var ev orderv1.OrderCancelled
	r.factOf(events.OrderCancelledEventID(o.ID), &ev)
	assertSaleLines(t, ev.GetItems())
	assert.True(t, paidAt.Equal(ev.GetPaidAt().AsTime()), "paid_at %v", ev.GetPaidAt().AsTime())
	assert.True(t, ev.GetCancelledAt().AsTime().After(paidAt))
}

func TestCancelledUnpaidOrderHasNoSaleTime(t *testing.T) {
	r := newRig(t)
	o := r.twoLineOrder()
	_, err := r.orders.UpdateOrderStatusFrom(context.Background(), o.ID, store.OrderStatusCancelled, cancelFrom, "")
	require.NoError(t, err)

	var ev orderv1.OrderCancelled
	r.factOf(events.OrderCancelledEventID(o.ID), &ev)
	assert.Equal(t, orderv1.OrderStatus_ORDER_STATUS_PENDING, ev.GetPreviousStatus())
	assert.Nil(t, ev.GetPaidAt())
	assertSaleLines(t, ev.GetItems())
}

func TestRefundedReturnsCarryTheRunningRefund(t *testing.T) {
	r := newRig(t)
	o := r.twoLineOrder()
	r.pay(o.ID)
	paidAt := r.backdateSale(o.ID)
	first, second := r.approvedReturn(o, 200000), r.approvedReturn(o, 300000)
	require.NoError(t, r.refund(first))
	require.NoError(t, r.refund(second))

	for _, tc := range []struct {
		id           string
		amount, upTo int64
	}{{first, 200000, 200000}, {second, 300000, 500000}} {
		ev := r.refundFact(tc.id)
		assert.Equal(t, tc.amount, ev.GetValue())
		assert.Equal(t, tc.upTo, ev.GetBeforeValue()+ev.GetValue())
		assert.Equal(t, int64(500000), ev.GetGoodsPaid())
		assert.True(t, paidAt.Equal(ev.GetSalePaidAt().AsTime()), "paid_at %v", ev.GetSalePaidAt().AsTime())
		assertSaleLines(t, ev.GetOrderItems())
	}
}

func TestConcurrentRefundsCarryDifferentSums(t *testing.T) {
	r := newRig(t)
	for round := range 20 {
		o := r.twoLineOrder()
		r.pay(o.ID)
		ids := []string{r.approvedReturn(o, 200000), r.approvedReturn(o, 300000)}
		errs := make([]error, len(ids))
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i, id := range ids {
			wg.Add(1)
			go func() { defer wg.Done(); <-start; errs[i] = r.refund(id) }()
		}
		close(start)
		wg.Wait()
		for _, err := range errs {
			require.NoError(t, err)
		}
		first, second := r.refundFact(ids[0]), r.refundFact(ids[1])
		sums := []int64{first.GetBeforeValue() + first.GetValue(), second.GetBeforeValue() + second.GetValue()}
		assert.Contains(t, [][]int64{{200000, 500000}, {500000, 300000}}, sums, "round %d", round)
	}
}
