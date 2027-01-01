package store_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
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

func TestARefundAfterThePayout(t *testing.T) {
	for name, c := range map[string]struct {
		borne orderv1.UndoBearer
		want  []paymentv1.SellerBalanceChange
		debts int
	}{
		"seller": {orderv1.UndoBearer_UNDO_BEARER_SELLER, []paymentv1.SellerBalanceChange{released, debtOpened, debtClosed}, 1},
		"agora":  {orderv1.UndoBearer_UNDO_BEARER_AGORA, []paymentv1.SellerBalanceChange{released}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			pool := migratedPool(t)
			told := &toldChanges{}
			creditedOrder(t, pool, 1000)
			ledger := store.NewPostgresSettlementLedger(pool, newOutbox(t, pool), events.UndoAnswerRow, told.money(t, pool))
			if err := ledger.ReleaseOrder(t.Context(), "o", "s1", time.Now()); err != nil {
				t.Fatal(err)
			}
			askPayout(t, store.NewPostgresWalletRepository(pool, told.money(t, pool)), "s1", 1000)
			asked := returnAsked("r1", 1000, 0, 1000)
			asked.Undo.BorneBy = c.borne
			if _, err := ledger.BookUndo(t.Context(), asked); err != nil {
				t.Fatal(err)
			}
			if rows := debtRows(t, pool, "s1"); len(rows) != c.debts ||
				(c.debts == 1 && (rows[0].Cause != byRefund || rows[0].OrderID != "o")) {
				t.Fatalf("rows = %+v", rows)
			}

			payments := store.NewPostgresPaymentRepository(pool)
			tx, err := payments.CreateTransaction(t.Context(), store.PaymentTransaction{OrderID: "o2", BuyerID: "buyer", Amount: 2000})
			if err != nil {
				t.Fatal(err)
			}
			if tx, err = payments.UpdateTransactionStatus(t.Context(), tx.ID, store.PaymentStatusPaid, "MOCK"); err != nil {
				t.Fatal(err)
			}
			if err := storetest.Receipt(t.Context(), pool, tx); err != nil {
				t.Fatal(err)
			}
			if _, err := ledger.CreditSettlement(t.Context(), "o2", "s1", store.Commissionable{}); err != nil {
				t.Fatal(err)
			}
			rows := debtRows(t, pool, "s1")
			if got := kinds(told.balances); !slices.Equal(got, c.want) || len(rows) != c.debts || (c.debts == 1 && rows[0].ClosedAt == nil) {
				t.Errorf("told %v, rows %+v", got, rows)
			}
		})
	}
}
