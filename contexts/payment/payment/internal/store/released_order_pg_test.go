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

func TestAReleaseBeforeItsCreditAndTheSilentOnes(t *testing.T) {
	pool := migratedPool(t)
	told := &toldChanges{}
	paidOrder(t, pool, 368515)
	ledger := store.NewPostgresSettlementLedger(pool, newOutbox(t, pool), nil, told.money(t, pool))
	release := func(order, seller string) {
		t.Helper()
		if err := ledger.ReleaseOrder(t.Context(), order, seller, time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	release("o", "s1")
	if len(told.balances) != 0 {
		t.Fatalf("told before the credit %+v", told.balances)
	}
	if _, err := ledger.CreditSettlement(t.Context(), "o", "s1", store.Commissionable{}); err != nil {
		t.Fatal(err)
	}
	if got := told.balances; !slices.Equal(kinds(got), []paymentv1.SellerBalanceChange{released}) || got[0].Amount != 368515 {
		t.Fatalf("told %+v", got)
	}

	if err := storetest.Write(t.Context(), pool, storetest.Sale("cancelled", "s1", 100), took("c", "s1", "cancelled", 100),
		storetest.Sale("of-another", "s2", 100)); err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, `INSERT INTO cod_sales (order_id, seller_id, cash_amount, xu_amount, voucher_amount)
		VALUES ('cash', 's1', 100, 0, 0)`)
	release("cancelled", "s1")
	release("cash", "s1")
	release("of-another", "s1")
	if len(told.balances) != 1 {
		t.Fatalf("told %+v", told.balances)
	}

	mustExec(t, pool, `DELETE FROM `+store.OutboxTable)
	corrections := store.NewPostgresCorrections(pool, told.money(t, pool))
	balance, err := store.NewPostgresLedgerRepository(pool).Balance(t.Context(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := corrections.CreateAdjustment(t.Context(), ofBatch("k", "s1", "sale:o", 1000, balance)); err != nil {
		t.Fatal(err)
	}
	if got := kinds(told.balances); !slices.Equal(got, []paymentv1.SellerBalanceChange{released, corrected}) {
		t.Errorf("told %v", got)
	}
}
