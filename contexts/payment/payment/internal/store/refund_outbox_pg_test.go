package store_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func announcingLedger(t *testing.T, pool *pgxpool.Pool, s stores) stores {
	t.Helper()
	s.settle = store.NewPostgresSettlementLedger(pool, store.WithRefundOutbox(newOutbox(t, pool), events.BuildPaymentRefundedOutboxRow))
	return s
}

func announcedRefunds(t *testing.T, pool *pgxpool.Pool, orderID string) []*paymentv1.PaymentRefunded {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT payload FROM `+outboxTable+`
		WHERE aggregate_type = 'Payment' AND aggregate_id = $1 AND event_type = 'platform.payment.v1.PaymentRefunded' ORDER BY seq`, orderID)
	if err != nil {
		t.Fatal(err)
	}
	payloads, err := pgx.CollectRows(rows, pgx.RowTo[[]byte])
	if err != nil {
		t.Fatal(err)
	}
	var out []*paymentv1.PaymentRefunded
	for _, p := range payloads {
		var env eventsv1.EventEnvelope
		var ev paymentv1.PaymentRefunded
		if err := errors.Join(proto.Unmarshal(p, &env), proto.Unmarshal(env.GetPayload(), &ev)); err != nil {
			t.Fatal(err)
		}
		out = append(out, &ev)
	}
	return out
}

func TestARefundAndItsReplayAreAnnouncedOnce(t *testing.T) {
	postgresOnly(t, func(t *testing.T, s stores, pool *pgxpool.Pool) {
		s = announcingLedger(t, pool, s)
		payment := paidTx(t, s, "o", 500000)
		for range 2 {
			if _, err := rpcRefund(context.Background(), s, payment.ID, "r1", 200000); err != nil {
				t.Fatal(err)
			}
		}
		got := announcedRefunds(t, pool, "o")
		if len(got) != 1 {
			t.Fatalf("%d PaymentRefunded rows, want 1", len(got))
		}
		if got[0].GetRefundedAt() == nil {
			t.Error("the event has no time")
		}
		got[0].RefundedAt = nil
		want := &paymentv1.PaymentRefunded{
			PaymentId: payment.ID, OrderId: "o", RefundKey: "rpc:r1",
			Source:          paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_SELLER_OR_ADMIN,
			RequestedAmount: 200000, Amount: 200000, RefundedTotal: 200000,
		}
		if !proto.Equal(got[0], want) {
			t.Errorf("announced %v, want %v", got[0], want)
		}

		if _, err := rpcRefund(context.Background(), s, payment.ID, "r2", 100000); err != nil {
			t.Fatal(err)
		}
		if got := announcedRefunds(t, pool, "o"); len(got) != 2 || got[1].GetAmount() != 100000 || got[1].GetRefundedTotal() != 300000 {
			t.Errorf("after a second refund: %v", got)
		}
	})
}

func TestARefundThatCannotBeAnnouncedIsNotApplied(t *testing.T) {
	postgresOnly(t, func(t *testing.T, s stores, pool *pgxpool.Pool) {
		payment, _ := settle(t, s, "o", "seller", 500000, withBreakdown(500000, 0, 500))
		before := moneyState(t, pool)
		down := errors.New("no row")
		s.settle = store.NewPostgresSettlementLedger(pool, store.WithRefundOutbox(newOutbox(t, pool),
			func(store.AppliedRefund) (outbox.Row, error) { return outbox.Row{}, down }))

		if _, err := rpcRefund(context.Background(), s, payment.ID, "r1", 200000); !errors.Is(err, down) {
			t.Fatalf("refund error = %v, want %v", err, down)
		}
		wantLines(t, "money after the failed refund", moneyState(t, pool), before)
		if n := outboxCount(t, pool); n != 0 {
			t.Errorf("%d outbox rows, want 0", n)
		}
	})
}

func TestARefundOfNothingIsNotAnnounced(t *testing.T) {
	postgresOnly(t, func(t *testing.T, s stores, pool *pgxpool.Pool) {
		s = announcingLedger(t, pool, s)
		payment := paidTx(t, s, "o", 500000)
		if _, err := rpcRefund(context.Background(), s, payment.ID, "all", 500000); err != nil {
			t.Fatal(err)
		}
		res, err := s.settle.ApplyRefund(context.Background(), store.RefundRequest{
			PaymentID: payment.ID, Key: "return:ret-1", Source: store.RefundSourceReturn, SourceID: "ret-1",
			Requested: 100000, Mode: store.RefundClamp,
		})
		if err != nil || !res.Created || res.Refund.Amount != 0 {
			t.Fatalf("return refund = %+v, %v, want a recorded refund of 0", res, err)
		}
		if got := announcedRefunds(t, pool, "o"); len(got) != 1 || got[0].GetRefundKey() != "rpc:all" {
			t.Errorf("announced %v, want the first refund only", got)
		}
	})
}

func TestTheSettlementLeavesBeforeTheRefund(t *testing.T) {
	postgresOnly(t, func(t *testing.T, s stores, pool *pgxpool.Pool) {
		s = announcingLedger(t, pool, s)
		ob := newOutbox(t, pool)
		insertPendingPayment(t, pool, "pay-1", "o")
		if _, err := store.NewPgTxWriter(pool, ob).SettleTx(context.Background(), "pay-1", store.PaymentStatusPaid, "ref", settleWithEnvelope("evt-1")); err != nil {
			t.Fatal(err)
		}
		if _, err := rpcRefund(context.Background(), s, "pay-1", "r1", 100000); err != nil {
			t.Fatal(err)
		}

		rec := testkit.NewRecorder()
		relayUntilQuiet(t, newRelayer(t, ob, rec), 4)
		var types []string
		for _, r := range rec.Records() {
			var env eventsv1.EventEnvelope
			if err := proto.Unmarshal(r.Value, &env); err != nil {
				t.Fatal(err)
			}
			if string(r.Key) != "o" || r.Topic != "payment.events" {
				t.Errorf("%s left on %s with key %q", env.GetType(), r.Topic, r.Key)
			}
			types = append(types, env.GetType())
		}
		if want := []string{"platform.payment.v1.PaymentSettled", "platform.payment.v1.PaymentRefunded"}; !slices.Equal(types, want) {
			t.Errorf("events left as %v, want %v", types, want)
		}
	})
}
