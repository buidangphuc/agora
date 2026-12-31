package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func returnUndo(t *testing.T, orderID, returnID string, amount int64) []byte {
	t.Helper()
	payload, err := proto.Marshal(&orderv1.UndoDecided{
		UndoId: "return:" + returnID, ReturnId: returnID, OrderId: orderID, BuyerId: "buyer-1", SellerId: "seller-1",
		Kind: orderv1.UndoKind_UNDO_KIND_RETURN, Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER, Value: amount, GoodsValue: amount,
		Money: amount, AskedValue: amount, GoodsPaid: 310000, GoodsUndone: amount, Currency: "VND",
		OrderValue: 310000, BorneBy: orderv1.UndoBearer_UNDO_BEARER_SELLER,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "evt-" + returnID, Type: settlement.UndoDecidedEventType, Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestAReturnRefundedWhileTheServiceIsStoppedIsAppliedOnceAfterItStartsAgain(t *testing.T) {
	url := migratedURL(t)
	brokers := testkit.Redpanda(t)
	db := dial(t, url)
	if _, err := db.Exec(context.Background(), `INSERT INTO payment_transactions (id, order_id, buyer_id, amount, status)
		VALUES ('pay-1', 'order-1', 'buyer-1', 310000, 2), ('pay-2', 'order-2', 'buyer-1', 310000, 2)`); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`INSERT INTO provider_receipts (provider, provider_txn_id, attempt_id, amount, received_at, next_try_at, status)
			VALUES ('mock', 'txn-1', 'a', 310000, now(), now(), 'DONE')`,
		`UPDATE payment_transactions SET settled_provider = 'mock', settled_provider_txn_id = 'txn-1' WHERE id = 'pay-1'`,
	} {
		if _, err := db.Exec(context.Background(), sql); err != nil {
			t.Fatal(err)
		}
	}
	sold := func(orderID string) int {
		var n int
		if err := db.QueryRow(context.Background(), `SELECT count(*) FROM ledger_batches WHERE batch_id = 'sale:' || $1`, orderID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	first := paySettings(testkit.FreePort(t), url, brokers)
	r := start(t, first)
	waitServing(t, r)
	testkit.Eventually(t, 90*time.Second, func() bool {
		testkit.Produce(t, brokers, first.Events.OrderTopic, "order-1", orderPaidWithBreakdown(t, "order-1", "seller-1"))
		return sold("order-1") == 1
	})
	r.cancel()
	select {
	case <-r.done:
	case <-time.After(20 * time.Second):
		t.Fatal("app did not stop")
	}

	testkit.Produce(t, brokers, first.Events.OrderTopic, "order-1", returnUndo(t, "order-1", "ret-1", 200000))
	testkit.Produce(t, brokers, first.Events.OrderTopic, "order-2", orderPaidWithBreakdown(t, "order-2", "seller-1"))

	r = start(t, paySettings(testkit.FreePort(t), url, brokers))
	waitServing(t, r)
	testkit.Eventually(t, 90*time.Second, func() bool { return sold("order-2") == 1 })

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	got, err := paymentv1.NewPaymentServiceClient(r.conn).GetPayment(asUser(ctx, "buyer-1"), &paymentv1.GetPaymentRequest{Id: "pay-1"})
	if err != nil {
		t.Fatal(err)
	}
	if tx := got.GetTransaction(); tx.GetStatus() != paymentv1.PaymentStatus_PAYMENT_STATUS_PARTIALLY_REFUNDED || tx.GetRefundedAmount() != 200000 {
		t.Errorf("payment = %v with %d refunded, want PARTIALLY_REFUNDED with 200000", tx.GetStatus(), tx.GetRefundedAmount())
	}
	rows, err := db.Query(ctx, `SELECT concat_ws(' ', b.seller_id, e.amount, b.reference_id) FROM ledger_batches b JOIN ledger_entries e USING (batch_id)
		WHERE b.kind = 'undo' AND e.account = 'buyer_money'`)
	if err != nil {
		t.Fatal(err)
	}
	deductions, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if len(deductions) != 1 || deductions[0] != "seller-1 200000 return:ret-1" {
		t.Errorf("deductions = %q, want one of 200000 for return:ret-1", deductions)
	}
}
