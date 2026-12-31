package store_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func credited(t *testing.T, s stores, order string, amount int64) store.PaymentTransaction {
	t.Helper()
	tx := paidTx(t, s, order, amount)
	if _, err := s.settle.CreditSettlement(context.Background(), order, "seller", store.Commissionable{}); err != nil {
		t.Fatalf("credit: %v", err)
	}
	return tx
}

// deductions returns the seller's REFUND_DEDUCTION amounts by reference.
func deductions(t *testing.T, s stores) map[string]int64 {
	t.Helper()
	got, _ := ledgerOf(t, s, "seller")
	out := map[string]int64{}
	for _, e := range got[store.LedgerTypeRefundDeduction] {
		if _, dup := out[e.ReferenceID]; dup {
			t.Fatalf("two deductions reference %s", e.ReferenceID)
		}
		out[e.ReferenceID] = e.Amount
	}
	return out
}

func wantDeductions(t *testing.T, s stores, want map[string]int64) {
	t.Helper()
	got := deductions(t, s)
	if len(got) != len(want) {
		t.Fatalf("deductions %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("deductions %v, want %v", got, want)
		}
	}
}

func TestApplyRefund_TwoPartialRefunds(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		tx := credited(t, s, "o-2p", 500000)
		res, err := rpcRefund(ctx, s, tx.ID, "r1", 200000)
		if err != nil || res.Answer.SellerNet != -200000 {
			t.Fatalf("first: %+v %v", res, err)
		}
		wantRefunds(t, s, tx.ID, 200000, store.PaymentStatusPartiallyRefunded, 1)
		if _, err := rpcRefund(ctx, s, tx.ID, "r2", 300000); err != nil {
			t.Fatalf("second: %v", err)
		}
		refunds := wantRefunds(t, s, tx.ID, 500000, store.PaymentStatusRefunded, 2)
		if refunds[0].ID != "rpc:r1" || refunds[1].ID != "rpc:r2" || refunds[0].SourceID != "r1" ||
			refunds[0].Source != store.RefundSourceSellerOrAdmin || refunds[1].RequestedAmount != 300000 || refunds[1].Amount != 300000 {
			t.Fatalf("refunds not oldest first / wrong fields: %+v", refunds)
		}
		wantDeductions(t, s, map[string]int64{"rpc:r1": -200000, "rpc:r2": -300000})
		if res, err := rpcRefund(ctx, s, tx.ID, "r3", 1); err == nil || res.Answer.Code != paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_PAYMENT {
			t.Fatalf("refund of a REFUNDED payment: want a refusal, got %+v %v", res, err)
		}
	})
}

func TestApplyRefund_ReplayAndConflict(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		tx := credited(t, s, "o-replay", 500000)
		other := credited(t, s, "o-replay-other", 500000)
		if _, err := rpcRefund(ctx, s, tx.ID, "R", 200000); err != nil {
			t.Fatal(err)
		}
		res, err := rpcRefund(ctx, s, tx.ID, "R", 200000)
		if err != nil || res.Answer.Version != 1 || res.Transaction.RefundedAmount != 200000 {
			t.Fatalf("replay must be a no-op returning the current state: %+v %v", res, err)
		}
		if _, err := s.settle.BookUndo(ctx, storetest.Undo(tx, "R", 100000, "seller", 0)); !errors.Is(err, store.ErrUndoDiffers) {
			t.Fatalf("same id, other amount: want ErrUndoDiffers, got %v", err)
		}
		if _, err := s.settle.BookUndo(ctx, storetest.Undo(other, "R", 200000, "seller", 0)); !errors.Is(err, store.ErrUndoDiffers) {
			t.Fatalf("same id, other order: want ErrUndoDiffers, got %v", err)
		}
		wantRefunds(t, s, tx.ID, 200000, store.PaymentStatusPartiallyRefunded, 1)
		wantRefunds(t, s, other.ID, 0, store.PaymentStatusPaid, 0)
		wantDeductions(t, s, map[string]int64{"rpc:R": -200000})
	})
}

