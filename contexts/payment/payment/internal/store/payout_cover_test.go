package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func coverStores(t *testing.T) (stores, store.WalletRepository) {
	t.Helper()
	pool := migratedPool(t)
	return stores{
		settle:   storetest.PostgresLedger(pool),
		ledger:   store.NewPostgresLedgerRepository(pool),
		payments: store.NewPostgresPaymentRepository(pool),
		book:     func(b books.Batch) error { return storetest.Write(context.Background(), pool, b) },
		receive: func(tx store.PaymentTransaction) error {
			return storetest.Receipt(context.Background(), pool, tx)
		},
	}, store.NewPostgresWalletRepository(pool, storetest.Money(pool))
}

func canComplete(t *testing.T, s stores, p store.PayoutRequest) bool {
	t.Helper()
	funds, err := s.ledger.PayoutFunds(context.Background(), []store.PayoutRef{{SellerID: p.SellerID, RequestedAt: p.CreatedAt}})
	if err != nil {
		t.Fatal(err)
	}
	return !funds[0].Short()
}

func TestAFeeAfterTheRequestDoesNotBlockThePayout(t *testing.T) {
	ctx := context.Background()
	s, wallets := coverStores(t)
	releasedCredit(t, s, payoutSeller, "o-free", 100000)
	creditOf(t, s, payoutSeller, "o-held", 400000)
	p, err := wallets.RequestPayoutTx(ctx, payoutReq(payoutSeller, "k-1", 100000))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.ledger.ChargeFee(ctx, payoutSeller, 199000, "sub:1"); err != nil {
		t.Fatal(err)
	}
	if !canComplete(t, s, p) {
		t.Fatal("can_complete = false, want true")
	}
	if _, err := wallets.ResolvePayoutTx(ctx, p.ID, store.PayoutStatusCompleted, "reviewed", "fp", false); err != nil {
		t.Fatalf("complete: %v", err)
	}
}

func TestARefundAfterTheRequestBlocksThePayout(t *testing.T) {
	ctx := context.Background()
	s, wallets := coverStores(t)
	sale := releasedCredit(t, s, payoutSeller, "o-free", 100000)
	creditOf(t, s, payoutSeller, "o-held", 400000)
	p, err := wallets.RequestPayoutTx(ctx, payoutReq(payoutSeller, "k-1", 100000))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rpcRefund(ctx, s, sale.ID, "r-1", 100000); err != nil {
		t.Fatal(err)
	}
	if canComplete(t, s, p) {
		t.Fatal("can_complete = true, want false")
	}
	if _, err := wallets.ResolvePayoutTx(ctx, p.ID, store.PayoutStatusCompleted, "reviewed", "fp", false); !errors.Is(err, store.ErrSellerBalanceShort) {
		t.Fatalf("complete: %v, want ErrSellerBalanceShort", err)
	}
}
