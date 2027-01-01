package fake

import (
	"cmp"
	"maps"
	"slices"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

// CashDebts returns every debt, open and closed, by undo id.
func (s *InMemorySettlementLedger) CashDebts() []store.CashDebt {
	s.ledger.mu.RLock()
	defer s.ledger.mu.RUnlock()
	return slices.SortedFunc(maps.Values(s.ledger.books.debts), func(a, b store.CashDebt) int { return cmp.Compare(a.UndoID, b.UndoID) })
}
