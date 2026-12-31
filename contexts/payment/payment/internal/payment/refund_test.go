package payment_test

import (
	"context"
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
	p.LinkReceipt(tx.ID, "mock", "txn-1", 500000)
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
		if err := storetest.Cancelled(ctx, f.svc, "o1"); err != nil {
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
		if err := storetest.Cancelled(ctx, f.svc, "o1"); err != nil {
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
		if err := storetest.Cancelled(ctx, f.svc, "o1"); err != nil {
			t.Fatal(err)
		}
		p := f.payment(ctx, t)
		if p.Status != store.PaymentStatusRefunded || len(p.Refunds) != 2 || p.Refunds[1].Amount != 0 {
			t.Fatalf("payment: %+v", p)
		}
		if d := f.deductions(ctx, t); len(d) != 1 || d["rpc:R1"] != -500000 {
			t.Fatalf("deductions %v", d)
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
	for name, direct := range map[string]int64{"above what a direct refund left is refused": 400000, "after a full refund is refused": 500000} {
		t.Run(name, func(t *testing.T) {
			f, tx := newRefundFixture(ctx, t)
			if _, err := storetest.Decided(ctx, f.svc, tx.ID, "D", direct); err != nil {
				t.Fatal(err)
			}
			if err := storetest.Returned(ctx, f.svc, "o1", "ret-1", 300000); err != nil {
				t.Fatalf("a refusal is not an error: %v", err)
			}
			p := f.payment(ctx, t)
			if p.RefundedAmount != direct || len(p.Refunds) != 1 {
				t.Fatalf("payment: %+v", p)
			}
			if d := f.deductions(ctx, t); len(d) != 1 {
				t.Fatalf("a refused undo must not deduct: %v", d)
			}
		})
	}
}
