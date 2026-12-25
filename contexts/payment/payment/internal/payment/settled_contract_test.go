package payment_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func remarshal(t *testing.T, m proto.Message) []byte {
	t.Helper()
	b, err := proto.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestTheSettledEventMatchesTheGoldenFileThatOrderReads(t *testing.T) {
	ctx := context.Background()
	svc, repo, writer, orders := setupOutboxService()
	orders.orders["order-1"] = &orderv1.Order{Id: "order-1", Status: orderv1.OrderStatus_ORDER_STATUS_PENDING}
	if _, err := repo.CreateTransaction(ctx, store.PaymentTransaction{
		ID: "payment-1", OrderID: "order-1", BuyerID: "buyer-1", Amount: 300000,
	}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _, err := svc.ProcessMockPayment(ctx, "payment-1", true); err != nil || !ok {
		t.Fatalf("settle: %v, %v", ok, err)
	}

	var env eventsv1.EventEnvelope
	var ev paymentv1.PaymentSettled
	if err := proto.Unmarshal(writer.Rows()[0].Payload, &env); err != nil {
		t.Fatal(err)
	}
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		t.Fatal(err)
	}
	if env.GetEventId() == "" || env.GetOccurredAt() == nil || ev.GetOccurredAt() == "" {
		t.Fatalf("the event has no id or time: %v %v", &env, &ev)
	}
	at := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	env.EventId, env.OccurredAt, ev.OccurredAt = "event-1", timestamppb.New(at), at.Format(time.RFC3339)
	env.Payload = remarshal(t, &ev)
	testkit.MatchGoldenEvent(t, "testdata/payment_settled.golden.json", remarshal(t, &env), &eventsv1.EventEnvelope{}, &paymentv1.PaymentSettled{})
}
