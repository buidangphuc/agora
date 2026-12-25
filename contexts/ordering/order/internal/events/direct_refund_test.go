package events_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const (
	paymentRefundedType = "platform.payment.v1.PaymentRefunded"
	sellerOrAdmin       = paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_SELLER_OR_ADMIN
)

var refundedAt = time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC)

func directRefund(orderID, key string, amount int64) *paymentv1.PaymentRefunded {
	return &paymentv1.PaymentRefunded{
		PaymentId: "pay-1", OrderId: orderID, RefundKey: key, Source: sellerOrAdmin,
		RequestedAmount: amount, Amount: amount, RefundedTotal: amount, RefundedAt: timestamppb.New(refundedAt),
	}
}

func (r *rig) deliverRefund(eventID string, ev *paymentv1.PaymentRefunded) error {
	r.t.Helper()
	payload, err := proto.Marshal(ev)
	require.NoError(r.t, err)
	return r.paymentHandler().Handle(context.Background(), rawEnvelope(r.t, eventID, paymentRefundedType, payload))
}

func (r *rig) recordedRefund(key string) *orderv1.OrderRefundRecorded {
	r.t.Helper()
	var ev orderv1.OrderRefundRecorded
	r.factOf(events.OrderRefundRecordedEventID(key), &ev)
	return &ev
}

func TestARedeliveredDirectRefundIsRecordedOnce(t *testing.T) {
	r := newRig(t)
	o := r.twoLineOrder()
	r.pay(o.ID)
	for _, eventID := range []string{"evt-1", "evt-1", "evt-2"} {
		require.NoError(t, r.deliverRefund(eventID, directRefund(o.ID, "rpc:a", 200000)))
	}
	got := r.order(o.ID)
	assert.Equal(t, int64(200000), got.DirectRefundedAmount)
	assert.Equal(t, store.OrderStatusPaid, got.Status)
	assert.Equal(t, 1, r.outboxRowsOfType(o.ID, events.OrderRefundRecordedEventType))
}

func TestRefundsThatTheOrderStartedAreIgnored(t *testing.T) {
	r := newRig(t)
	o := r.twoLineOrder()
	r.pay(o.ID)
	for i, source := range []paymentv1.PaymentRefundSource{
		paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_RETURN,
		paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_ORDER_CANCEL,
		paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_LEGACY,
		paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_UNSPECIFIED,
	} {
		ev := directRefund(o.ID, "key-"+source.String(), 200000)
		ev.Source = source
		require.NoError(t, r.deliverRefund("evt-"+string(rune('a'+i)), ev), source)
	}
	assert.Zero(t, r.order(o.ID).DirectRefundedAmount)
	assert.Zero(t, r.outboxRowsOfType(o.ID, events.OrderRefundRecordedEventType))
}

func TestAnUnusableDirectRefundIsParked(t *testing.T) {
	r := newRig(t)
	o := r.twoLineOrder()
	r.pay(o.ID)
	for name, ev := range map[string]*paymentv1.PaymentRefunded{
		"no order id":      directRefund("", "rpc:a", 200000),
		"no refund key":    directRefund(o.ID, "", 200000),
		"no money":         directRefund(o.ID, "rpc:a", 0),
		"negative money":   directRefund(o.ID, "rpc:a", -1),
		"an unknown order": directRefund("nobody", "rpc:a", 200000),
	} {
		err := r.deliverRefund("evt-"+name, ev)
		assert.Equal(t, parked, ackOf(err), "%s: %v", name, err)
	}
	broken := r.paymentHandler().Handle(context.Background(), rawEnvelope(t, "evt-x", paymentRefundedType, []byte{0xff, 0xff}))
	assert.Equal(t, parked, ackOf(broken))
	assert.Zero(t, r.order(o.ID).DirectRefundedAmount)
	assert.Zero(t, r.count(`SELECT count(*) FROM order_direct_refunds`))
}

func TestADirectRefundIsRetriedWhenTheStoreIsDown(t *testing.T) {
	payload, err := proto.Marshal(directRefund("o-1", "rpc:a", 200000))
	require.NoError(t, err)
	ledger := &memoryLedger{}
	h := events.NewPaymentHandler(&scriptedOrders{writeErr: errStoreDown}, ledger, quietLogger())
	got := h.Handle(context.Background(), rawEnvelope(t, "evt-1", paymentRefundedType, payload))
	assert.Equal(t, retried, ackOf(got))
	assert.True(t, errors.Is(got, errStoreDown))
	assert.Empty(t, ledger.marked)
}

func TestTheRefundThatPaymentProducesIsRecorded(t *testing.T) {
	r := newRig(t)
	var refunded paymentv1.PaymentRefunded
	value := testkit.GoldenEvent(t, "../../../../payment/payment/internal/events/testdata/payment_refunded.golden.json", &eventsv1.EventEnvelope{}, &refunded)
	o := r.createOrder(store.Order{ID: refunded.GetOrderId(), TotalAmount: 500000})
	r.pay(o.ID)

	require.NoError(t, r.paymentHandler().Handle(context.Background(), consume.Record{Topic: "payment.events", Key: []byte(o.ID), Value: value}))
	assert.Equal(t, refunded.GetAmount(), r.order(o.ID).DirectRefundedAmount)
}

