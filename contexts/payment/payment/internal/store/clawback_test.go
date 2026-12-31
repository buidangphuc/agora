package store_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func voucherSale(t *testing.T, s stores, order string) store.PaymentTransaction {
	t.Helper()
	tx, _ := settle(t, s, order, "seller", 320000, withBreakdown(0, 10000, 0))
	return tx
}

func clawbackSum(t *testing.T, s stores) int64 {
	t.Helper()
	got, _ := ledgerOf(t, s, "seller")
	return -sumOf(got[store.LedgerTypePlatformVoucherClawback])
}

func TestClawback_CumulativeNeverExceedsShareAndEndsExact(t *testing.T) {
	for _, c := range []struct{ share, refunded, paid, want int64 }{
		{10000, 0, 320000, 0},
		{10000, 1000, 320000, 31},
		{10000, 2000, 320000, 62},
		{10000, 128000, 320000, 4000},
		{10000, 320000, 320000, 10000},
		{10000, 320001, 320000, 10000},
		{0, 100, 320000, 0},
		{10000, 100, 0, 10000},
	} {
		if got := store.RefundedPart(c.share, c.refunded, c.paid); got != c.want {
			t.Fatalf("RefundedPart(%d,%d,%d) = %d, want %d", c.share, c.refunded, c.paid, got, c.want)
		}
	}
	eachCommissionBackend(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
		ctx := context.Background()
		tx := voucherSale(t, s, "o-cum")
		for i := 1; i <= 320; i++ {
			if _, err := rpcRefund(ctx, s, tx.ID, fmt.Sprintf("c%d", i), 1000); err != nil {
				t.Fatalf("refund %d: %v", i, err)
			}
			got := clawbackSum(t, s)
			if want := floorShare(10000, int64(i)*1000, 320000); got != want || got > 10000 {
				t.Fatalf("after refund %d clawbacks total %d, want %d", i, got, want)
			}
		}
		if got := clawbackSum(t, s); got != 10000 {
			t.Fatalf("clawbacks total %d, want 10000", got)
		}
	})
}

func TestClawback_PartialRefundClawsBackProportionally(t *testing.T) {
	eachCommissionBackend(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
		tx := voucherSale(t, s, "o-40")
		if _, err := rpcRefund(context.Background(), s, tx.ID, "r1", 128000); err != nil {
			t.Fatalf("refund: %v", err)
		}
		got, bal := ledgerOf(t, s, "seller")
		wantOne(t, got[store.LedgerTypeRefundDeduction], -128000, "rpc:r1")
		wantOne(t, got[store.LedgerTypePlatformVoucherClawback], -4000, "rpc:r1")
		if e := got[store.LedgerTypePlatformVoucherClawback][0]; e.Status != store.LedgerStatusCompleted || e.SellerID != "seller" {
			t.Fatalf("clawback entry %+v", e)
		}
		if bal != 330000-128000-4000 {
			t.Fatalf("balance %d, want %d", bal, 330000-128000-4000)
		}
	})
}

func TestClawback_FullRefundClawsBackExactlyTheShare(t *testing.T) {
	eachCommissionBackend(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
		ctx := context.Background()
		tx := voucherSale(t, s, "o-full")
		if _, err := rpcRefund(ctx, s, tx.ID, "r1", 128000); err != nil {
			t.Fatalf("first refund: %v", err)
		}
		if _, err := rpcRefund(ctx, s, tx.ID, "r2", 192000); err != nil {
			t.Fatalf("second refund: %v", err)
		}
		got, bal := ledgerOf(t, s, "seller")
		claws := map[string]int64{}
		for _, e := range got[store.LedgerTypePlatformVoucherClawback] {
			claws[e.ReferenceID] = e.Amount
		}
		if len(claws) != 2 || claws["rpc:r1"] != -4000 || claws["rpc:r2"] != -6000 {
			t.Fatalf("clawbacks %+v, want rpc:r1:-4000 rpc:r2:-6000", claws)
		}
		if sum := sumOf(got[store.LedgerTypeRefundDeduction]) + sumOf(got[store.LedgerTypePlatformVoucherClawback]); sum != -330000 {
			t.Fatalf("deductions plus clawbacks %d, want -330000", sum)
		}
		if bal != 0 {
			t.Fatalf("balance %d, want 0", bal)
		}
		wantRefunds(t, s, tx.ID, 320000, store.PaymentStatusRefunded, 2)
	})
}

