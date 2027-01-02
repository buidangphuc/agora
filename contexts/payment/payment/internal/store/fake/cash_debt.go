package fake

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

// CashDebts returns every debt, open and closed, by undo id.
func (s *InMemorySettlementLedger) CashDebts() []store.CashDebt {
	s.ledger.mu.RLock()
	defer s.ledger.mu.RUnlock()
	return slices.SortedFunc(maps.Values(s.ledger.books.debts), func(a, b store.CashDebt) int { return cmp.Compare(a.UndoID, b.UndoID) })
}

func (t memoryUndoTx) OpenCashDebt(r store.UndoRow, _ time.Time) error {
	u := r.Undo.Undo
	debts := t.s.ledger.books.debts
	if !debts[u.ID].Closed {
		debts[u.ID] = store.CashDebt{UndoID: u.ID, OrderID: u.OrderID, SellerID: u.SellerID, Amount: u.Money}
	}
	return nil
}

func (t memoryUndoTx) CloseCashDebt(undoID string, _ time.Time) error {
	debts := t.s.ledger.books.debts
	if d, ok := debts[undoID]; ok {
		d.Closed = true
		debts[undoID] = d
	}
	return nil
}

func (t memoryUndoTx) DropCashDebt(undoID string) error {
	debts := t.s.ledger.books.debts
	if !debts[undoID].Closed {
		delete(debts, undoID)
	}
	return nil
}
