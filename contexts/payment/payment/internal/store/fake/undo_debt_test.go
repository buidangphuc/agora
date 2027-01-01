package fake

import (
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func TestAFailedRunOfTheTwinKeepsNoDebtAndNoEvent(t *testing.T) {
	ledger := NewInMemoryLedgerRepository()
	settlement := NewInMemorySettlementLedger(NewInMemoryPaymentRepository(), ledger)
	took := books.Batch{
		ID: "undo:u", Kind: books.KindUndo, SellerID: "S", OrderID: "o", ReferenceID: "u",
		Lines: []books.Line{{Account: books.Seller, Amount: -1}, {Account: books.BuyerMoney, Amount: 1}},
	}

	err := settlement.inUndoTx(func(tx store.UndoTx) error {
		if _, err := tx.Write(took); err != nil {
			return err
		}
		return errors.New("failed")
	})
	if err == nil {
		t.Fatal("want an error")
	}
	if _, told, _ := ledger.Changes(); len(ledger.Debts("S")) != 0 || len(told) != 0 {
		t.Errorf("debts %+v, told %+v", ledger.Debts("S"), told)
	}
}