// Eight concurrent refunds of 125000 on 500000, each with its own key: exactly four win.
// Two concurrent refunds of 150000 with 200000 left: one wins.
func TestApplyRefund_ConcurrentNearTheCap(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		tx := credited(t, s, "o-cap", 500000)
		if _, err := rpcRefund(ctx, s, tx.ID, "first", 300000); err != nil {
			t.Fatal(err)
		}
		var ok, refused atomic.Int32
		var wg sync.WaitGroup
		for _, k := range []string{"a", "b"} {
			wg.Add(1)
			go func(k string) {
				defer wg.Done()
				res, err := rpcRefund(ctx, s, tx.ID, k, 150000)
				switch {
				case err == nil:
					ok.Add(1)
				case res.Answer.Code == paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_PAYMENT:
					refused.Add(1)
				default:
					t.Errorf("unexpected error: %v", err)
				}
			}(k)
		}
		wg.Wait()
		if ok.Load() != 1 || refused.Load() != 1 {
			t.Fatalf("ok=%d refused=%d, want 1/1", ok.Load(), refused.Load())
		}
		wantRefunds(t, s, tx.ID, 450000, store.PaymentStatusPartiallyRefunded, 2)
		if d := deductions(t, s); len(d) != 2 || d["rpc:first"] != -300000 {
			t.Fatalf("deductions %v", d)
		}
	})
}

func TestApplyRefund_AfterThePayoutTakesTheBalanceNegative(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		tx := releasedCredit(t, s, "seller", "o-paidout", 500000)
		if err := payout(s, "seller", 500000); err != nil {
			t.Fatalf("payout: %v", err)
		}
		res, err := rpcRefund(context.Background(), s, tx.ID, "r1", 200000)
		if err != nil || res.Answer.SellerNet != -200000 {
			t.Fatalf("refund: %+v %v", res, err)
		}
		got, bal := ledgerOf(t, s, "seller")
		wantOne(t, got[store.LedgerTypeRefundDeduction], -200000, "rpc:r1")
		if bal != -200000 {
			t.Fatalf("balance %d, want -200000", bal)
		}
	})
}

func TestApplyRefund_RemainderMode(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		// After a partial refund: the remainder.
		tx := credited(t, s, "o-rem", 500000)
		if _, err := rpcRefund(ctx, s, tx.ID, "part", 200000); err != nil {
			t.Fatal(err)
		}
		res, err := rpcRefund(ctx, s, tx.ID, "cancel:o-rem", 300000)
		if err != nil || res.Answer.SellerNet != -300000 {
			t.Fatalf("cancel remainder: %+v %v", res, err)
		}
		refunds := wantRefunds(t, s, tx.ID, 500000, store.PaymentStatusRefunded, 2)
		if r := refunds[1]; r.Amount != 300000 || r.RequestedAmount != 300000 || r.Source != store.RefundSourceOrderCancel {
			t.Fatalf("cancel refund %+v", r)
		}
		if res, err := rpcRefund(ctx, s, tx.ID, "cancel:o-rem", 300000); err != nil || res.Answer.Version != 1 {
			t.Fatalf("redelivered cancel: %+v %v", res, err)
		}
		wantDeductions(t, s, map[string]int64{"rpc:part": -200000, "cancel:o-rem": -300000})

		// On a REFUNDED payment: a cancel of value 0 takes nothing.
		full := credited(t, s, "o-rem-full", 500000)
		if _, err := rpcRefund(ctx, s, full.ID, "all", 500000); err != nil {
			t.Fatal(err)
		}
		if res, err := rpcRefund(ctx, s, full.ID, "cancel:o-rem-full", 0); err != nil || res.Answer.SellerNet != 0 || res.Transaction.Status != store.PaymentStatusRefunded {
			t.Fatalf("cancel of a REFUNDED payment: %+v %v", res, err)
		}
		wantRefunds(t, s, full.ID, 500000, store.PaymentStatusRefunded, 2)
	})
}

