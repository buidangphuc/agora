package app_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func orderPaidWithBreakdown(t *testing.T, orderID, seller string) []byte {
	t.Helper()
	payload, err := proto.Marshal(&orderv1.OrderPaidEvent{
		OrderId: orderID, BuyerId: "buyer-1", SellerId: seller, TotalAmount: 310000, Currency: "VND",
		Items:         []*orderv1.OrderLineItemFact{{ListingId: "l-1", SellerId: seller, Quantity: 1, UnitPrice: 300000}},
		ItemsSubtotal: proto.Int64(300000), ShippingFee: proto.Int64(30000),
		ShopDiscountAmount: proto.Int64(20000), PlatformDiscountAmount: proto.Int64(0),
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "evt-" + orderID, Type: settlement.OrderPaidEventType, Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestAConsumedOrderPaysTheConfiguredCommissionAndHoldsTheProceeds(t *testing.T) {
	url := migratedURL(t)
	brokers := testkit.Redpanda(t)
	db := dial(t, url)
	if _, err := db.Exec(context.Background(), `INSERT INTO payment_transactions (id, order_id, buyer_id, amount, status)
		VALUES ('pay-1', 'order-1', 'buyer-1', 310000, 2)`); err != nil {
		t.Fatal(err)
	}
	s := paySettings(testkit.FreePort(t), url, brokers)
	s.Commission.RateBps = 700
	r := start(t, s)
	waitServing(t, r)

	booked := func() []string {
		rows, err := db.Query(context.Background(), `SELECT concat_ws(' ', b.seller_id, e.account, e.amount, b.reference_id, b.commission_rate_bps)
			FROM ledger_batches b JOIN ledger_entries e USING (batch_id) ORDER BY e.account`)
		if err != nil {
			t.Fatal(err)
		}
		lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return lines
	}
	testkit.Eventually(t, 90*time.Second, func() bool {
		testkit.Produce(t, brokers, s.Events.OrderTopic, "order-1", orderPaidWithBreakdown(t, "order-1", "seller-1"))
		return len(booked()) > 0
	})
	want := []string{"seller-1 buyer_money -310000 order-1 700", "seller-1 commission 19600 order-1 700", "seller-1 seller 290400 order-1 700"}
	if got := booked(); !slices.Equal(got, want) {
		t.Fatalf("ledger %q, want %q", got, want)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "x-principal-id", "service-identity", "x-principal-type", "service", "x-principal-scopes", "payment.internal.read")
	funds, err := paymentv1.NewPaymentServiceClient(r.conn).GetPayoutObligations(ctx, &paymentv1.GetPayoutObligationsRequest{UserId: "seller-1"})
	if err != nil {
		t.Fatal(err)
	}
	if funds.GetHeldBalance() != 290400 || funds.GetAvailableBalance() != 0 {
		t.Fatalf("held %d and available %d, want 290400 and 0", funds.GetHeldBalance(), funds.GetAvailableBalance())
	}
}