func TestClawback_CancellingPaidOrderClawsBackWholeShare(t *testing.T) {
	eachCommissionBackend(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
		tx := voucherSale(t, s, "o-cancel")
		cancel := store.RefundRequest{
			PaymentID: tx.ID, Key: "cancel:o-cancel", Source: store.RefundSourceOrderCancel, SourceID: "o-cancel",
			Reason: "cancel", Mode: store.RefundRemainder,
		}
		for i := 0; i < 2; i++ {
			if _, err := s.settle.ApplyRefund(context.Background(), cancel); err != nil {
				t.Fatalf("cancel %d: %v", i, err)
			}
		}
		got, bal := ledgerOf(t, s, "seller")
		wantOne(t, got[store.LedgerTypePlatformVoucherClawback], -10000, "cancel:o-cancel")
		wantOne(t, got[store.LedgerTypeRefundDeduction], -320000, "cancel:o-cancel")
		if bal != 0 {
			t.Fatalf("balance %d, want 0", bal)
		}
	})
}

func TestClawback_NoShareOrZeroAmountWritesNothing(t *testing.T) {
	eachCommissionBackend(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
		ctx := context.Background()
		plain, _ := settle(t, s, "o-plain", "seller", 320000, withBreakdown(320000, 0, 500))
		if _, err := rpcRefund(ctx, s, plain.ID, "p1", 128000); err != nil {
			t.Fatalf("plain refund: %v", err)
		}
		voucher := voucherSale(t, s, "o-tiny")
		if _, err := rpcRefund(ctx, s, voucher.ID, "v1", 1); err != nil {
			t.Fatalf("1 VND refund: %v", err)
		}
		got, _ := ledgerOf(t, s, "seller")
		if len(got[store.LedgerTypeRefundDeduction]) != 2 {
			t.Fatalf("deductions %+v, want 2", got[store.LedgerTypeRefundDeduction])
		}
		wantNone(t, got[store.LedgerTypePlatformVoucherClawback], "clawback")
	})
}

func TestClawback_RefundBeforeCreditStillGetsItsClawback(t *testing.T) {
	eachCommissionBackend(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
		ctx := context.Background()
		tx := paidTx(t, s, "o-early", 320000)
		if _, err := rpcRefund(ctx, s, tx.ID, "r1", 128000); err != nil {
			t.Fatalf("early refund: %v", err)
		}
		if got, _ := ledgerOf(t, s, "seller"); len(got) != 0 {
			t.Fatalf("an uncredited payment booked %+v", got)
		}
		if _, err := s.settle.CreditSettlement(ctx, "o-early", "seller", withBreakdown(0, 10000, 0)); err != nil {
			t.Fatalf("credit: %v", err)
		}
		got, bal := ledgerOf(t, s, "seller")
		wantOne(t, got[store.LedgerTypeOrderSettlement], 330000, tx.ID)
		wantOne(t, got[store.LedgerTypeRefundDeduction], -128000, "rpc:r1")
		wantOne(t, got[store.LedgerTypePlatformVoucherClawback], -4000, "rpc:r1")
		if bal != 330000-128000-4000 {
			t.Fatalf("balance %d, want %d", bal, 330000-128000-4000)
		}
	})
}

func TestClawback_ReplayedRefundWritesNoSecondClawback(t *testing.T) {
	eachCommissionBackend(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
		ctx := context.Background()
		tx := voucherSale(t, s, "o-replay")
		for i := 0; i < 2; i++ {
			if _, err := rpcRefund(ctx, s, tx.ID, "r1", 128000); err != nil {
				t.Fatalf("refund #%d: %v", i+1, err)
			}
		}
		if _, err := s.settle.CreditSettlement(ctx, "o-replay", "seller", withBreakdown(0, 10000, 0)); err != nil {
			t.Fatalf("credit replay: %v", err)
		}
		got, bal := ledgerOf(t, s, "seller")
		wantOne(t, got[store.LedgerTypePlatformVoucherClawback], -4000, "rpc:r1")
		wantOne(t, got[store.LedgerTypeRefundDeduction], -128000, "rpc:r1")
		if bal != 330000-128000-4000 {
			t.Fatalf("balance %d, want %d", bal, 330000-128000-4000)
		}
	})
}

func TestClawback_ConcurrentRefundsNeverExceedTheShare(t *testing.T) {
	eachCommissionBackend(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
		ctx := context.Background()
		tx := voucherSale(t, s, "o-conc")
		var wg sync.WaitGroup
		errs := make(chan error, 8)
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				_, err := rpcRefund(ctx, s, tx.ID, fmt.Sprintf("c%d", i), 40000)
				errs <- err
			}(i)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatalf("concurrent refund: %v", err)
			}
		}
		if got := clawbackSum(t, s); got != 10000 {
			t.Fatalf("clawbacks total %d, want 10000", got)
		}
		if _, bal := ledgerOf(t, s, "seller"); bal != 0 {
			t.Fatalf("balance %d, want 0", bal)
		}
		wantRefunds(t, s, tx.ID, 320000, store.PaymentStatusRefunded, 8)
	})
}
