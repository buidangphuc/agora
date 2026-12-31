package payment_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
)

type refundFixture struct {
	svc      *payment.Service
	payments *fake.InMemoryPaymentRepository
	ledger   *fake.InMemoryLedgerRepository
}

// newRefundFixture wires a service whose order "o1" has a credited PAID payment of 500000.
func newRefundFixture(ctx context.Context, t *testing.T) (refundFixture, store.PaymentTransaction) {
	t.Helper()
	p := fake.NewInMemoryPaymentRepository()
	l := fake.NewInMemoryLedgerRepository()
	f := refundFixture{
		payments: p, ledger: l,
		svc: newSvc(p, fake.NewInMemoryWalletRepository(l), nil, slog.New(slog.DiscardHandler),
			withLedger(l), withSettlement(fake.NewInMemorySettlementLedger(p, l))),
	}
	tx, err := p.CreateTransaction(ctx, store.PaymentTransaction{ID: "tx1", OrderID: "o1", BuyerID: "b", Amount: 500000, Status: store.PaymentStatusPaid})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.CreditSettlement(ctx, "o1", "s1", 500000); err != nil {
		t.Fatal(err)
	}
	return f, tx
}

func (f refundFixture) payment(ctx context.Context, t *testing.T) store.PaymentTransaction {
	t.Helper()
	tx, err := f.svc.GetPayment(ctx, "", "o1")
	if err != nil {
		t.Fatal(err)
	}
	return tx
}

