package store_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestAReleaseTellsOnceWithTheEntriesOfItsSeller(t *testing.T) {
	check := func(t *testing.T, ledger interface {
		ReleaseOrder(ctx context.Context, orderID, sellerID string, at time.Time) error
	}, told func() []store.BalanceChange,
	) {
		t.Helper()
		for _, who := range []string{"S", "S", "T"} {
			if err := ledger.ReleaseOrder(t.Context(), "o1", who, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
		if err := ledger.ReleaseOrder(t.Context(), "nothing", "S", time.Now()); err != nil {
			t.Fatal(err)
		}
		got := told()
		if !slices.Equal(kinds(got), []paymentv1.SellerBalanceChange{released}) {
			t.Fatalf("told %+v", got)
		}
		if c := got[0]; c.ID != "o1" || c.SellerID != "S" || c.Amount != 5000 {
			t.Errorf("told %+v", c)
		}
	}
	other := books.PayoutBatch("p", "S", 1)

	t.Run("postgres", func(t *testing.T) {
		pool := migratedPool(t)
		told := &toldChanges{}
		if err := storetest.Write(t.Context(), pool, storetest.Sale("o1", "S", 5000), other); err != nil {
			t.Fatal(err)
		}
		check(t, store.NewPostgresSettlementLedger(pool, newOutbox(t, pool), nil, told.money(t, pool)),
			func() []store.BalanceChange { return told.balances })
	})

	t.Run("memory", func(t *testing.T) {
		ledger := fake.NewInMemoryLedgerRepository()
		for _, b := range []books.Batch{storetest.Sale("o1", "S", 5000), other} {
			if _, err := ledger.Book(b); err != nil {
				t.Fatal(err)
			}
		}
		check(t, fake.NewInMemorySettlementLedger(fake.NewInMemoryPaymentRepository(), ledger),
			func() []store.BalanceChange { _, balances, _ := ledger.Changes(); return balances })
	})
}
