package consumer_test

import (
	"testing"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/consumer"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const (
	paymentTopic = "payment.events"
	paymentDLQ   = "payment.events.promotion.dlq"
	typeRefunded = "platform.payment.v1.PaymentRefunded"
)

func refunded(order, key string, money, xu int64) *paymentv1.PaymentRefunded {
	return &paymentv1.PaymentRefunded{
		PaymentId: "p-" + order, OrderId: order, RefundKey: key, RequestedAmount: money + xu, Amount: money, XuAmount: xu, RefundedAt: timestamppb.New(t0),
	}
}

func refundRecord(t *testing.T, eventID string, ev *paymentv1.PaymentRefunded) consume.Record {
	t.Helper()
	return consume.Record{Topic: paymentTopic, Key: []byte(ev.GetOrderId()), Value: envelope(t, eventID, typeRefunded, ev)}
}

func (e *env) orderWithXu(t *testing.T, user, order string, amount int64) {
	t.Helper()
	repo := store.NewPostgresXuRepository(e.pool).WithTombstoneSecret(tombstoneSecret)
	ev := reward("rw-"+order, user)
	ev.AmountXu = amount
	if err := e.referral(t.Context(), rewardRecord(t, "ev-"+order, ev)); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Hold(t.Context(), "c-"+order, user, []store.XuShare{{OrderID: order, Amount: amount}}, t0); err != nil {
		t.Fatal(err)
	}
	if err := repo.Bind(t.Context(), "c-"+order, t0); err != nil {
		t.Fatal(err)
	}
}

func (e *env) xuOf(t *testing.T, user string) int64 {
	t.Helper()
	got, err := store.NewPostgresXuRepository(e.pool).Get(t.Context(), user, t0)
	if err != nil {
		t.Fatal(err)
	}
	return got.Balance
}

func TestARefundReturnsItsXuOnce(t *testing.T) {
	e := newEnv(t)
	e.orderWithXu(t, "buyer", "o1", 40000)
	h := consumer.NewPaymentHandler(e.pool, e.cfg)
	first, second := refunded("o1", "return:a", 30000, 20000), refunded("o1", "return:b", 30000, 20000)
	for i, ev := range []*paymentv1.PaymentRefunded{first, first, second, second, refunded("o2", "rpc:money", 5000, 0)} {
		if err := h(t.Context(), refundRecord(t, "ev-refund", ev)); err != nil {
			t.Fatalf("delivery %d: %v", i, err)
		}
	}
	if got := e.xuOf(t, "buyer"); got != 40000 {
		t.Errorf("the buyer has %d xu, want 40000", got)
	}
	if n := count(t, e.pool, `SELECT count(*) FROM xu_entries WHERE kind = 'RETURN'`); n != 2 {
		t.Errorf("%d return entries, want 2", n)
	}
	other := consume.Record{Topic: paymentTopic, Value: envelope(t, "ev-settled", "platform.payment.v1.PaymentSettled", &paymentv1.PaymentSettled{OrderId: "o1"})}
	if err := h(t.Context(), other); err != nil {
		t.Errorf("another event of the topic: %v", err)
	}
}

func TestARefundOfAnErasedBuyerBooksNothing(t *testing.T) {
	e, erase := newErasureEnv(t)
	e.orderWithXu(t, "gone", "o1", 40000)
	mustErase(t, erase, "er-1", "gone")
	h := consumer.NewPaymentHandler(e.pool, e.cfg)
	for range 2 {
		if err := h(t.Context(), refundRecord(t, "ev-1", refunded("o1", "cancel:o1", 0, 40000))); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(t, e.pool, `SELECT (SELECT count(*) FROM xu_entries) + (SELECT count(*) FROM xu_accounts)`); n != 0 {
		t.Errorf("%d xu rows after the refund, want 0", n)
	}
}

func TestAnUnusableXuRefundIsParked(t *testing.T) {
	brokers := testkit.Redpanda(t)
	e := newEnv(t)
	e.orderWithXu(t, "buyer", "o1", 40000)
	h := consumer.NewPaymentHandler(e.pool, e.cfg)
	bad := map[string]*paymentv1.PaymentRefunded{
		"no order":      refunded("", "return:a", 0, 1),
		"no refund key": refunded("o1", "", 0, 1),
		"no hold":       refunded("nobody", "return:a", 0, 1),
		"below zero":    refunded("o1", "return:a", 0, -1),
	}
	for name, ev := range bad {
		if err := h(t.Context(), refundRecord(t, "ev-"+name, ev)); !isPermanent(err) {
			t.Errorf("%s: %v, want a permanent refusal", name, err)
		}
	}
	runConsumer(t, brokers, "promotion.payment.test", paymentTopic, paymentDLQ, h)
	testkit.Produce(t, brokers, paymentTopic, "nobody", refundRecord(t, "bad", bad["no hold"]).Value)
	testkit.Produce(t, brokers, paymentTopic, "o1", refundRecord(t, "good", refunded("o1", "return:b", 0, 40000)).Value)
	testkit.ReadAll(t, brokers, paymentDLQ, 1, dlqWait)
	testkit.Eventually(t, dlqWait, func() bool { return e.xuOf(t, "buyer") == 40000 })
}
