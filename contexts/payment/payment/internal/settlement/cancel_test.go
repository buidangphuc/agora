package settlement_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func (f fixture) status(t *testing.T, txID string) store.PaymentTransaction {
	t.Helper()
	tx, err := f.payments.GetTransaction(context.Background(), txID)
	if err != nil {
		t.Fatal(err)
	}
	return tx
}

func (f fixture) orderOf(t *testing.T, txID string) string {
	t.Helper()
	return f.status(t, txID).OrderID
}

// wantLedger asserts the seller's settlement credit for one payment and its refund
// deductions, by refund key.
func (f fixture) wantLedger(t *testing.T, seller, txID string, credit int64, deductions map[string]int64) {
	t.Helper()
	got := f.entries(t, seller)
	var n int
	for _, e := range got[store.LedgerTypeOrderSettlement] {
		if e.ReferenceID == f.orderOf(t, txID) {
			n++
			if e.Amount != credit {
				t.Fatalf("credit amount %d, want %d", e.Amount, credit)
			}
		}
	}
	if (credit != 0 && n != 1) || (credit == 0 && n != 0) {
		t.Fatalf("credits for %s: %d (want amount %d): %+v", txID, n, credit, got)
	}
	d := got[store.LedgerTypeRefundDeduction]
	if len(d) != len(deductions) {
		t.Fatalf("deductions %+v, want %v", d, deductions)
	}
	for key, want := range deductions {
		var m int
		for _, e := range d {
			if e.ReferenceID == key {
				m++
				if e.Amount != want {
					t.Fatalf("deduction %s amount %d, want %d", e.ReferenceID, e.Amount, want)
				}
			}
		}
		if m != 1 {
			t.Fatalf("deductions matching %s: %d, want 1: %+v", key, m, d)
		}
	}
}

func TestCancel_AfterCreditRefundsAndDeductsFullAmount(t *testing.T) {
	eachBackend(t, func(t *testing.T, f fixture) {
		tx := f.paid(t, "o1", 500000)
		dlq := feed(t, f, paidRecord(t, "o1", 500000, "s1"), cancelledRecord(t, "o1", orderv1.OrderStatus_ORDER_STATUS_PAID, 500000))
		if got := f.status(t, tx.ID); got.Status != store.PaymentStatusRefunded || got.RefundedAmount != 500000 {
			t.Fatalf("payment: %+v", got)
		}
		f.wantLedger(t, "s1", tx.ID, 500000, map[string]int64{"cancel:o1": -500000})
		if bal, _ := f.ledger.Balance(context.Background(), "s1"); bal != 0 || len(dlq.parked()) != 0 {
			t.Fatalf("balance %d dlq %v", bal, dlq.parked())
		}
	})
}

func TestCancel_BeforeCreditEndsWithOneCreditOneDeduction(t *testing.T) {
	eachBackend(t, func(t *testing.T, f fixture) {
		tx := f.paid(t, "o1", 500000)
		feed(t, f, cancelledRecord(t, "o1", orderv1.OrderStatus_ORDER_STATUS_PAID, 500000), paidRecord(t, "o1", 500000, "s1"))
		if f.status(t, tx.ID).Status != store.PaymentStatusRefunded {
			t.Fatal("payment not refunded")
		}
		f.wantLedger(t, "s1", tx.ID, 500000, map[string]int64{"cancel:o1": -500000})
	})
}

func TestCancel_RedeliveredIsNoop(t *testing.T) {
	eachBackend(t, func(t *testing.T, f fixture) {
		tx := f.paid(t, "o1", 500000)
		c := cancelledRecord(t, "o1", orderv1.OrderStatus_ORDER_STATUS_PAID, 500000)
		dlq := feed(t, f, paidRecord(t, "o1", 500000, "s1"), c, c, paidRecord(t, "o1", 500000, "s1"), c)
		f.wantLedger(t, "s1", tx.ID, 500000, map[string]int64{"cancel:o1": -500000})
		if len(dlq.parked()) != 0 {
			t.Fatalf("dlq %v", dlq.parked())
		}
	})
}

func TestCancel_AfterSellerPartialRefundRefundsTheRemainder(t *testing.T) {
	eachBackend(t, func(t *testing.T, f fixture) {
		tx := f.paid(t, "o1", 500000)
		feed(t, f, paidRecord(t, "o1", 500000, "s1"))
		if _, err := storetest.Decided(context.Background(), f.svc, tx.ID, "R1", 200000); err != nil {
			t.Fatal(err)
		}
		feed(t, f, cancelledRecord(t, "o1", orderv1.OrderStatus_ORDER_STATUS_PAID, 300000))
		if got := f.status(t, tx.ID); got.Status != store.PaymentStatusRefunded || got.RefundedAmount != 500000 {
			t.Fatalf("payment: %+v", got)
		}
		f.wantLedger(t, "s1", tx.ID, 500000, map[string]int64{"rpc:R1": -200000, "cancel:o1": -300000})
	})
}

func TestCancel_AfterSellerFullRefundDeductsNothingMore(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		f := r.fixture
		tx := f.paid(t, "o1", 500000)
		feed(t, f, paidRecord(t, "o1", 500000, "s1"))
		if _, err := storetest.Decided(context.Background(), f.svc, tx.ID, "R1", 500000); err != nil {
			t.Fatal(err)
		}
		dlq := feed(t, f, cancelledRecord(t, "o1", orderv1.OrderStatus_ORDER_STATUS_PAID, 0))
		if got := f.status(t, tx.ID); got.Status != store.PaymentStatusRefunded || got.RefundedAmount != 500000 {
			t.Fatalf("payment: %+v", got)
		}
		f.wantLedger(t, "s1", tx.ID, 500000, map[string]int64{"rpc:R1": -500000})
		if len(dlq.parked()) != 0 {
			t.Fatalf("dlq %v", dlq.parked())
		}
		if got := r.last("cancel:o1"); got.state != booking || got.transfer != nothingToSend {
			t.Fatalf("answer %+v", got)
		}
	})
}

func TestCancel_WithoutSettledTransactionIsRefused(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		f := r.fixture
		dlq := feed(t, f, cancelledRecord(t, "o-unknown", orderv1.OrderStatus_ORDER_STATUS_PAID, 1))
		wantNoDLQ(t, dlq)
		if got := f.entries(t, "s1"); len(got) != 0 {
			t.Fatalf("entries %+v", got)
		}
		if got := r.last("cancel:o-unknown"); got.state != refusing || got.code != paymentv1.UndoRefusal_UNDO_REFUSAL_NO_SETTLED_PAYMENT {
			t.Fatalf("answer %+v", got)
		}
	})
}