// Two refunds before the credit, then the credit: one credit and two deductions.
func TestApplyRefund_TwoRefundsBeforeTheCredit(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		tx := paidTx(t, s, "o-before", 500000)
		for k, a := range map[string]int64{"r1": 100000, "r2": 150000} {
			if res, err := rpcRefund(ctx, s, tx.ID, k, a); err != nil || res.Answer.SellerNet != 0 {
				t.Fatalf("refund %s before credit: %+v %v", k, res, err)
			}
		}
		if got, _ := ledgerOf(t, s, "seller"); len(got) != 0 {
			t.Fatalf("refund before credit wrote %+v", got)
		}
		res, err := s.settle.CreditSettlement(ctx, "o-before", "seller", store.Commissionable{})
		if err != nil || !res.Credited || !res.Deducted || res.Transaction.Status != store.PaymentStatusPartiallyRefunded {
			t.Fatalf("credit: %+v %v", res, err)
		}
		if res, err := s.settle.CreditSettlement(ctx, "o-before", "seller", store.Commissionable{}); err != nil || res.Credited || res.Deducted {
			t.Fatalf("redelivered credit: %+v %v", res, err)
		}
		got, bal := ledgerOf(t, s, "seller")
		wantOne(t, got[store.LedgerTypeOrderSettlement], 500000, tx.OrderID)
		wantDeductions(t, s, map[string]int64{"rpc:r1": -100000, "rpc:r2": -150000})
		if bal != 250000 {
			t.Fatalf("balance %d, want 250000", bal)
		}
		wantRefunds(t, s, tx.ID, 250000, store.PaymentStatusPartiallyRefunded, 2)
	})
}

// An applied-0 refund is never deducted by the credit path.
func TestCreditSettlement_SkipsAppliedZeroRefunds(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		tx := paidTx(t, s, "o-zero", 500000)
		if _, err := rpcRefund(ctx, s, tx.ID, "all", 500000); err != nil {
			t.Fatal(err)
		}
		if res, err := rpcRefund(ctx, s, tx.ID, "return:ret", 100000); err == nil || res.Answer.Code != paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_PAYMENT {
			t.Fatalf("return: %+v %v", res, err)
		}
		if _, err := s.settle.CreditSettlement(ctx, "o-zero", "seller", store.Commissionable{}); err != nil {
			t.Fatal(err)
		}
		wantDeductions(t, s, map[string]int64{"rpc:all": -500000})
	})
}

// seller-payout-holdback: two partial refunds of a held sale both reduce its held amount.
func TestHold_TwoPartialRefundsOfAHeldSale(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		releasedCredit(t, s, "s", "o-old", 300000)
		fresh := creditOf(t, s, "s", "o-new", 500000)
		var wg sync.WaitGroup
		for k, a := range map[string]int64{"h1": 200000, "h2": 100000} {
			wg.Add(1)
			go func(k string, a int64) {
				defer wg.Done()
				if _, err := rpcRefund(ctx, s, fresh.ID, k, a); err != nil {
					t.Errorf("refund %s: %v", k, err)
				}
			}(k, a)
		}
		wg.Wait()
		// balance 500000, held 200000 (500000-300000): 300000 withdrawable, then nothing.
		if err := payout(s, "s", 300000); err != nil {
			t.Fatalf("payout 300000: %v", err)
		}
		if err := payout(s, "s", 1); !errors.Is(err, store.ErrFundsOnHold) {
			t.Fatalf("payout 1: want ErrFundsOnHold, got %v", err)
		}
	})
}

func TestApplyRefund_OnACancelledPaymentIsRefused(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		tx, err := s.payments.CreateTransaction(ctx, store.PaymentTransaction{OrderID: "o-void", BuyerID: "b", Amount: 500000, Status: store.PaymentStatusPending})
		if err != nil {
			t.Fatal(err)
		}
		cancel(t, s.payments.(unpaidCanceller), "o-void")
		res, err := rpcRefund(ctx, s, tx.ID, "late", 500000)
		if err == nil || res.Answer.Code != paymentv1.UndoRefusal_UNDO_REFUSAL_NO_SETTLED_PAYMENT {
			t.Fatalf("refund of a cancelled payment: %+v %v", res, err)
		}
		wantRefunds(t, s, tx.ID, 0, store.PaymentStatusCancelled, 0)
		if got, bal := ledgerOf(t, s, "seller"); len(got) != 0 || bal != 0 {
			t.Fatalf("ledger %+v (%d), want empty", got, bal)
		}
	})
}
