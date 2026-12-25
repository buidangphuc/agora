package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestTheRunningServiceAnnouncesARefund(t *testing.T) {
	url := migratedURL(t)
	s := paySettings(testkit.FreePort(t), url, testkit.Redpanda(t))
	s.MockData.Adapters = "payment-provider"
	s.Upstream.OrderAddr = startPendingOrders(t)
	r := start(t, s)
	waitServing(t, r)
	paymentID := payOrder(t, r, "order-1")

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := paymentv1.NewPaymentServiceClient(r.conn).RefundPayment(asUser(ctx, "seller-1"),
		&paymentv1.RefundPaymentRequest{PaymentId: paymentID, RefundId: "r1", Amount: 50000, Reason: "late"}); err != nil {
		t.Fatalf("refund: %v", err)
	}

	var payload []byte
	if err := dial(t, url).QueryRow(ctx, `SELECT payload FROM payment_outbox_events
		WHERE aggregate_id = 'order-1' AND event_type = 'platform.payment.v1.PaymentRefunded'`).Scan(&payload); err != nil {
		t.Fatalf("read the announced refund: %v", err)
	}
	var env eventsv1.EventEnvelope
	var ev paymentv1.PaymentRefunded
	if err := errors.Join(proto.Unmarshal(payload, &env), proto.Unmarshal(env.GetPayload(), &ev)); err != nil {
		t.Fatal(err)
	}
	if ev.GetPaymentId() != paymentID || ev.GetRefundKey() != "rpc:r1" || ev.GetAmount() != 50000 {
		t.Fatalf("announced %v", &ev)
	}
}
