package events_test

import (
	"errors"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheRefundedEventMatchesTheGoldenFileThatOrderReads(t *testing.T) {
	refund := store.AppliedRefund{
		OrderID: "order-1", RefundedTotal: 200000,
		Refund: store.Refund{
			ID: "rpc:refund-1", PaymentID: "payment-1", Source: store.RefundSourceSellerOrAdmin, SourceID: "refund-1",
			RequestedAmount: 200000, Amount: 200000, Reason: "broken on arrival", CreatedAt: time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC),
		},
	}
	row, err := events.BuildPaymentRefundedOutboxRow(refund)
	if err != nil {
		t.Fatal(err)
	}
	if row.AggregateType != "Payment" || row.AggregateID != "order-1" || row.EventType != events.PaymentRefundedEventType || row.EventID != "payment-refunded:rpc:refund-1" {
		t.Errorf("row = %s %s %s %s", row.AggregateType, row.AggregateID, row.EventType, row.EventID)
	}
	testkit.MatchGoldenEvent(t, "testdata/payment_refunded.golden.json", row.Payload, &eventsv1.EventEnvelope{}, &paymentv1.PaymentRefunded{})
}

func TestEveryRefundSourceHasAWireValue(t *testing.T) {
	for source, want := range map[string]paymentv1.PaymentRefundSource{
		store.RefundSourceSellerOrAdmin: paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_SELLER_OR_ADMIN,
		store.RefundSourceReturn:        paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_RETURN,
		store.RefundSourceOrderCancel:   paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_ORDER_CANCEL,
	} {
		row, err := events.BuildPaymentRefundedOutboxRow(store.AppliedRefund{OrderID: "o", Refund: store.Refund{ID: "k", Source: source, Amount: 1}})
		if err != nil {
			t.Fatal(err)
		}
		var env eventsv1.EventEnvelope
		var ev paymentv1.PaymentRefunded
		if err := errors.Join(proto.Unmarshal(row.Payload, &env), proto.Unmarshal(env.GetPayload(), &ev)); err != nil {
			t.Fatal(err)
		}
		if ev.GetSource() != want {
			t.Errorf("source %s is announced as %v, want %v", source, ev.GetSource(), want)
		}
	}
	if _, err := events.BuildPaymentRefundedOutboxRow(store.AppliedRefund{OrderID: "o", Refund: store.Refund{ID: "k", Source: "OTHER", Amount: 1}}); err == nil {
		t.Error("an unknown source is announced")
	}
}
