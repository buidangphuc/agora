package store_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

func TestAnUndoBelowZeroOpensADebt(t *testing.T) {
	t.Run("postgres", func(t *testing.T) {
		pool := migratedPool(t)
		ledger := creditedOrder(t, pool, 1000)
		mustExec(t, pool, `INSERT INTO ledger_batches (batch_id, kind, seller_id, order_id, reference_id)
			VALUES ('fee:x', 'fee', 's1', '', 'x')`)
		mustExec(t, pool, `INSERT INTO ledger_entries (batch_id, account, owner_id, order_id, amount)
			VALUES ('fee:x', 'seller', 's1', '', -900), ('fee:x', 'fee', '', '', 900)`)

		if _, err := ledger.BookUndo(t.Context(), returnAsked("r1", 1000, 0, 400)); err != nil {
			t.Fatal(err)
		}
		rows := debtRows(t, pool, "s1")
		if len(rows) != 1 || rows[0].PeakAmount != 300 || rows[0].CauseBatchID != "undo:return:r1" {
			t.Fatalf("rows = %+v", rows)
		}
	})

	t.Run("memory", func(t *testing.T) {
		payments, books := fake.NewInMemoryPaymentRepository(), fake.NewInMemoryLedgerRepository()
		settlement := fake.NewInMemorySettlementLedger(payments, books)
		tx, err := payments.CreateTransaction(t.Context(), store.PaymentTransaction{OrderID: "o", BuyerID: "buyer", Amount: 1000})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := payments.UpdateTransactionStatus(t.Context(), tx.ID, store.PaymentStatusPaid, "MOCK"); err != nil {
			t.Fatal(err)
		}
		payments.LinkReceipt(tx.ID, "mock", "txn-"+tx.ID, tx.Amount)
		if _, err := settlement.CreditSettlement(t.Context(), "o", "s1", store.Commissionable{}); err != nil {
			t.Fatal(err)
		}
		if _, _, err := books.ChargeFee(t.Context(), "s1", 900, "x"); err != nil {
			t.Fatal(err)
		}
		if _, err := settlement.BookUndo(t.Context(), returnAsked("r1", 1000, 0, 400)); err != nil {
			t.Fatal(err)
		}
		rows := books.Debts("s1")
		_, told, _ := books.Changes()
		if len(rows) != 1 || rows[0].PeakAmount != 300 || !slices.Equal(kinds(told), []paymentv1.SellerBalanceChange{debtOpened}) {
			t.Fatalf("rows = %+v, told %+v", rows, told)
		}
	})
}

func TestAFailedUndoKeepsNoDebtAndNoEvent(t *testing.T) {
	pool := migratedPool(t)
	creditedOrder(t, pool, 1000)
	mustExec(t, pool, `INSERT INTO ledger_batches (batch_id, kind, seller_id, order_id, reference_id)
		VALUES ('fee:x', 'fee', 's1', '', 'x')`)
	mustExec(t, pool, `INSERT INTO ledger_entries (batch_id, account, owner_id, order_id, amount)
		VALUES ('fee:x', 'seller', 's1', '', -900), ('fee:x', 'fee', '', '', 900)`)
	ledger := store.NewPostgresSettlementLedger(pool, newOutbox(t, pool),
		func(store.UndoAnswer) (outbox.Row, error) { return outbox.Row{}, errors.New("no row") }, storetest.Money(pool))

	if _, err := ledger.BookUndo(context.Background(), returnAsked("r1", 1000, 0, 400)); err == nil {
		t.Fatal("want an error")
	}
	if rows := debtRows(t, pool, "s1"); len(rows) != 0 {
		t.Errorf("rows = %+v", rows)
	}
}
