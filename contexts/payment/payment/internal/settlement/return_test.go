package settlement_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestReturnUndo_RefundsOnceAndRedeliveryIsNoop(t *testing.T) {
	eachBackend(t, func(t *testing.T, f fixture) {
		tx := f.paid(t, "o1", 500000)
		rr := returnRecord(t, "o1", "ret-1", 200000)
		dlq := feed(t, f, paidRecord(t, "o1", 500000, "s1"), rr, rr, paidRecord(t, "o1", 500000, "s1"), rr)
		got := f.status(t, tx.ID)
		if got.Status != store.PaymentStatusPartiallyRefunded || got.RefundedAmount != 200000 {
			t.Fatalf("payment: %+v", got)
		}
		f.wantLedger(t, "s1", tx.ID, 500000, map[string]int64{"return:ret-1": -200000})
		if len(dlq.parked()) != 0 {
			t.Fatalf("dlq %v", dlq.parked())
		}
	})
}

func TestReturnUndo_BeforeCreditEndsWithOneDeduction(t *testing.T) {
	eachBackend(t, func(t *testing.T, f fixture) {
		tx := f.paid(t, "o1", 500000)
		feed(t, f, returnRecord(t, "o1", "ret-1", 200000), paidRecord(t, "o1", 500000, "s1"))
		f.wantLedger(t, "s1", tx.ID, 500000, map[string]int64{"return:ret-1": -200000})
	})
}

func TestReturnUndo_TwoReturnsRefundCumulatively(t *testing.T) {
	eachBackend(t, func(t *testing.T, f fixture) {
		tx := f.paid(t, "o1", 500000)
		feed(t, f, paidRecord(t, "o1", 500000, "s1"), returnRecord(t, "o1", "ret-1", 200000), returnRecord(t, "o1", "ret-2", 300000))
		if got := f.status(t, tx.ID); got.Status != store.PaymentStatusRefunded || got.RefundedAmount != 500000 {
			t.Fatalf("payment: %+v", got)
		}
		f.wantLedger(t, "s1", tx.ID, 500000, map[string]int64{"return:ret-1": -200000, "return:ret-2": -300000})
	})
}

func TestReturnUndo_ClampsAfterADirectRefund(t *testing.T) {
	eachBackend(t, func(t *testing.T, f fixture) {
		tx := f.paid(t, "o1", 500000)
		feed(t, f, paidRecord(t, "o1", 500000, "s1"))
		if _, err := storetest.Decided(context.Background(), f.svc, tx.ID, "D", 400000); err != nil {
			t.Fatal(err)
		}
		dlq := feed(t, f, returnRecord(t, "o1", "ret-1", 300000))
		if got := f.status(t, tx.ID); got.Status != store.PaymentStatusPartiallyRefunded || got.RefundedAmount != 400000 {
			t.Fatalf("payment: %+v", got)
		}
		f.wantLedger(t, "s1", tx.ID, 500000, map[string]int64{"rpc:D": -400000})
		wantNoDLQ(t, dlq)
	})
}

// A return refund and a cancel refund the payment once in total.
func TestReturnUndo_ThenTheRestRefundsTheRemainder(t *testing.T) {
	eachBackend(t, func(t *testing.T, f fixture) {
		tx := f.paid(t, "o1", 500000)
		feed(t, f, paidRecord(t, "o1", 500000, "s1"), returnRecord(t, "o1", "ret-1", 200000),
			cancelledRecord(t, "o1", orderv1.OrderStatus_ORDER_STATUS_PAID, 300000))
		if got := f.status(t, tx.ID); got.Status != store.PaymentStatusRefunded || got.RefundedAmount != 500000 {
			t.Fatalf("payment: %+v", got)
		}
		f.wantLedger(t, "s1", tx.ID, 500000, map[string]int64{"return:ret-1": -200000, "cancel:o1": -300000})
	})
}

func TestReturnUndo_UnapplicableFactsAreDeadLettered(t *testing.T) {
	eachBackend(t, func(t *testing.T, f fixture) {
		f.paid(t, "o-ok", 100)
		badPayload := rec{Key: "bad-payload", Value: mustMarshal(t, &eventsv1.EventEnvelope{EventId: "e", Type: settlement.UndoDecidedEventType, Payload: []byte{0xff, 0xff}})}
		noReturn := returnRecord(t, "o-ok", "", 10)
		noReturn.Key = "no-return"
		noOrder := returnRecord(t, "", "ret-x", 10)
		noOrder.Key = "no-order"
		zero := returnRecord(t, "o-ok", "ret-zero", 0)
		zero.Key = "zero"
		negative := returnRecord(t, "o-ok", "ret-neg", -5)
		negative.Key = "negative"
		noPayment := returnRecord(t, "o-no-payment", "ret-np", 100)
		noPayment.Key = "no-payment"
		dlq := feed(t, f, badPayload, noReturn, noOrder, zero, negative, noPayment, paidRecord(t, "o-ok", 100, "s1"))
		want := []string{"bad-payload", "no-order"}
		got := dlq.parked()
		if len(got) != len(want) {
			t.Fatalf("dlq %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("dlq %v, want %v", got, want)
			}
		}
		if c := f.entries(t, "s1")[store.LedgerTypeOrderSettlement]; len(c) != 1 {
			t.Fatalf("the later paid order must be credited once: %+v", c)
		}
		if d := f.entries(t, "s1")[store.LedgerTypeRefundDeduction]; len(d) != 0 {
			t.Fatalf("a parked fact wrote a deduction: %+v", d)
		}
	})
}
