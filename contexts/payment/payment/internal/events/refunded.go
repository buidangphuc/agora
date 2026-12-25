package events

import (
	"fmt"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const PaymentRefundedEventType = "platform.payment.v1.PaymentRefunded"

var refundSources = map[string]paymentv1.PaymentRefundSource{
	store.RefundSourceSellerOrAdmin: paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_SELLER_OR_ADMIN,
	store.RefundSourceReturn:        paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_RETURN,
	store.RefundSourceOrderCancel:   paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_ORDER_CANCEL,
}

func BuildPaymentRefundedOutboxRow(refund store.AppliedRefund) (outbox.Row, error) {
	r := refund.Refund
	source, ok := refundSources[r.Source]
	if !ok {
		return outbox.Row{}, fmt.Errorf("refund source %q has no wire value", r.Source)
	}
	eventID, refundedAt := "payment-refunded:"+r.ID, timestamppb.New(r.CreatedAt)
	payload, err := proto.Marshal(&paymentv1.PaymentRefunded{
		PaymentId:       r.PaymentID,
		OrderId:         refund.OrderID,
		RefundKey:       r.ID,
		Source:          source,
		RequestedAmount: r.RequestedAmount,
		Amount:          r.Amount,
		RefundedTotal:   refund.RefundedTotal,
		RefundedAt:      refundedAt,
		XuAmount:        r.XuAmount,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal PaymentRefunded: %w", err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       PaymentRefundedEventType,
		OccurredAt: refundedAt,
		Payload:    payload,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal EventEnvelope: %w", err)
	}
	return outbox.Row{
		EventID:       eventID,
		AggregateType: "Payment",
		AggregateID:   refund.OrderID,
		EventType:     PaymentRefundedEventType,
		Payload:       value,
	}, nil
}