func (f refundFixture) deductions(ctx context.Context, t *testing.T) map[string]int64 {
	t.Helper()
	entries, _, err := f.ledger.ListEntries(ctx, "s1", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int64{}
	for _, e := range entries {
		if e.Type == store.LedgerTypeRefundDeduction {
			out[e.ReferenceID] += e.Amount
		}
	}
	return out
}

func TestValidRefundID(t *testing.T) {
	for id, want := range map[string]bool{
		"":                      false,
		"R1":                    true,
		"a.b_c:d-e":             true,
		strings.Repeat("x", 64): true,
		strings.Repeat("x", 65): false,
		"has space":             false,
		"slash/no":              false,
		"emojié":                false,
	} {
		if got := payment.ValidRefundID(id); got != want {
			t.Errorf("ValidRefundID(%q) = %v, want %v", id, got, want)
		}
	}
}

func TestRefundCancelledOrder_RemainderMode(t *testing.T) {
	ctx := context.Background()
	t.Run("after a partial refund refunds the remainder", func(t *testing.T) {
		f, tx := newRefundFixture(ctx, t)
		if _, err := storetest.Decided(ctx, f.svc, tx.ID, "R1", 200000); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.RefundCancelledOrder(ctx, "o1"); err != nil {
			t.Fatal(err)
		}
		p := f.payment(ctx, t)
		if p.Status != store.PaymentStatusRefunded || p.RefundedAmount != 500000 || len(p.Refunds) != 2 {
			t.Fatalf("payment: %+v", p)
		}
		if c := p.Refunds[1]; c.ID != "cancel:o1" || c.Source != store.RefundSourceOrderCancel || c.SourceID != "o1" || c.Amount != 300000 || c.Reason != "order_cancelled" {
			t.Fatalf("cancel refund: %+v", c)
		}
		// Redelivered: a no-op.
		if err := f.svc.RefundCancelledOrder(ctx, "o1"); err != nil {
			t.Fatal(err)
		}
		if d := f.deductions(ctx, t); len(d) != 2 || d["rpc:R1"] != -200000 || d["cancel:o1"] != -300000 {
			t.Fatalf("deductions %v", d)
		}
	})
	t.Run("after a full refund is a no-op", func(t *testing.T) {
		f, tx := newRefundFixture(ctx, t)
		if _, err := storetest.Decided(ctx, f.svc, tx.ID, "R1", 500000); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.RefundCancelledOrder(ctx, "o1"); err != nil {
			t.Fatal(err)
		}
		if p := f.payment(ctx, t); p.Status != store.PaymentStatusRefunded || len(p.Refunds) != 1 {
			t.Fatalf("payment: %+v", p)
		}
		if d := f.deductions(ctx, t); len(d) != 1 || d["rpc:R1"] != -500000 {
			t.Fatalf("deductions %v", d)
		}
	})
	t.Run("without a settled payment", func(t *testing.T) {
		f, _ := newRefundFixture(ctx, t)
		if err := f.svc.RefundCancelledOrder(ctx, "o-none"); !errors.Is(err, payment.ErrNotSettled) {
			t.Fatalf("want ErrNotSettled, got %v", err)
		}
	})
}

func TestReturnUndo_ClampMode(t *testing.T) {
	ctx := context.Background()
	t.Run("refunds once", func(t *testing.T) {
		f, _ := newRefundFixture(ctx, t)
		for i := 0; i < 2; i++ {
			if err := storetest.Returned(ctx, f.svc, "o1", "ret-1", 200000); err != nil {
				t.Fatal(err)
			}
		}
		p := f.payment(ctx, t)
		if p.Status != store.PaymentStatusPartiallyRefunded || p.RefundedAmount != 200000 || len(p.Refunds) != 1 {
			t.Fatalf("payment: %+v", p)
		}
		if r := p.Refunds[0]; r.ID != "return:ret-1" || r.Source != store.RefundSourceReturn || r.SourceID != "ret-1" || r.Reason != "return_refunded" {
			t.Fatalf("return refund: %+v", r)
		}
		if d := f.deductions(ctx, t); len(d) != 1 || d["return:ret-1"] != -200000 {
			t.Fatalf("deductions %v", d)
		}
	})
	t.Run("clamps to what a direct refund left", func(t *testing.T) {
		f, tx := newRefundFixture(ctx, t)
		if _, err := storetest.Decided(ctx, f.svc, tx.ID, "D", 400000); err != nil {
			t.Fatal(err)
		}
		if err := storetest.Returned(ctx, f.svc, "o1", "ret-1", 300000); err != nil {
			t.Fatal(err)
		}
		p := f.payment(ctx, t)
		if p.Status != store.PaymentStatusRefunded || p.RefundedAmount != 500000 {
			t.Fatalf("payment: %+v", p)
		}
		if r := p.Refunds[1]; r.RequestedAmount != 300000 || r.Amount != 100000 {
			t.Fatalf("return refund: %+v", r)
		}
	})
	t.Run("after a full refund records an applied 0", func(t *testing.T) {
		f, tx := newRefundFixture(ctx, t)
		if _, err := storetest.Decided(ctx, f.svc, tx.ID, "D", 500000); err != nil {
			t.Fatal(err)
		}
		if err := storetest.Returned(ctx, f.svc, "o1", "ret-1", 200000); err != nil {
			t.Fatalf("an applied 0 is not an error: %v", err)
		}
		p := f.payment(ctx, t)
		if p.Status != store.PaymentStatusRefunded || p.RefundedAmount != 500000 || len(p.Refunds) != 2 {
			t.Fatalf("payment: %+v", p)
		}
		if r := p.Refunds[1]; r.RequestedAmount != 200000 || r.Amount != 0 {
			t.Fatalf("return refund: %+v", r)
		}
		if d := f.deductions(ctx, t); len(d) != 1 {
			t.Fatalf("an applied 0 must not deduct: %v", d)
		}
	})
	t.Run("invalid or unsettled", func(t *testing.T) {
		f, _ := newRefundFixture(ctx, t)
		if err := storetest.Returned(ctx, f.svc, "o-none", "ret", 1); !errors.Is(err, payment.ErrNotSettled) {
			t.Fatalf("no payment: want ErrNotSettled, got %v", err)
		}
		if err := storetest.Returned(ctx, f.svc, "o1", "ret", 0); !errors.Is(err, payment.ErrInvalidAmount) {
			t.Fatalf("zero amount: want ErrInvalidAmount, got %v", err)
		}
		if err := storetest.Returned(ctx, f.svc, "o1", "", 1); err == nil {
			t.Fatal("missing return id accepted")
		}
	})
}