func TestDirectRefundsAndReturnsCarryOneRunningSum(t *testing.T) {
	r := newRig(t)
	o := r.twoLineOrder()
	r.pay(o.ID)
	paidAt := r.backdateSale(o.ID)

	require.NoError(t, r.deliverRefund("evt-1", directRefund(o.ID, "rpc:a", 100000)))
	returned := r.approvedReturn(o, 200000)
	require.NoError(t, r.refund(returned))
	require.NoError(t, r.deliverRefund("evt-2", directRefund(o.ID, "rpc:b", 235000)))

	assert.Equal(t, int64(300000), r.refundFact(returned).GetCumulativeRefundedAmount())
	for _, tc := range []struct {
		key          string
		amount, upTo int64
	}{{"rpc:a", 100000, 100000}, {"rpc:b", 235000, 535000}} {
		ev := r.recordedRefund(tc.key)
		assertSaleLines(t, ev.GetItems())
		ev.Items = nil
		want := &orderv1.OrderRefundRecorded{
			RefundKey: tc.key, OrderId: o.ID, BuyerId: "buyer-1", SellerId: "seller-1", RefundAmount: tc.amount, Currency: "VND",
			RefundedAt: timestamppb.New(refundedAt), PaidAt: timestamppb.New(paidAt), GoodsAmount: 500000, CumulativeRefundedAmount: tc.upTo,
		}
		assert.True(t, proto.Equal(want, ev), "got %v, want %v", ev, want)
	}
}

func TestADirectRefundAfterTheCancelCorrectsNoSale(t *testing.T) {
	r := newRig(t)
	for name, pay := range map[string]bool{"paid and cancelled": true, "cancelled before the payment arrived": false} {
		t.Run(name, func(t *testing.T) {
			o := r.twoLineOrder()
			if pay {
				r.pay(o.ID)
			}
			_, err := r.orders.UpdateOrderStatusFrom(context.Background(), o.ID, store.OrderStatusCancelled, cancelFrom, "")
			require.NoError(t, err)
			require.NoError(t, r.deliverRefund("evt-"+o.ID, directRefund(o.ID, "rpc:"+o.ID, 200000)))

			ev := r.recordedRefund("rpc:" + o.ID)
			assert.True(t, ev.GetNoSale())
			assert.Equal(t, int64(200000), ev.GetRefundAmount())
			got := r.order(o.ID)
			assert.Equal(t, store.OrderStatusCancelled, got.Status)
			assert.Equal(t, int64(200000), got.DirectRefundedAmount)
		})
	}
}

func TestTheCancelNamesWhatWasRefundedBefore(t *testing.T) {
	r := newRig(t)
	for name, refunded := range map[string]int64{"nothing": 0, "a part": 200000} {
		t.Run(name, func(t *testing.T) {
			o := r.twoLineOrder()
			r.pay(o.ID)
			var wantGoods int64
			if refunded > 0 {
				wantGoods = 500000
				require.NoError(t, r.deliverRefund("evt-"+o.ID, directRefund(o.ID, "rpc:"+o.ID, refunded)))
				assert.False(t, r.recordedRefund("rpc:"+o.ID).GetNoSale())
			}
			_, err := r.orders.UpdateOrderStatusFrom(context.Background(), o.ID, store.OrderStatusCancelled, cancelFrom, "")
			require.NoError(t, err)

			var ev orderv1.OrderCancelled
			r.factOf(events.OrderCancelledEventID(o.ID), &ev)
			assert.Equal(t, refunded, ev.GetRefundedAmount())
			assert.Equal(t, wantGoods, ev.GetGoodsAmount())
		})
	}
}

func TestADirectRefundWithXuCountsInValue(t *testing.T) {
	r := newRig(t)
	o := r.createOrder(store.Order{ID: "xu-order", XuAmount: 80000, TotalAmount: 20000})
	r.pay(o.ID)
	ev := directRefund(o.ID, "rpc:a", 0)
	ev.XuAmount = 30000
	require.NoError(t, r.deliverRefund("evt-1", ev))
	assert.Equal(t, int64(30000), r.order(o.ID).DirectRefundedAmount)
	got := r.recordedRefund("rpc:a")
	assert.Equal(t, int64(30000), got.GetRefundAmount())
	assert.Equal(t, int64(30000), got.GetXuAmount())
	assert.Equal(t, int64(100000), got.GetGoodsAmount())
	require.NoError(t, r.deliverRefund("evt-2", func() *paymentv1.PaymentRefunded {
		both := directRefund(o.ID, "rpc:b", 5000)
		both.XuAmount = 2000
		return both
	}()))
	assert.Equal(t, int64(37000), r.order(o.ID).DirectRefundedAmount)
}
