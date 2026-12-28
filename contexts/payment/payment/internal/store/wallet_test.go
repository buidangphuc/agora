package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
)

func TestInMemoryWalletRepository_PayoutRequests(t *testing.T) {
	ctx := context.Background()
	ledger := fake.NewInMemoryLedgerRepository()
	repo := fake.NewInMemoryWalletRepository(ledger)
	settle := fake.NewInMemorySettlementLedger(fake.NewInMemoryPaymentRepository(), ledger)
	for _, seller := range []string{"seller-1", "seller-2"} {
		if _, err := ledger.AppendEntry(ctx, store.LedgerEntry{SellerID: seller, Type: store.LedgerTypeCodPlatformShare, Amount: 1_000_000, Status: store.LedgerStatusCompleted, ReferenceID: "o-" + seller}); err != nil {
			t.Fatal(err)
		}
		if err := settle.ReleaseOrder(ctx, "o-"+seller, seller, time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	req1 := store.PayoutRequest{
		SellerID:       "seller-1",
		Amount:         100000,
		BankCode:       "VCB",
		AccountNumber:  "1234567890",
		AccountName:    "NGUYEN VAN A",
		IdempotencyKey: "k-1",
	}

	created, err := repo.RequestPayoutTx(ctx, req1)
	if err != nil {
		t.Fatalf("RequestPayoutTx failed: %v", err)
	}
	if created.ID == "" {
		t.Fatal("expected non-empty payout ID")
	}
	if created.Status != store.PayoutStatusPending {
		t.Errorf("want status PENDING, got %v", created.Status)
	}

	// Get payout request
	got, err := repo.GetPayoutRequest(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetPayoutRequest failed: %v", err)
	}
	if got.Amount != 100000 || got.BankCode != "VCB" || got.LedgerEntryID == "" {
		t.Errorf("mismatched payout data: %+v", got)
	}

	// Get non-existent payout
	_, err = repo.GetPayoutRequest(ctx, "missing-payout")
	if !errors.Is(err, store.ErrPayoutNotFound) {
		t.Errorf("expected ErrPayoutNotFound, got %v", err)
	}

	// Create second payout
	time.Sleep(2 * time.Millisecond)
	req2 := store.PayoutRequest{
		SellerID:       "seller-1",
		Amount:         200000,
		BankCode:       "TCB",
		AccountNumber:  "9876543210",
		AccountName:    "NGUYEN VAN A",
		IdempotencyKey: "k-2",
	}
	_, err = repo.RequestPayoutTx(ctx, req2)
	if err != nil {
		t.Fatalf("RequestPayoutTx 2 failed: %v", err)
	}

	// Create payout for different seller
	req3 := store.PayoutRequest{
		SellerID:       "seller-2",
		Amount:         50000,
		BankCode:       "MBB",
		AccountNumber:  "111222333",
		AccountName:    "TRAN VAN B",
		IdempotencyKey: "k-3",
	}
	_, err = repo.RequestPayoutTx(ctx, req3)
	if err != nil {
		t.Fatalf("RequestPayoutTx 3 failed: %v", err)
	}

	// List payouts for seller-1
	list1, err := repo.ListPayoutRequestsBySellerID(ctx, "seller-1")
	if err != nil {
		t.Fatalf("ListPayoutRequestsBySellerID failed: %v", err)
	}
	if len(list1) != 2 {
		t.Fatalf("want 2 payouts for seller-1, got %d", len(list1))
	}
	if list1[0].Amount != 200000 {
		t.Errorf("expected newest payout first (200000), got %d", list1[0].Amount)
	}

	// List payouts for seller-2
	list2, err := repo.ListPayoutRequestsBySellerID(ctx, "seller-2")
	if err != nil {
		t.Fatalf("ListPayoutRequestsBySellerID failed: %v", err)
	}
	if len(list2) != 1 {
		t.Fatalf("want 1 payout for seller-2, got %d", len(list2))
	}

	// List payouts for non-existent seller
	listEmpty, err := repo.ListPayoutRequestsBySellerID(ctx, "seller-none")
	if err != nil {
		t.Fatalf("ListPayoutRequestsBySellerID failed: %v", err)
	}
	if len(listEmpty) != 0 {
		t.Errorf("want 0 payouts, got %d", len(listEmpty))
	}
}
