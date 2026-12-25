package events_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func goldenOrder() store.Order {
	return store.Order{
		ID: "order-1", BuyerID: "buyer-1", SellerID: "seller-1", Currency: "VND",
		ItemsSubtotal: 300000, ShippingFee: 30000, DiscountAmount: 30000, PlatformDiscountAmount: 10000, TotalAmount: 300000,
		Items: []store.OrderItem{
			{ListingID: "listing-1", VariantID: "variant-1", Quantity: 2, UnitPrice: 100000},
			{ListingID: "listing-2", Quantity: 1, UnitPrice: 100000},
		},
		UpdatedAt: time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC),
	}
}

func TestTheEventsThatPaymentSettlesOnMatchTheirGoldenFiles(t *testing.T) {
	paidAt := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	shipBy := paidAt.Add(48 * time.Hour)
	paid := goldenOrder()
	paid.PaidAt, paid.ShipBy = &paidAt, &shipBy
	unpaid := goldenOrder()
	unpaid.ID, unpaid.CancelReason = "order-2", int32(orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED)
	refunded := goldenOrder()
	refunded.ID, refunded.PaidAt = "order-3", &paidAt
	refunded.UpdatedAt = paidAt.Add(time.Hour)

	for name, c := range map[string]struct {
		build   func() (outbox.Row, error)
		payload proto.Message
	}{
		"order_paid":             {func() (outbox.Row, error) { return events.BuildPaidOutboxRow(paid) }, &orderv1.OrderPaidEvent{}},
		"order_cancelled_unpaid": {func() (outbox.Row, error) { return events.BuildCancelledOutboxRow(unpaid) }, &orderv1.OrderCancelled{}},
		"order_cancelled_paid":   {func() (outbox.Row, error) { return events.BuildCancelledOutboxRow(refunded) }, &orderv1.OrderCancelled{}},
		"return_refunded": {func() (outbox.Row, error) {
			return events.BuildReturnRefundedOutboxRow(store.ReturnRefund{
				Return: store.OrderReturn{
					ID: "return-1", OrderID: paid.ID, BuyerID: paid.BuyerID, SellerID: paid.SellerID,
					RefundAmount: 120000, UpdatedAt: paidAt.Add(72 * time.Hour),
				},
				Currency: paid.Currency, PaidAt: paidAt, Items: paid.Items, GoodsAmount: 270000, CumulativeRefunded: 120000,
			})
		}, &orderv1.ReturnRefunded{}},
	} {
		t.Run(name, func(t *testing.T) {
			row, err := c.build()
			if err != nil {
				t.Fatal(err)
			}
			testkit.MatchGoldenEvent(t, "testdata/"+name+".golden.json", row.Payload, &eventsv1.EventEnvelope{}, c.payload)
		})
	}
}

func TestTheSettledEventThatPaymentProducesPaysTheOrder(t *testing.T) {
	ctx := context.Background()
	r := newRig(t)
	var settled paymentv1.PaymentSettled
	value := testkit.GoldenEvent(t, "../../../../payment/payment/internal/payment/testdata/payment_settled.golden.json", &eventsv1.EventEnvelope{}, &settled)
	o := r.createOrder(store.Order{ID: settled.GetOrderId()})

	if err := r.paymentHandler().Handle(ctx, consume.Record{Topic: "payment.events", Key: []byte(o.ID), Value: value}); err != nil {
		t.Fatal(err)
	}
	if got := r.order(o.ID); got.Status != store.OrderStatusPaid || got.PaidAt == nil {
		t.Fatalf("order status %v paid at %v, want PAID", got.Status, got.PaidAt)
	}
	if n := r.outboxRowsOfType(o.ID, events.OrderPaidEventType); n != 1 {
		t.Fatalf("%d OrderPaidEvent rows, want 1", n)
	}
}
