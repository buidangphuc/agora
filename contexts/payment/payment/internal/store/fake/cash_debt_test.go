package fake

import (
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func TestAFailedRunRestoresTheDebts(t *testing.T) {
	s := NewInMemorySettlementLedger(NewInMemoryPaymentRepository(), NewInMemoryLedgerRepository())
	row := func(id string) store.UndoRow {
		var r store.UndoRow
		r.Undo.ID, r.Undo.OrderID, r.Undo.SellerID, r.Undo.Money = id, "o1", "s1", 500
		return r
	}
	if err := s.inUndoTx(func(tx store.UndoTx) error { return tx.OpenCashDebt(row("u1"), time.Now()) }); err != nil {
		t.Fatal(err)
	}
	failed := errors.New("failed")
	if err := s.inUndoTx(func(tx store.UndoTx) error {
		if err := tx.CloseCashDebt("u1", time.Now()); err != nil {
			return err
		}
		if err := tx.OpenCashDebt(row("u2"), time.Now()); err != nil {
			return err
		}
		return failed
	}); !errors.Is(err, failed) {
		t.Fatal(err)
	}
	want := store.CashDebt{UndoID: "u1", OrderID: "o1", SellerID: "s1", Amount: 500}
	if got := s.CashDebts(); len(got) != 1 || got[0] != want {
		t.Fatalf("debts %+v, want only %+v", got, want)
	}
}
