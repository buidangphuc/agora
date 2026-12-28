package store_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

// creditOf books a referenced settlement credit for seller and returns the payment it
// belongs to, so refunds can follow it. The order can still be returned.
func creditOf(t *testing.T, s stores, seller, order string, amount int64) store.PaymentTransaction {
	t.Helper()
	tx := paidTx(t, s, order, amount)
	if _, created, err := s.ledger.AppendEntryOnce(context.Background(), store.LedgerEntry{
		SellerID: seller, Type: store.LedgerTypeOrderSettlement, Amount: amount,
		Status: store.LedgerStatusCompleted, ReferenceID: tx.ID,
	}); err != nil || !created {
		t.Fatalf("credit: %v %v", created, err)
	}
	return tx
}

func release(t *testing.T, s stores, seller, order string) {
	t.Helper()
	if err := s.settle.ReleaseOrder(context.Background(), order, seller, time.Now()); err != nil {
		t.Fatalf("release %s: %v", order, err)
	}
}

func releasedCredit(t *testing.T, s stores, seller, order string, amount int64) store.PaymentTransaction {
	t.Helper()
	tx := creditOf(t, s, seller, order, amount)
	release(t, s, seller, order)
	return tx
}

func payout(s stores, seller string, amount int64) error {
	_, err := s.ledger.AppendDebit(context.Background(), store.LedgerEntry{
		SellerID: seller, Type: store.LedgerTypePayout, Amount: -amount, Status: store.LedgerStatusPending,
	})
	return err
}

func payouts(t *testing.T, s stores, seller string) int {
	got, _ := ledgerOf(t, s, seller)
	return len(got[store.LedgerTypePayout])
}

func TestProceedsAreHeldUntilTheReturnsAreClosed(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		for _, order := range []string{"o-paid", "o-shipped", "o-completed"} {
			creditOf(t, s, "s", order, 100000)
		}
		if err := payout(s, "s", 1); !errors.Is(err, store.ErrFundsOnHold) {
			t.Fatalf("want ErrFundsOnHold, got %v", err)
		}
		if _, bal := ledgerOf(t, s, "s"); payouts(t, s, "s") != 0 || bal != 300000 {
			t.Fatalf("payouts=%d balance=%d, want 0/300000", payouts(t, s, "s"), bal)
		}
	})
}

func TestOnlyTheClosedOrderIsPayable(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		creditOf(t, s, "s", "o1", 300000)
		creditOf(t, s, "s", "o2", 500000)
		release(t, s, "s", "o1")
		if err := payout(s, "s", 300000); err != nil {
			t.Fatalf("first payout: %v", err)
		}
		if err := payout(s, "s", 1); !errors.Is(err, store.ErrFundsOnHold) {
			t.Fatalf("second payout: want ErrFundsOnHold, got %v", err)
		}
	})
}

func TestAHeldSaleIsHeldNetOfItsDeductions(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		releasedCredit(t, s, "s", "o-old", 300000)
		fresh := creditOf(t, s, "s", "o-new", 500000)
		if _, _, err := s.ledger.AppendEntryOnce(ctx, store.LedgerEntry{
			SellerID: "s", Type: store.LedgerTypeCommission, Amount: -20000, Status: store.LedgerStatusCompleted, ReferenceID: fresh.ID,
		}); err != nil {
			t.Fatal(err)
		}
		for key, amount := range map[string]int64{"r1": 100000, "r2": 50000} {
			if _, err := rpcRefund(ctx, s, fresh.ID, key, amount); err != nil {
				t.Fatal(err)
			}
		}
		funds, err := s.ledger.SellerFunds(ctx, []string{"s"})
		if err != nil {
			t.Fatal(err)
		}
		if got := funds["s"]; got.Withdrawable != 300000 || got.Held != got.Balance-300000 {
			t.Fatalf("funds = %+v, want 300000 withdrawable and the rest held", got)
		}
	})
}

func TestHold_ConcurrentPayoutsCannotOverdraw(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		releasedCredit(t, s, "s", "o-old", 100000)
		creditOf(t, s, "s", "o-new", 500000)
		var ok, held atomic.Int32
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				switch err := payout(s, "s", 40000); {
				case err == nil:
					ok.Add(1)
				case errors.Is(err, store.ErrFundsOnHold):
					held.Add(1)
				default:
					t.Errorf("unexpected: %v", err)
				}
			}()
		}
		close(start)
		wg.Wait()
		if _, bal := ledgerOf(t, s, "s"); ok.Load() != 2 || held.Load() != 6 || bal != 520000 {
			t.Fatalf("ok=%d held=%d balance=%d, want 2/6/520000", ok.Load(), held.Load(), bal)
		}
	})
}

func TestHold_RefundOfHeldSaleLeavesOlderProceedsWithdrawable(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		releasedCredit(t, s, "s", "o-old", 300000)
		fresh := creditOf(t, s, "s", "o-new", 500000)
		if _, err := rpcRefund(context.Background(), s, fresh.ID, "r1", 500000); err != nil {
			t.Fatal(err)
		}
		if err := payout(s, "s", 300000); err != nil {
			t.Fatalf("payout of the older proceeds: %v", err)
		}
	})
}

func TestHold_RefundPastWindowReducesWithdrawable(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		old := releasedCredit(t, s, "s", "o-old", 500000)
		if _, err := rpcRefund(context.Background(), s, old.ID, "r1", 200000); err != nil {
			t.Fatal(err)
		}
		if err := payout(s, "s", 300001); !errors.Is(err, store.ErrInsufficientBalance) {
			t.Fatalf("want ErrInsufficientBalance, got %v", err)
		}
		if err := payout(s, "s", 300000); err != nil {
			t.Fatalf("payout 300000: %v", err)
		}
	})
}

func TestHold_AboveBalanceIsInsufficient(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		creditOf(t, s, "s", "o1", 500000)
		if err := payout(s, "s", 500001); !errors.Is(err, store.ErrInsufficientBalance) || errors.Is(err, store.ErrFundsOnHold) {
			t.Fatalf("want ErrInsufficientBalance, got %v", err)
		}
	})
}

func TestHeldCredits_PlatformVoucherClawbackReducesHeldAmount(t *testing.T) {
	eachCommissionBackend(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
		releasedCredit(t, s, "seller", "o-old", 300000)
		tx, _ := settle(t, s, "o-new", "seller", 320000, withBreakdown(0, 10000, 0))
		if _, err := rpcRefund(context.Background(), s, tx.ID, "r1", 320000); err != nil {
			t.Fatalf("refund: %v", err)
		}
		if err := payout(s, "seller", 300000); err != nil {
			t.Fatalf("first payout: %v", err)
		}
		if err := payout(s, "seller", 1); !errors.Is(err, store.ErrInsufficientBalance) {
			t.Fatalf("second payout: want ErrInsufficientBalance, got %v", err)
		}
		if _, bal := ledgerOf(t, s, "seller"); bal != 0 {
			t.Fatalf("balance %d, want 0", bal)
		}
	})
}
