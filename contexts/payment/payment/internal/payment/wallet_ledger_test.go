package payment_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
)

func newLedgerService() (*payment.Service, *fake.InMemoryLedgerRepository) {
	logger := slog.New(slog.DiscardHandler)
	ledger := fake.NewInMemoryLedgerRepository()
	svc := newSvc(nil, nil, nil, logger, withLedger(ledger))
	return svc, ledger
}

// Test 1: credit then balance = sum of ledger.
func TestWalletService_CreditThenBalance(t *testing.T) {
	ctx := context.Background()
	svc, _ := newLedgerService()

	if _, err := svc.CreditWallet(ctx, "seller-1", 500000, store.LedgerTypeOrderSettlement); err != nil {
		t.Fatalf("CreditWallet failed: %v", err)
	}
	if _, err := svc.CreditWallet(ctx, "seller-1", 300000, store.LedgerTypeOrderSettlement); err != nil {
		t.Fatalf("CreditWallet 2 failed: %v", err)
	}

	balance, err := svc.GetWalletBalance(ctx, "seller-1")
	if err != nil {
		t.Fatalf("GetWalletBalance failed: %v", err)
	}
	if balance.Balance != 800000 {
		t.Errorf("want balance 800000, got %d", balance)
	}

	// Empty seller has zero balance, no panic.
	empty, err := svc.GetWalletBalance(ctx, "seller-none")
	if err != nil {
		t.Fatalf("GetWalletBalance empty failed: %v", err)
	}
	if empty.Balance != 0 {
		t.Errorf("want balance 0 for unknown seller, got %d", empty)
	}
}

// Test 2: list pagination + cross-seller isolation.
func TestWalletService_ListLedger_PaginationAndIsolation(t *testing.T) {
	ctx := context.Background()
	svc, _ := newLedgerService()

	// seller-1 gets 5 entries, seller-2 gets 2 (isolation guard).
	for i := 0; i < 5; i++ {
		if _, err := svc.CreditWallet(ctx, "seller-1", int64(1000*(i+1)), store.LedgerTypeOrderSettlement); err != nil {
			t.Fatalf("seed seller-1 failed: %v", err)
		}
	}
	for i := 0; i < 2; i++ {
		if _, err := svc.CreditWallet(ctx, "seller-2", 5000, store.LedgerTypeOrderSettlement); err != nil {
			t.Fatalf("seed seller-2 failed: %v", err)
		}
	}

	// Page 1: size 2.
	page1, next1, total, err := svc.ListLedgerEntries(ctx, "seller-1", "", 2)
	if err != nil {
		t.Fatalf("ListLedgerEntries page1 failed: %v", err)
	}
	if total != 5 {
		t.Errorf("want total 5, got %d", total)
	}
	if len(page1) != 2 {
		t.Fatalf("want 2 entries on page1, got %d", len(page1))
	}
	if next1 == "" {
		t.Fatal("expected a next cursor after page1")
	}
	// Newest first: last-seeded amount (5000) leads.
	if page1[0].Amount != 5000 {
		t.Errorf("want newest entry (5000) first, got %d", page1[0].Amount)
	}
	for _, e := range page1 {
		if e.SellerID != "seller-1" {
			t.Errorf("cross-seller leak: got entry for %s", e.SellerID)
		}
	}

	// Page 2 via cursor.
	page2, next2, _, err := svc.ListLedgerEntries(ctx, "seller-1", next1, 2)
	if err != nil {
		t.Fatalf("ListLedgerEntries page2 failed: %v", err)
	}
	if len(page2) != 2 {
		t.Fatalf("want 2 entries on page2, got %d", len(page2))
	}

	// Page 3: remainder, cursor exhausted.
	page3, next3, _, err := svc.ListLedgerEntries(ctx, "seller-1", next2, 2)
	if err != nil {
		t.Fatalf("ListLedgerEntries page3 failed: %v", err)
	}
	if len(page3) != 1 {
		t.Fatalf("want 1 entry on page3, got %d", len(page3))
	}
	if next3 != "" {
		t.Errorf("want empty next cursor at end, got %q", next3)
	}

	// Cross-seller isolation: seller-2 only sees its own 2 entries.
	s2, _, s2Total, err := svc.ListLedgerEntries(ctx, "seller-2", "", 50)
	if err != nil {
		t.Fatalf("ListLedgerEntries seller-2 failed: %v", err)
	}
	if s2Total != 2 || len(s2) != 2 {
		t.Errorf("want seller-2 total/len 2, got total=%d len=%d", s2Total, len(s2))
	}

	// Edge: malformed cursor is rejected.
	if _, _, _, err := svc.ListLedgerEntries(ctx, "seller-1", "!!!not-base64!!!", 2); !errors.Is(err, payment.ErrInvalidPageToken) {
		t.Errorf("want ErrInvalidPageToken, got %v", err)
	}
}

// slowBalanceLedger widens the window between a balance read and the following
// write so that a check-then-append payout path reliably interleaves. The atomic
// RequestPayoutTx path never calls Balance, so it is unaffected.
type slowBalanceLedger struct {
	*fake.InMemoryLedgerRepository
}

func (l slowBalanceLedger) Balance(ctx context.Context, sellerID string) (int64, error) {
	b, err := l.InMemoryLedgerRepository.Balance(ctx, sellerID)
	time.Sleep(20 * time.Millisecond)
	return b, err
}

// Concurrent payouts must never overdraw: with a 1000 balance and 20 racing
// payouts of 100, exactly 10 succeed and the rest are insufficient-balance.
func TestWalletService_ConcurrentPayoutsDoNotOverdraw(t *testing.T) {
	ctx := context.Background()
	logger := slog.New(slog.DiscardHandler)
	ledger := slowBalanceLedger{fake.NewInMemoryLedgerRepository()}
	svc := newSvc(nil, fake.NewInMemoryWalletRepository(ledger.InMemoryLedgerRepository), nil, logger, withLedger(ledger))
	if _, err := ledger.AppendReleased(ctx, store.LedgerEntry{SellerID: "seller-1", Type: store.LedgerTypeOrderSettlement, Amount: 1000}); err != nil {
		t.Fatalf("seed credit: %v", err)
	}

	const workers = 20
	var ok, insufficient atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, err := svc.RequestPayout(ctx, "seller-1", 100, "VCB", "1", "A", fmt.Sprintf("k-conc-%d", i))
			switch {
			case err == nil:
				ok.Add(1)
			case errors.Is(err, store.ErrInsufficientBalance):
				insufficient.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	if ok.Load() != 10 || insufficient.Load() != 10 {
		t.Fatalf("ok=%d insufficient=%d, want 10/10", ok.Load(), insufficient.Load())
	}
	balance, err := ledger.InMemoryLedgerRepository.Balance(ctx, "seller-1")
	if err != nil {
		t.Fatalf("balance: %v", err)
	}
	if balance != 0 {
		t.Fatalf("balance = %d, want 0 (never negative)", balance)
	}
}
